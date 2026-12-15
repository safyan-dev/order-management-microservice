// Package usecase contains the order application layer. CreateOrder is the
// orchestration this service exists for: verify the user, reserve stock,
// persist, then announce the event — synchronous gRPC calls for the parts
// that must succeed atomically, an asynchronous event for the parts that
// only need to know.
package usecase

import (
	"context"
	"log/slog"

	"github.com/safyan-dev/order-management-microservice/internal/order/domain"
	"github.com/safyan-dev/order-management-microservice/pkg/events"
)

// UseCase wires the ports together and owns the business flows.
type UseCase struct {
	repo      OrderRepository
	users     UserClient
	products  ProductClient
	publisher EventPublisher
	log       *slog.Logger
}

// NewUseCase constructs the application layer.
func NewUseCase(repo OrderRepository, users UserClient, products ProductClient, publisher EventPublisher, log *slog.Logger) *UseCase {
	return &UseCase{repo: repo, users: users, products: products, publisher: publisher, log: log}
}

// CreateOrder runs the full order flow:
//
//  1. Validate the request shape (no network calls).
//  2. Verify the user exists — a synchronous gRPC call, because an order
//     for a missing user must never be persisted.
//  3. Reserve stock — synchronous too, and transactional on the product
//     side: either every item is locked or the order fails.
//  4. Persist the order.
//  5. Publish order.created. This step is deliberately asynchronous: the
//     order is already a fact, so notification consumers only observe it.
//
// Trade-off worth knowing: between steps 4 and 5 the process can crash,
// leaving an order with no event. Production systems solve this with the
// transactional outbox pattern (commit the event in the same transaction,
// a relay publishes it); it is listed as future work.
func (uc *UseCase) CreateOrder(ctx context.Context, userID string, items []domain.ReserveItem) (*domain.Order, error) {
	if len(items) == 0 {
		return nil, domain.ErrEmptyOrder
	}
	for _, it := range items {
		if it.Quantity <= 0 {
			return nil, domain.ErrInvalidQuantity
		}
	}

	user, err := uc.users.GetUser(ctx, userID)
	if err != nil {
		return nil, err
	}

	reserved, err := uc.products.ReserveStock(ctx, items)
	if err != nil {
		return nil, err
	}

	quantities := make(map[string]int32, len(items))
	for _, it := range items {
		quantities[it.ProductID] = it.Quantity
	}
	order := domain.NewOrder(user.ID, reserved, quantities)
	if err := order.Validate(); err != nil {
		return nil, err
	}

	if err := uc.repo.Create(ctx, order); err != nil {
		return nil, err
	}
	uc.log.Info("order created", "order_id", order.ID, "user_id", order.UserID, "total_cents", order.TotalCents)

	// Build the event from the persisted order. A publish failure does not
	// roll the order back — it is logged and the order still succeeds.
	ev := events.OrderCreated{
		OrderID:    order.ID,
		UserID:     order.UserID,
		TotalCents: order.TotalCents,
		CreatedAt:  order.CreatedAt,
	}
	for _, it := range order.Items {
		ev.Items = append(ev.Items, events.OrderItem{
			ProductID:      it.ProductID,
			ProductName:    it.ProductName,
			Quantity:       it.Quantity,
			UnitPriceCents: it.UnitPriceCents,
		})
	}
	if err := uc.publisher.PublishOrderCreated(ctx, ev); err != nil {
		uc.log.Error("event publish failed; order exists without notification",
			"error", err, "order_id", order.ID)
	}

	return order, nil
}

// GetOrder returns one order by id.
func (uc *UseCase) GetOrder(ctx context.Context, id string) (*domain.Order, error) {
	return uc.repo.GetByID(ctx, id)
}

// ListOrdersByUser returns every order a user placed.
func (uc *UseCase) ListOrdersByUser(ctx context.Context, userID string) ([]domain.Order, error) {
	return uc.repo.ListByUser(ctx, userID)
}
