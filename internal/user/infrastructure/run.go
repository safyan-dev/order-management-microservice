// Package infrastructure wires the user service together: configuration,
// database, migration, adapters and the gRPC server. This is the only file
// in the service that knows how all the pieces connect — main() just calls
// Run and waits.
package infrastructure

import (
	"context"
	"fmt"
	"log/slog"
	"net"
	"time"

	"github.com/safyan-dev/order-management-microservice/gen/user/v1"
	usergrpc "github.com/safyan-dev/order-management-microservice/internal/user/adapter/grpc"
	"github.com/safyan-dev/order-management-microservice/internal/user/adapter/repository"
	"github.com/safyan-dev/order-management-microservice/internal/user/usecase"
	"github.com/safyan-dev/order-management-microservice/pkg/database"
	"github.com/safyan-dev/order-management-microservice/pkg/env"
	grpclib "google.golang.org/grpc"
)

// Run boots the user service and blocks until the gRPC server stops.
// addr is the listen address, migrationsDir the folder with SQL files.
func Run(ctx context.Context, addr, migrationsDir string, log *slog.Logger) error {
	// 1. Persistence: open the pool, then apply pending migrations.
	db, err := database.Connect(ctx, env.MustString("USER_DATABASE_URL"))
	if err != nil {
		return fmt.Errorf("connect database: %w", err)
	}
	defer db.Close()
	if err := database.Migrate(ctx, db, migrationsDir, log); err != nil {
		return fmt.Errorf("migrate: %w", err)
	}

	// 2. Application layer with adapters injected. The usecase only ever
	//    sees the interfaces it declared, never the concrete types below.
	uc := usecase.NewUseCase(
		repository.NewPostgresRepository(db),
		env.MustString("USER_JWT_SECRET"),
		env.Duration("JWT_TTL", 24*time.Hour),
		log,
	)

	// 3. Inbound transport: serve the gRPC service.
	lis, err := net.Listen("tcp", addr)
	if err != nil {
		return fmt.Errorf("listen %s: %w", addr, err)
	}
	gs := grpclib.NewServer()
	userv1.RegisterUserServiceServer(gs, usergrpc.NewServer(uc))

	log.Info("user service listening", "addr", addr)
	go func() {
		<-ctx.Done()
		log.Info("shutting down user service")
		gs.GracefulStop()
	}()
	if err := gs.Serve(lis); err != nil {
		return fmt.Errorf("serve: %w", err)
	}
	return nil
}
