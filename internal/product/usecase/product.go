// Package usecase is the application layer of the product service: catalog
// management and stock reservation, expressed against interfaces so the
// storage technology stays swappable.
package usecase

import (
	"context"
	"log/slog"

	"github.com/safyan-dev/order-management-microservice/internal/product/domain"
)

// ProductRepository is the persistence port.
type ProductRepository interface {
	Create(ctx context.Context, p *domain.Product) error
	List(ctx context.Context) ([]domain.Product, error)
	GetByID(ctx context.Context, id string) (*domain.Product, error)
	// ReserveStock atomically decrements stock for every item or nothing
	// at all. Implementations must return domain.ErrInsufficientStock when
	// any quantity exceeds availability, and describe what was reserved
	// so callers can price their order lines.
	ReserveStock(ctx context.Context, items []domain.OrderItem) ([]domain.ReservedItem, error)
}

// UseCase owns the product business flows.
type UseCase struct {
	repo ProductRepository
	log  *slog.Logger
}

// NewUseCase constructs the application layer.
func NewUseCase(repo ProductRepository, log *slog.Logger) *UseCase {
	return &UseCase{repo: repo, log: log}
}

// Create adds a product to the catalog and returns its id.
func (uc *UseCase) Create(ctx context.Context, name string, priceCents int64, stockQty int32) (string, error) {
	p := &domain.Product{Name: name, PriceCents: priceCents, StockQty: stockQty}
	if err := p.Validate(); err != nil {
		return "", err
	}
	if err := uc.repo.Create(ctx, p); err != nil {
		return "", err
	}
	uc.log.Info("product created", "product_id", p.ID, "name", p.Name)
	return p.ID, nil
}

// List returns the whole catalog.
func (uc *UseCase) List(ctx context.Context) ([]domain.Product, error) {
	return uc.repo.List(ctx)
}

// Get returns one product by id.
func (uc *UseCase) Get(ctx context.Context, id string) (*domain.Product, error) {
	return uc.repo.GetByID(ctx, id)
}

// Reserve locks stock for an order and returns what was reserved, so the
// caller can price its order lines. The usecase performs the cheap
// structural checks here and delegates the atomic decrement to the
// repository, which is the only place that can make it transactional.
func (uc *UseCase) Reserve(ctx context.Context, items []domain.OrderItem) ([]domain.ReservedItem, error) {
	if len(items) == 0 {
		return nil, domain.ErrInvalidReservation
	}
	for _, it := range items {
		if it.Quantity <= 0 {
			return nil, domain.ErrInvalidReservation
		}
	}
	reserved, err := uc.repo.ReserveStock(ctx, items)
	if err != nil {
		return nil, err
	}
	uc.log.Info("stock reserved", "items", len(reserved))
	return reserved, nil
}
