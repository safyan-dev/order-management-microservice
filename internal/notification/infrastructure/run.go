// Package infrastructure wires the notification service: reader over
// Kafka, application layer, consume loop. There is no database — the
// service is stateless and derives all data from the events it consumes.
package infrastructure

import (
	"context"
	"fmt"
	"log/slog"

	kafkaadapter "github.com/safyan-dev/order-management-microservice/internal/notification/adapter/kafka"
	"github.com/safyan-dev/order-management-microservice/internal/notification/usecase"
	"github.com/safyan-dev/order-management-microservice/pkg/env"
	"github.com/safyan-dev/order-management-microservice/pkg/events"
	"github.com/safyan-dev/order-management-microservice/pkg/kafka"
)

// Run boots the notification service and blocks until ctx is cancelled.
func Run(ctx context.Context, brokers []string, log *slog.Logger) error {
	// The consumer group id must be stable across replicas of the same
	// service: Kafka uses it to share partitions between them.
	reader := kafka.NewReader(
		brokers,
		env.String("KAFKA_TOPIC_ORDER_CREATED", events.TopicOrderCreated),
		env.String("NOTIFICATION_CONSUMER_GROUP", "notification-service"),
	)
	defer reader.Close()

	consumer := kafkaadapter.NewConsumer(reader, usecase.NewNotifier(log), log)

	log.Info("notification service starting", "brokers", brokers)
	if err := consumer.Run(ctx); err != nil {
		return fmt.Errorf("consume: %w", err)
	}
	return nil
}
