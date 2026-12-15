// Package domain: errors returned by order business rules. The gRPC
// adapters translate them at both edges — inbound (this service serving
// requests) and outbound (this service calling others).
package domain

import "errors"

var (
	// ErrEmptyOrder is returned when an order has no items.
	ErrEmptyOrder = errors.New("order must have at least one item")

	// ErrInvalidQuantity is returned for a non-positive item quantity.
	ErrInvalidQuantity = errors.New("item quantity must be positive")

	// ErrInvalidPrice is returned for a negative unit price.
	ErrInvalidPrice = errors.New("unit price must not be negative")

	// ErrOrderNotFound is returned when no order matches a given id.
	ErrOrderNotFound = errors.New("order not found")

	// ErrUserNotFound is returned when the user placing an order does not
	// exist. It mirrors the user service's NotFound, translated by the
	// outbound client adapter.
	ErrUserNotFound = errors.New("user not found")

	// ErrProductNotFound is returned when some product in the order does
	// not exist. Mirrors the product service's NotFound.
	ErrProductNotFound = errors.New("product not found")

	// ErrInsufficientStock is returned when the product service could not
	// reserve every item. Mirrors ResourceExhausted from the product side.
	ErrInsufficientStock = errors.New("insufficient stock")
)
