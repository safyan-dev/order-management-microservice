// Package domain holds the order entity and its business rules. Pure Go —
// no protobuf, database, gRPC or Kafka imports.
package domain

import "time"

// StatusCreated is the only status this minimal system assigns. A real
// system would grow statuses (paid, shipped, cancelled) with allowed
// transitions modelled here.
const StatusCreated = "created"

// OrderItem is one line of an order, priced at reservation time. Prices
// are captured on the order, not looked up later: later price changes must
// not rewrite history.
type OrderItem struct {
	ProductID      string
	ProductName    string
	Quantity       int32
	UnitPriceCents int64
}

// ReserveItem is what an order asks the product service for: a product and
// a quantity, before price and name are known.
type ReserveItem struct {
	ProductID string
	Quantity  int32
}

// ReservedProduct is what the product service returns after a successful
// reservation: the data needed to price the order line.
type ReservedProduct struct {
	ProductID      string
	ProductName    string
	UnitPriceCents int64
}

// Order aggregates items a user purchased in one transaction.
type Order struct {
	ID         string
	UserID     string
	Items      []OrderItem
	TotalCents int64
	Status     string
	CreatedAt  time.Time
}

// NewOrder builds an order from reservation results, computing the total.
// Line prices come from the reservation, never from the client.
func NewOrder(userID string, reserved []ReservedProduct, quantities map[string]int32) *Order {
	items := make([]OrderItem, 0, len(reserved))
	for _, r := range reserved {
		items = append(items, OrderItem{
			ProductID:      r.ProductID,
			ProductName:    r.ProductName,
			Quantity:       quantities[r.ProductID],
			UnitPriceCents: r.UnitPriceCents,
		})
	}
	o := &Order{
		UserID: userID,
		Items:  items,
		Status: StatusCreated,
	}
	o.TotalCents = computeTotal(items)
	return o
}

// computeTotal sums quantity × unit price across lines. Integer cents keep
// the arithmetic exact.
func computeTotal(items []OrderItem) int64 {
	var total int64
	for _, it := range items {
		total += int64(it.Quantity) * it.UnitPriceCents
	}
	return total
}

// Validate enforces order invariants at creation time.
func (o *Order) Validate() error {
	if len(o.Items) == 0 {
		return ErrEmptyOrder
	}
	for _, it := range o.Items {
		if it.Quantity <= 0 {
			return ErrInvalidQuantity
		}
		if it.UnitPriceCents < 0 {
			return ErrInvalidPrice
		}
	}
	return nil
}
