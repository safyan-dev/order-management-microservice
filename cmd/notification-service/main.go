// Command notification-service runs the notification service binary: a
// Kafka consumer that reacts to order.created events.
package main

import (
	"context"
	"os"
	"os/signal"
	"strings"
	"syscall"

	"github.com/safyan-dev/order-management-microservice/internal/notification/infrastructure"
	"github.com/safyan-dev/order-management-microservice/pkg/env"
	"github.com/safyan-dev/order-management-microservice/pkg/logger"
)

func main() {
	log := logger.New(env.String("LOG_LEVEL", "info"))
	log.Info("starting notification service")

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	brokers := strings.Split(env.String("KAFKA_BROKERS", "kafka:9092"), ",")
	if err := infrastructure.Run(ctx, brokers, log); err != nil {
		log.Error("notification service stopped", "error", err)
		os.Exit(1)
	}
}
