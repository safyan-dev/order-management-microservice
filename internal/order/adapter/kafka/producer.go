// Package kafka implements the order service's EventPublisher port on top
// of the shared kafka wrapper. It is deliberately tiny: encode the event,
// write it to the topic, fail loudly if the broker does not acknowledge.
package kafka

import (
	"context"
	"fmt"

	"github.com/safyan-dev/order-management-microservice/pkg/events"
	"github.com/segmentio/kafka-go"
)

// Producer publishes order events.
type Producer struct {
	writer *kafka.Writer
}

// NewProducer wraps an open kafka-go writer.
func NewProducer(writer *kafka.Writer) *Producer {
	return &Producer{writer: writer}
}

// PublishOrderCreated writes one order.created event. The order id is the
// message key: Kafka guarantees per-partition ordering, so all events of
// one order are ordered relative to each other — consumers that care about
// per-order sequence see them in order.
func (p *Producer) PublishOrderCreated(ctx context.Context, ev events.OrderCreated) error {
	body, err := ev.Encode()
	if err != nil {
		return fmt.Errorf("encode order event: %w", err)
	}
	if err := p.writer.WriteMessages(ctx, kafka.Message{
		Key:   []byte(ev.OrderID),
		Value: body,
		Time:  ev.CreatedAt,
	}); err != nil {
		return fmt.Errorf("write order.created: %w", err)
	}
	return nil
}

// Close flushes pending messages. Infrastructure calls it at shutdown.
func (p *Producer) Close() error {
	return p.writer.Close()
}
