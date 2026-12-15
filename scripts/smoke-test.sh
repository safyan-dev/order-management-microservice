#!/usr/bin/env bash
# smoke-test.sh: end-to-end API check against a running stack.
# Run after `make docker-up`. Exits non-zero on the first failure.
set -euo pipefail

BASE_URL="${BASE_URL:-http://localhost:8080/api/v1}"
EMAIL="smoke-$(date +%s)@example.com"
PASSWORD="correct-horse-battery"

step() { printf '\n== %s\n' "$1"; }
fail() { printf 'FAILED: %s\n' "$1" >&2; exit 1; }
expect_status() {
  local actual="$1" want="$2" what="$3"
  [ "$actual" = "$want" ] || fail "$what: got HTTP $actual, want $want"
}

step "health check"
health_status=$(curl -s -o /dev/null -w '%{http_code}' "${BASE_URL%/api/v1}/healthz")
expect_status "$health_status" 200 "healthz"

step "register $EMAIL"
reg_code=$(curl -s -o /tmp/om-smoke-reg.json -w '%{http_code}' \
  -H 'Content-Type: application/json' \
  -d "{\"email\":\"$EMAIL\",\"password\":\"$PASSWORD\",\"name\":\"Smoke Test\"}" \
  "$BASE_URL/auth/register")
expect_status "$reg_code" 201 "register"

step "login"
login_code=$(curl -s -o /tmp/om-smoke-login.json -w '%{http_code}' \
  -H 'Content-Type: application/json' \
  -d "{\"email\":\"$EMAIL\",\"password\":\"$PASSWORD\"}" \
  "$BASE_URL/auth/login")
expect_status "$login_code" 200 "login"
TOKEN=$(python3 -c 'import json,sys; print(json.load(open(sys.argv[1]))["token"])' /tmp/om-smoke-login.json)
AUTH="Authorization: Bearer $TOKEN"

step "me"
me_code=$(curl -s -o /tmp/om-smoke-me.json -w '%{http_code}' -H "$AUTH" "$BASE_URL/users/me")
expect_status "$me_code" 200 "users/me"

step "create product"
product_code=$(curl -s -o /tmp/om-smoke-product.json -w '%{http_code}' \
  -H "$AUTH" -H 'Content-Type: application/json' \
  -d '{"name":"Smoke Keyboard","price_cents":4999,"stock_qty":3}' \
  "$BASE_URL/products")
expect_status "$product_code" 201 "create product"
PRODUCT_ID=$(python3 -c 'import json,sys; print(json.load(open(sys.argv[1]))["product_id"])' /tmp/om-smoke-product.json)

step "create order (2 keyboards)"
order_code=$(curl -s -o /tmp/om-smoke-order.json -w '%{http_code}' \
  -H "$AUTH" -H 'Content-Type: application/json' \
  -d "{\"items\":[{\"product_id\":\"$PRODUCT_ID\",\"quantity\":2}]}" \
  "$BASE_URL/orders")
expect_status "$order_code" 201 "create order"

step "order with qty above stock must fail (HTTP 400)"
stock_code=$(curl -s -o /dev/null -w '%{http_code}' \
  -H "$AUTH" -H 'Content-Type: application/json' \
  -d "{\"items\":[{\"product_id\":\"$PRODUCT_ID\",\"quantity\":99}]}" \
  "$BASE_URL/orders")
expect_status "$stock_code" 400 "overstock order"

step "order history"
history_code=$(curl -s -o /tmp/om-smoke-history.json -w '%{http_code}' \
  -H "$AUTH" "$BASE_URL/users/me/orders")
expect_status "$history_code" 200 "order history"
python3 - "$PRODUCT_ID" <<'EOF'
import json, sys
orders = json.load(open("/tmp/om-smoke-history.json"))["orders"]
matching = [o for o in orders
            for i in o.get("items", [])
            if i.get("product_id") == sys.argv[1]]
print("history orders matching product:", len(matching))
assert matching, "expected the smoke order in history"
EOF

step "notification-service should log the order.created event"
sleep 3
if docker compose -f deployments/docker-compose.yml logs notification-service 2>/dev/null | grep -q "order notification"; then
  echo "event consumed by notification-service"
else
  fail "notification-service did not log an order notification"
fi

printf '\nSMOKE TEST PASSED\n'
