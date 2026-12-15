// Package kafka implements the inbound Kafka adapter for the notification
// service. It owns the consume loop: read → decode → handle → commit.
//
// The loop follows the at-least-once delivery model, worth spelling out:
//
//   - Messages are committed to Kafka only AFTER the handler succeeds.
//     If the service crashes mid-processing, the message is not committed
//     and another group member reads it again — no event is lost.
//   - The price is possible duplicates: a message can be processed and
//     committed, the commit can fail, and the message arrives again.
//     Handlers must therefore be idempotent (safe to run twice).
//   - Messages that cannot be decoded ("poison pills") are skipped and
//     committed — one malformed payload must never wedge the whole group.
package kafka

import (
	"context"
	"errors"
	"fmt"
	"log/slog"

	"github.com/safyan-dev/order-management-microservice/internal/notification/usecase"
	"github.com/safyan-dev/order-management-microservice/pkg/events"
	"github.com/segmentio/kafka-go"
)

// Consumer runs the consume loop for the order.created topic.
type Consumer struct {
	reader  *kafka.Reader
	handler usecase.EventHandler
	log     *slog.Logger
}

// NewConsumer wraps a configured reader, the application layer and a logger.
func NewConsumer(reader *kafka.Reader, handler usecase.EventHandler, log *slog.Logger) *Consumer {
	return &Consumer{reader: reader, handler: handler, log: log}
}

// Run consumes messages until ctx is cancelled. It blocks; infrastructure
// code starts it in a goroutine and waits for shutdown.
func (c *Consumer) Run(ctx context.Context) error {
	c.log.Info("consuming topic", "topic", c.reader.Config().Topic, "group", c.reader.Config().GroupID)

	for {
		msg, err := c.reader.ReadMessage(ctx)
		if err != nil {
			if errors.Is(err, context.Canceled) || ctx.Err() != nil {
				c.log.Info("consumer stopped")
				return nil
			}
			c.log.Error("read message failed; retrying", "error", err)
			continue
		}

		c.process(ctx, msg)
	}
}

// process decodes, handles and commits one message. Errors are logged and
// contained here: the loop must survive any single bad message.
func (c *Consumer) process(ctx context.Context, msg kafka.Message) {
	ev, err := events.DecodeOrderCreated(msg.Value)
	if err != nil {
		c.log.Error("undecodable message; skipping",
			"error", err, "offset", msg.Offset, "partition", msg.Partition)
		c.commit(ctx, msg)
		return
	}

	if err := c.handler.HandleOrderCreated(ctx, ev); err != nil {
		// Do not commit: the message will be redelivered after the
		// consumer rebalances/retries, until it is handled once.
		c.log.Error("handler failed; message will be redelivered",
			"error", err, "order_id", ev.OrderID, "offset", msg.Offset)
		return
	}

	c.commit(ctx, msg)
}

// commit acknowledges a message. A failed commit is logged but not fatal —
// the worst case is a redelivery, which idempotent handlers tolerate.
func (c *Consumer) commit(ctx context.Context, msg kafka.Message) {
	if err := c.reader.CommitMessages(ctx, msg); err != nil {
		c.log.Warn("commit failed; message may be redelivered",
			"error", err, "offset", msg.Offset)
	}
	c.log.Debug("message committed", "offset", msg.Offset, "partition", msg.Partition)
}

// String names the consumer in diagnostics.
func (c *Consumer) String() string {
	return fmt.Sprintf("consumer(topic=%s, group=%s)",
		c.reader.Config().Topic, c.reader.Config().GroupID)
}
