// Package domain holds the product entity and catalog rules. Pure Go —
// no protobuf, no database, no network imports.
package domain

import "strings"

// Product is a catalog item. Prices are integer cents to avoid floating
// point money; quantities are small non-negative integers.
type Product struct {
	ID         string
	Name       string
	PriceCents int64
	StockQty   int32
}

// OrderItem is a product reference inside an order request: which product
// and how many. It lives here because reserving stock is a product-domain
// operation regardless of which service asks for it.
type OrderItem struct {
	ProductID string
	Quantity  int32
}

// ReservedItem describes one successfully reserved product, with the data
// the caller needs to build its order line: name and unit price at
// reservation time.
type ReservedItem struct {
	ProductID      string
	ProductName    string
	UnitPriceCents int64
}

// Validate enforces catalog invariants at creation time.
func (p *Product) Validate() error {
	if strings.TrimSpace(p.Name) == "" {
		return ErrInvalidName
	}
	if p.PriceCents < 0 {
		return ErrInvalidPrice
	}
	if p.StockQty < 0 {
		return ErrInvalidStock
	}
	return nil
}
