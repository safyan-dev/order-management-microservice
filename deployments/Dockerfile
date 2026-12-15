# syntax=docker/dockerfile:1

# One multi-stage Dockerfile builds every service: --build-arg selects the
# cmd/<SERVICE> target. Static binary (CGO_ENABLED=0) on a minimal base.

FROM golang:1.27-alpine AS build
ARG SERVICE
WORKDIR /src

# Cache the module download separately from the source build.
COPY go.mod go.sum ./
RUN go mod download

COPY . .
RUN CGO_ENABLED=0 go build -trimpath -ldflags="-s -w" -o /out/app ./cmd/${SERVICE}

FROM alpine:3.20
# Non-root runtime user; the binary never listens on privileged ports.
RUN adduser -D -H app
COPY --from=build /out/app /app/main
# Each service applies its own SQL migrations at startup.
COPY deployments/migrations /app/deployments/migrations
USER app
WORKDIR /app
ENTRYPOINT ["/app/main"]
