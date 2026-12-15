// Package usecase declares the ports (interfaces) the order application
// layer depends on. Everything the order service touches — its own
// database, the user service, the product service, the event bus — is an
// interface here. That is what makes the orchestration logic testable with
// stubs and keeps the dependency rule intact.
package usecase

import (
	"context"

	"github.com/safyan-dev/order-management-microservice/internal/order/domain"
	"github.com/safyan-dev/order-management-microservice/pkg/events"
)

// OrderRepository persists orders owned by this service.
type OrderRepository interface {
	Create(ctx context.Context, o *domain.Order) error
	GetByID(ctx context.Context, id string) (*domain.Order, error)
	ListByUser(ctx context.Context, userID string) ([]domain.Order, error)
}

// UserInfo is the slice of a user profile the order flow needs.
type UserInfo struct {
	ID    string
	Email string
	Name  string
}

// UserClient is the outbound port to the user service.
type UserClient interface {
	GetUser(ctx context.Context, userID string) (*UserInfo, error)
}

// ProductClient is the outbound port to the product service. A successful
// reserve returns the reserved products, priced at reservation time.
type ProductClient interface {
	ReserveStock(ctx context.Context, items []domain.ReserveItem) ([]domain.ReservedProduct, error)
}

// EventPublisher is the outbound port to Kafka. The usecase does not know
// it is Kafka; it knows events get published.
type EventPublisher interface {
	PublishOrderCreated(ctx context.Context, ev events.OrderCreated) error
}
