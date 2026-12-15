// Package infrastructure wires the gateway: outbound gRPC connections,
// the Gin router, and the HTTP server with graceful shutdown.
package infrastructure

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"time"

	orderv1 "github.com/safyan-dev/order-management-microservice/gen/order/v1"
	productv1 "github.com/safyan-dev/order-management-microservice/gen/product/v1"
	userv1 "github.com/safyan-dev/order-management-microservice/gen/user/v1"
	"github.com/safyan-dev/order-management-microservice/internal/gateway"
	"github.com/safyan-dev/order-management-microservice/pkg/env"
	grpclib "google.golang.org/grpc"
	"google.golang.org/grpc/credentials/insecure"
)

// Run boots the gateway and blocks until the HTTP server stops. It returns
// nil on graceful shutdown.
func Run(ctx context.Context, addr string, log *slog.Logger) error {
	userConn, err := dial(env.MustString("USER_SERVICE_ADDR"))
	if err != nil {
		return fmt.Errorf("dial user service: %w", err)
	}
	defer userConn.Close()
	productConn, err := dial(env.MustString("PRODUCT_SERVICE_ADDR"))
	if err != nil {
		return fmt.Errorf("dial product service: %w", err)
	}
	defer productConn.Close()
	orderConn, err := dial(env.MustString("ORDER_SERVICE_ADDR"))
	if err != nil {
		return fmt.Errorf("dial order service: %w", err)
	}
	defer orderConn.Close()

	router := gateway.NewRouter(
		env.MustString("GATEWAY_JWT_SECRET"),
		userv1.NewUserServiceClient(userConn),
		productv1.NewProductServiceClient(productConn),
		orderv1.NewOrderServiceClient(orderConn),
		log,
	)

	srv := &http.Server{
		Addr:              addr,
		Handler:           router,
		ReadHeaderTimeout: 5 * time.Second,
	}

	// Shutdown: the context fires on SIGINT/SIGTERM; give in-flight
	// requests up to 10s to finish, then exit.
	go func() {
		<-ctx.Done()
		shutdownCtx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		_ = srv.Shutdown(shutdownCtx)
	}()

	log.Info("gateway listening", "addr", addr)
	if err := srv.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
		return fmt.Errorf("serve http: %w", err)
	}
	return nil
}

func dial(addr string) (*grpclib.ClientConn, error) {
	conn, err := grpclib.NewClient(addr, grpclib.WithTransportCredentials(insecure.NewCredentials()))
	if err != nil {
		return nil, fmt.Errorf("new client %s: %w", addr, err)
	}
	return conn, nil
}
