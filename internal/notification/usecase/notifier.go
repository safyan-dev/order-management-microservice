// Package usecase contains the notification service's application layer.
// The service has no database: it reacts to events. Today the only
// "notification" is a structured log entry plus an email stub — the point
// of the service is the event-driven pattern, not the delivery channel.
package usecase

import (
	"context"
	"errors"
	"fmt"
	"log/slog"

	"github.com/safyan-dev/order-management-microservice/pkg/events"
)

// EventHandler is the contract the Kafka adapter (infrastructure) calls.
// Declaring it here keeps the dependency direction correct: the adapter
// depends on the usecase, never the reverse.
type EventHandler interface {
	HandleOrderCreated(ctx context.Context, ev events.OrderCreated) error
}

// Notifier implements EventHandler.
type Notifier struct {
	log *slog.Logger
}

// NewNotifier constructs the application layer.
func NewNotifier(log *slog.Logger) *Notifier {
	return &Notifier{log: log}
}

// HandleOrderCreated processes one order.created event. Returning an error
// tells the adapter the message was not processed and should be redelivered
// — that is the whole at-least-once contract: never acknowledge work you
// did not finish.
func (n *Notifier) HandleOrderCreated(ctx context.Context, ev events.OrderCreated) error {
	if ev.OrderID == "" {
		return errors.New("event has no order id")
	}

	n.log.Info("order notification",
		"order_id", ev.OrderID,
		"user_id", ev.UserID,
		"total_cents", ev.TotalCents,
		"items", len(ev.Items),
	)

	// sendEmail is the delivery stub; a real implementation would use an
	// SMTP client or a provider API and must stay idempotent — Kafka
	// redelivers messages after failures, so the same order may arrive
	// twice.
	if err := n.sendEmail(ctx, ev); err != nil {
		return fmt.Errorf("send email: %w", err)
	}
	return nil
}

// sendEmail is a stub: it only logs. Keeping the signature makes swapping
// in a real provider a one-function change.
func (n *Notifier) sendEmail(ctx context.Context, ev events.OrderCreated) error {
	n.log.Debug("email stub", "to_user", ev.UserID, "order_id", ev.OrderID)
	return nil
}
