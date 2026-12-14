// Package domain holds the user entity and the business rules around it.
// This layer imports nothing from protobuf, the database or the network —
// it is pure Go so it can be reasoned about and tested in isolation.
package domain

import (
	"strings"
	"time"
)

// User is an account that can log in and place orders. The password hash
// lives on the entity because persistence needs it, but business code must
// never log it or return it through any API.
type User struct {
	ID           string
	Email        string
	PasswordHash string
	Name         string
	CreatedAt    time.Time
}

// MinPasswordLength is the weakest password the system accepts.
const MinPasswordLength = 8

// Validate enforces the invariants a user must satisfy at creation time.
// The email is stored lowercased, so uniqueness checks cannot be fooled by
// case differences.
func (u *User) Validate() error {
	if err := ValidateEmail(u.Email); err != nil {
		return err
	}
	if strings.TrimSpace(u.Name) == "" {
		return ErrInvalidName
	}
	return nil
}

// ValidateEmail checks the minimal shape an address must have. It is
// deliberately not a full RFC 5322 parser: the goal is to catch obvious
// garbage, not to be a reference implementation.
func ValidateEmail(email string) error {
	email = strings.TrimSpace(email)
	if email == "" {
		return ErrInvalidEmail
	}
	at := strings.Index(email, "@")
	if at <= 0 || at == len(email)-1 {
		return ErrInvalidEmail
	}
	return nil
}

// NormalizeEmail lowercases and trims an address before it is stored or
// looked up, so "Sam@Example.COM" and "sam@example.com" are the same user.
func NormalizeEmail(email string) string {
	return strings.ToLower(strings.TrimSpace(email))
}
