// Package infrastructure wires the product service: config, database,
// migration, adapters and gRPC server. main() calls Run and waits.
package infrastructure

import (
	"context"
	"fmt"
	"log/slog"
	"net"

	productv1 "github.com/safyan-dev/order-management-microservice/gen/product/v1"
	productgrpc "github.com/safyan-dev/order-management-microservice/internal/product/adapter/grpc"
	"github.com/safyan-dev/order-management-microservice/internal/product/adapter/repository"
	"github.com/safyan-dev/order-management-microservice/internal/product/usecase"
	"github.com/safyan-dev/order-management-microservice/pkg/database"
	"github.com/safyan-dev/order-management-microservice/pkg/env"
	grpclib "google.golang.org/grpc"
)

// Run boots the product service and blocks until the server stops.
func Run(ctx context.Context, addr, migrationsDir string, log *slog.Logger) error {
	db, err := database.Connect(ctx, env.MustString("PRODUCT_DATABASE_URL"))
	if err != nil {
		return fmt.Errorf("connect database: %w", err)
	}
	defer db.Close()
	if err := database.Migrate(ctx, db, migrationsDir, log); err != nil {
		return fmt.Errorf("migrate: %w", err)
	}

	uc := usecase.NewUseCase(repository.NewPostgresRepository(db), log)

	lis, err := net.Listen("tcp", addr)
	if err != nil {
		return fmt.Errorf("listen %s: %w", addr, err)
	}
	gs := grpclib.NewServer()
	productv1.RegisterProductServiceServer(gs, productgrpc.NewServer(uc))

	log.Info("product service listening", "addr", addr)
	go func() {
		<-ctx.Done()
		log.Info("shutting down product service")
		gs.GracefulStop()
	}()
	if err := gs.Serve(lis); err != nil {
		return fmt.Errorf("serve: %w", err)
	}
	return nil
}
