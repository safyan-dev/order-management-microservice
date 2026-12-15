// Command order-service runs the order service binary.
package main

import (
	"context"
	"os"
	"os/signal"
	"syscall"

	"github.com/safyan-dev/order-management-microservice/internal/order/infrastructure"
	"github.com/safyan-dev/order-management-microservice/pkg/env"
	"github.com/safyan-dev/order-management-microservice/pkg/logger"
)

func main() {
	log := logger.New(env.String("LOG_LEVEL", "info"))
	log.Info("starting order service")

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	if err := infrastructure.Run(ctx, env.String("ORDER_SERVICE_GRPC_ADDR", ":50053"), "deployments/migrations/order", log); err != nil {
		log.Error("order service stopped", "error", err)
		os.Exit(1)
	}
}
