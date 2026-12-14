// Package domain: errors returned by user business rules. Usecases return
// these directly; the gRPC adapter maps them to status codes at the edge.
package domain

import "errors"

var (
	// ErrInvalidEmail is returned for a malformed or empty email address.
	ErrInvalidEmail = errors.New("invalid email")

	// ErrInvalidName is returned when the display name is empty.
	ErrInvalidName = errors.New("name must not be empty")

	// ErrPasswordTooShort is returned when a password does not meet the
	// minimum length requirement.
	ErrPasswordTooShort = errors.New("password too short")

	// ErrEmailTaken is returned when registering an address that already
	// has an account.
	ErrEmailTaken = errors.New("email already registered")

	// ErrUserNotFound is returned when no account matches a given id.
	ErrUserNotFound = errors.New("user not found")

	// ErrInvalidCredentials is returned on login when the email exists but
	// the password does not match. The same error is returned for unknown
	// emails so attackers cannot use the difference to probe accounts.
	ErrInvalidCredentials = errors.New("invalid credentials")
)
