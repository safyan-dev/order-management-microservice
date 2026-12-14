// Command user-service runs the user service binary. It stays deliberately
// thin: everything real happens in internal/user/infrastructure, so the
// composition root is easy to find and test.
package main

import (
	"context"
	"os"
	"os/signal"
	"syscall"

	"github.com/safyan-dev/order-management-microservice/internal/user/infrastructure"
	"github.com/safyan-dev/order-management-microservice/pkg/env"
	"github.com/safyan-dev/order-management-microservice/pkg/logger"
)

func main() {
	log := logger.New(env.String("LOG_LEVEL", "info"))
	log.Info("starting user service")

	// A context cancelled on SIGINT/SIGTERM drives graceful shutdown all
	// the way down: gRPC stops accepting, in-flight calls drain, then the
	// process exits.
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	if err := infrastructure.Run(ctx, env.String("USER_SERVICE_GRPC_ADDR", ":50051"), "deployments/migrations/user", log); err != nil {
		log.Error("user service stopped", "error", err)
		os.Exit(1)
	}
}
