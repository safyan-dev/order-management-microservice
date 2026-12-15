// Command api-gateway runs the HTTP gateway binary: the single public
// entrypoint of the system.
package main

import (
	"context"
	"os"
	"os/signal"
	"syscall"

	"github.com/safyan-dev/order-management-microservice/internal/gateway/infrastructure"
	"github.com/safyan-dev/order-management-microservice/pkg/env"
	"github.com/safyan-dev/order-management-microservice/pkg/logger"
)

func main() {
	log := logger.New(env.String("LOG_LEVEL", "info"))
	log.Info("starting api gateway")

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	if err := infrastructure.Run(ctx, env.String("GATEWAY_HTTP_ADDR", ":8080"), log); err != nil {
		log.Error("gateway stopped", "error", err)
		os.Exit(1)
	}
}
