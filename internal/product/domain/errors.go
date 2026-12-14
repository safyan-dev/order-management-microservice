// Package domain: errors returned by product business rules. The gRPC
// adapter maps these to status codes at the network edge.
package domain

import "errors"

var (
	// ErrInvalidName is returned when the product name is empty.
	ErrInvalidName = errors.New("product name must not be empty")

	// ErrInvalidPrice is returned for a negative price.
	ErrInvalidPrice = errors.New("price must not be negative")

	// ErrInvalidStock is returned for a negative stock quantity.
	ErrInvalidStock = errors.New("stock must not be negative")

	// ErrProductNotFound is returned when no product matches an id.
	ErrProductNotFound = errors.New("product not found")

	// ErrInsufficientStock is returned when an order asks for more units
	// of some product than exist in stock. Reserving stock is atomic, so
	// this leaves the catalog untouched.
	ErrInsufficientStock = errors.New("insufficient stock")

	// ErrInvalidReservation is returned when a reservation request is
	// structurally invalid: no items, or a non-positive quantity.
	ErrInvalidReservation = errors.New("invalid reservation")
)
