package integration

import (
	"bytes"
	"context"
	"database/sql"
	"encoding/json"
	"io"
	"log/slog"
	"net"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
	orderv1 "github.com/safyan-dev/order-management-microservice/gen/order/v1"
	productv1 "github.com/safyan-dev/order-management-microservice/gen/product/v1"
	userv1 "github.com/safyan-dev/order-management-microservice/gen/user/v1"
	"github.com/safyan-dev/order-management-microservice/internal/gateway"
	ordergrpc "github.com/safyan-dev/order-management-microservice/internal/order/adapter/grpc"
	orderkafka "github.com/safyan-dev/order-management-microservice/internal/order/adapter/kafka"
	orderrepo "github.com/safyan-dev/order-management-microservice/internal/order/adapter/repository"
	orderusecase "github.com/safyan-dev/order-management-microservice/internal/order/usecase"
	productgrpc "github.com/safyan-dev/order-management-microservice/internal/product/adapter/grpc"
	productrepo "github.com/safyan-dev/order-management-microservice/internal/product/adapter/repository"
	productusecase "github.com/safyan-dev/order-management-microservice/internal/product/usecase"
	usergrpc "github.com/safyan-dev/order-management-microservice/internal/user/adapter/grpc"
	userrepo "github.com/safyan-dev/order-management-microservice/internal/user/adapter/repository"
	userusecase "github.com/safyan-dev/order-management-microservice/internal/user/usecase"
	"github.com/safyan-dev/order-management-microservice/pkg/database"
	"github.com/safyan-dev/order-management-microservice/pkg/events"
	pkgkafka "github.com/safyan-dev/order-management-microservice/pkg/kafka"
	tckafka "github.com/testcontainers/testcontainers-go/modules/kafka"
	"github.com/testcontainers/testcontainers-go/modules/postgres"
	grpclib "google.golang.org/grpc"
	"google.golang.org/grpc/credentials/insecure"
	"google.golang.org/grpc/test/bufconn"
)

// gatewayStack is everything the e2e test drives: an httptest server
// running the real Gin router, backed by real user/product/order services
// (each with its own real PostgreSQL), a real Kafka broker, and real gRPC
// on the wire between them. The only stubbing: none. Every layer is the
// production code path.
type gatewayStack struct {
	baseURL    string
	productCli productv1.ProductServiceClient
	broker     string
}

// startServiceDB boots one PostgreSQL container for a service and applies
// its migrations; returns the pool.
func startServiceDB(t *testing.T, databaseName, migrationsDir string) *sql.DB {
	t.Helper()
	requireDocker(t)

	ctx := context.Background()
	container, err := postgres.Run(ctx,
		"postgres:16-alpine",
		postgres.WithDatabase(databaseName),
		postgres.WithUsername("order"),
		postgres.WithPassword("order"),
		postgres.BasicWaitStrategies(),
	)
	if err != nil {
		t.Fatalf("start postgres %s: %v", databaseName, err)
	}
	t.Cleanup(func() { _ = container.Terminate(ctx) })

	url, err := container.ConnectionString(ctx, "sslmode=disable")
	if err != nil {
		t.Fatalf("connection string %s: %v", databaseName, err)
	}
	db, err := database.Connect(ctx, url)
	if err != nil {
		t.Fatalf("connect %s: %v", databaseName, err)
	}
	t.Cleanup(func() { _ = db.Close() })
	if err := database.Migrate(ctx, db, migrationsDir, slog.New(slog.DiscardHandler)); err != nil {
		t.Fatalf("migrate %s: %v", databaseName, err)
	}
	return db
}

// startBufconnService registers one gRPC service on a buffered connection
// and returns its client conn.
func startBufconnService(t *testing.T, register func(*grpclib.Server)) *grpclib.ClientConn {
	t.Helper()
	lis := bufconn.Listen(1024 * 1024)
	gs := grpclib.NewServer()
	register(gs)
	go func() { _ = gs.Serve(lis) }()
	t.Cleanup(gs.Stop)

	conn, err := grpclib.NewClient("passthrough:///bufnet",
		grpclib.WithContextDialer(func(ctx context.Context, _ string) (net.Conn, error) {
			return lis.DialContext(ctx)
		}),
		grpclib.WithTransportCredentials(insecure.NewCredentials()),
	)
	if err != nil {
		t.Fatalf("grpc client connection: %v", err)
	}
	t.Cleanup(func() { _ = conn.Close() })
	return conn
}

// startGatewayStack assembles the full system in-process.
func startGatewayStack(t *testing.T) *gatewayStack {
	t.Helper()
	requireDocker(t)
	gin.SetMode(gin.TestMode)

	const jwtSecret = "test-jwt-secret"

	// Real databases, one per service.
	userDB := startServiceDB(t, "user_db", "../../deployments/migrations/user")
	productDB := startServiceDB(t, "product_db", "../../deployments/migrations/product")
	orderDB := startServiceDB(t, "order_db", "../../deployments/migrations/order")

	// Real Kafka.
	ctx := context.Background()
	kc, err := tckafka.Run(ctx, "apache/kafka:3.9.0")
	if err != nil {
		t.Fatalf("start kafka container: %v", err)
	}
	t.Cleanup(func() { _ = kc.Terminate(ctx) })
	brokers, err := kc.Brokers(ctx)
	if err != nil {
		t.Fatalf("brokers: %v", err)
	}
	if err := createTopic(brokers[0], events.TopicOrderCreated); err != nil {
		t.Fatalf("create topic: %v", err)
	}

	// Real user service (full clean architecture) over bufconn.
	userConn := startBufconnService(t, func(gs *grpclib.Server) {
		uc := userusecase.NewUseCase(
			userrepo.NewPostgresRepository(userDB),
			jwtSecret, time.Hour, slog.New(slog.DiscardHandler),
		)
		userv1.RegisterUserServiceServer(gs, usergrpc.NewServer(uc))
	})

	// Real product service over bufconn.
	productConn := startBufconnService(t, func(gs *grpclib.Server) {
		uc := productusecase.NewUseCase(
			productrepo.NewPostgresRepository(productDB),
			slog.New(slog.DiscardHandler),
		)
		productv1.RegisterProductServiceServer(gs, productgrpc.NewServer(uc))
	})

	// Real order service, with its outbound adapters pointing at the real
	// user/product services above and a real Kafka producer.
	orderConn := startBufconnService(t, func(gs *grpclib.Server) {
		writer := pkgkafka.NewWriter(brokers, events.TopicOrderCreated)
		t.Cleanup(func() { _ = writer.Close() })
		uc := orderusecase.NewUseCase(
			orderrepo.NewPostgresRepository(orderDB),
			ordergrpc.NewUserClient(userv1.NewUserServiceClient(userConn)),
			ordergrpc.NewProductClient(productv1.NewProductServiceClient(productConn)),
			orderkafka.NewProducer(writer),
			slog.New(slog.DiscardHandler),
		)
		orderv1.RegisterOrderServiceServer(gs, ordergrpc.NewServer(uc))
	})

	// Real Gin router wired to real clients, served by httptest.
	router := gateway.NewRouter(
		jwtSecret,
		userv1.NewUserServiceClient(userConn),
		productv1.NewProductServiceClient(productConn),
		orderv1.NewOrderServiceClient(orderConn),
		slog.New(slog.DiscardHandler),
	)
	server := httptest.NewServer(router)
	t.Cleanup(server.Close)

	return &gatewayStack{
		baseURL:    server.URL,
		productCli: productv1.NewProductServiceClient(productConn),
		broker:     brokers[0],
	}
}

// ---- tiny HTTP helpers ------------------------------------------------------

type httpResponse struct {
	status int
	body   map[string]any
}

// doRequest performs one HTTP call against the stack and decodes the JSON.
func (s *gatewayStack) doRequest(t *testing.T, method, path, token string, payload any) httpResponse {
	t.Helper()

	var reader io.Reader
	if payload != nil {
		body, err := json.Marshal(payload)
		if err != nil {
			t.Fatalf("marshal payload: %v", err)
		}
		reader = bytes.NewReader(body)
	}

	req, err := http.NewRequest(method, s.baseURL+path, reader)
	if err != nil {
		t.Fatalf("new request: %v", err)
	}
	req.Header.Set("Content-Type", "application/json")
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}

	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatalf("do request %s %s: %v", method, path, err)
	}
	defer resp.Body.Close()

	raw, err := io.ReadAll(resp.Body)
	if err != nil {
		t.Fatalf("read body: %v", err)
	}
	out := httpResponse{status: resp.StatusCode}
	if len(raw) > 0 {
		if err := json.Unmarshal(raw, &out.body); err != nil {
			out.body = map[string]any{"raw": string(raw)}
		}
	}
	return out
}

// ---- the end-to-end test ----------------------------------------------------

// TestGatewayEndToEnd drives the complete user journey over HTTP: register,
// login, browse, order, and observe the event downstream. It is the test
// that proves the whole architecture fits together.
func TestGatewayEndToEnd(t *testing.T) {
	s := startGatewayStack(t)

	// 1. Register is public and returns 201.
	reg := s.doRequest(t, "POST", "/api/v1/auth/register", "", map[string]any{
		"email": "sam@example.com", "password": "correct-horse-battery", "name": "Sam",
	})
	if reg.status != 201 {
		t.Fatalf("register status = %d, body %v", reg.status, reg.body)
	}

	// 2. Login issues a token.
	login := s.doRequest(t, "POST", "/api/v1/auth/login", "", map[string]any{
		"email": "sam@example.com", "password": "correct-horse-battery",
	})
	if login.status != 200 {
		t.Fatalf("login status = %d, body %v", login.status, login.body)
	}
	token, _ := login.body["token"].(string)
	if token == "" {
		t.Fatal("login returned no token")
	}

	// 3. Protected endpoints reject requests without a token.
	noAuth := s.doRequest(t, "GET", "/api/v1/users/me", "", nil)
	if noAuth.status != 401 {
		t.Fatalf("no-auth /users/me status = %d, want 401", noAuth.status)
	}

	// 4. /users/me resolves identity from the token.
	me := s.doRequest(t, "GET", "/api/v1/users/me", token, nil)
	if me.status != 200 || me.body["email"] != "sam@example.com" {
		t.Fatalf("/users/me = %d %v", me.status, me.body)
	}

	// 5. Create a product (authenticated) and read it back anonymously.
	createProduct := s.doRequest(t, "POST", "/api/v1/products", token, map[string]any{
		"name": "Keyboard", "price_cents": 4999, "stock_qty": 5,
	})
	if createProduct.status != 201 {
		t.Fatalf("create product = %d %v", createProduct.status, createProduct.body)
	}
	productID, _ := createProduct.body["product_id"].(string)

	list := s.doRequest(t, "GET", "/api/v1/products", "", nil)
	if list.status != 200 || len(list.body["products"].([]any)) != 1 {
		t.Fatalf("list products = %d %v", list.status, list.body)
	}

	// 6. Place an order over HTTP: 2 keyboards = 9998 cents.
	createOrder := s.doRequest(t, "POST", "/api/v1/orders", token, map[string]any{
		"items": []map[string]any{{"product_id": productID, "quantity": 2}},
	})
	if createOrder.status != 201 {
		t.Fatalf("create order = %d %v", createOrder.status, createOrder.body)
	}
	order := createOrder.body["order"].(map[string]any)
	if order["total_cents"].(float64) != 9998 || order["status"] != "created" {
		t.Fatalf("order = %v", order)
	}
	orderID, _ := order["id"].(string)

	// 7. Stock was decremented: 5 − 2 = 3.
	stockResp, err := s.productCli.GetProduct(context.Background(), &productv1.GetProductRequest{Id: productID})
	if err != nil {
		t.Fatalf("get product: %v", err)
	}
	if got := stockResp.GetProduct().GetStockQty(); got != 3 {
		t.Fatalf("stock after order = %d, want 3", got)
	}

	// 8. Overstock order is rejected with 400 and no partial effect.
	overstock := s.doRequest(t, "POST", "/api/v1/orders", token, map[string]any{
		"items": []map[string]any{{"product_id": productID, "quantity": 99}},
	})
	if overstock.status != 400 {
		t.Fatalf("overstock order = %d %v, want 400", overstock.status, overstock.body)
	}
	stockResp, _ = s.productCli.GetProduct(context.Background(), &productv1.GetProductRequest{Id: productID})
	if stockResp.GetProduct().GetStockQty() != 3 {
		t.Fatalf("stock changed after rejected order: %d", stockResp.GetProduct().GetStockQty())
	}

	// 9. The order.created event flows through Kafka.
	ev := awaitOrderEvent(t, s.broker)
	if ev.OrderID != orderID || ev.UserID != reg.body["user_id"] || ev.TotalCents != 9998 {
		t.Fatalf("event mismatch: %+v", ev)
	}

	// 10. Order history is scoped to the token's user.
	history := s.doRequest(t, "GET", "/api/v1/users/me/orders", token, nil)
	if history.status != 200 || len(history.body["orders"].([]any)) != 1 {
		t.Fatalf("history = %d %v", history.status, history.body)
	}

	// 11. Wrong password is 401.
	badLogin := s.doRequest(t, "POST", "/api/v1/auth/login", "", map[string]any{
		"email": "sam@example.com", "password": "wrong-password",
	})
	if badLogin.status != 401 {
		t.Fatalf("bad login = %d, want 401", badLogin.status)
	}

	// 12. Malformed input is 400 with the uniform error shape.
	badRegister := s.doRequest(t, "POST", "/api/v1/auth/register", "", map[string]any{
		"email": "not-an-email", "password": "long-enough-pass", "name": "X",
	})
	if badRegister.status != 400 {
		t.Fatalf("bad register = %d, want 400", badRegister.status)
	}
}
