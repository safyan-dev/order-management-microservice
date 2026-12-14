// Command product-service runs the product service binary.
package main

import (
	"context"
	"os"
	"os/signal"
	"syscall"

	"github.com/safyan-dev/order-management-microservice/internal/product/infrastructure"
	"github.com/safyan-dev/order-management-microservice/pkg/env"
	"github.com/safyan-dev/order-management-microservice/pkg/logger"
)

func main() {
	log := logger.New(env.String("LOG_LEVEL", "info"))
	log.Info("starting product service")

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	if err := infrastructure.Run(ctx, env.String("PRODUCT_SERVICE_GRPC_ADDR", ":50052"), "deployments/migrations/product", log); err != nil {
		log.Error("product service stopped", "error", err)
		os.Exit(1)
	}
}
