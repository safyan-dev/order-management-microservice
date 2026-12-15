// Package usecase contains the application layer of the user service: what
// the service *does*, expressed against interfaces (ports) instead of
// concrete technologies. The same usecase could run on any database that
// implements UserRepository — swapping PostgreSQL for something else would
// touch only the adapter package.
package usecase

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"strings"
	"time"

	"github.com/safyan-dev/order-management-microservice/internal/user/domain"
	"github.com/safyan-dev/order-management-microservice/pkg/auth"
)

// UserRepository is the persistence port. Every method takes a context so
// the database work is cancelable and carries request deadlines.
type UserRepository interface {
	Create(ctx context.Context, u *domain.User) error
	GetByID(ctx context.Context, id string) (*domain.User, error)
	GetByEmail(ctx context.Context, email string) (*domain.User, error)
}

// UseCase wires the ports together and owns the business flows.
type UseCase struct {
	repo     UserRepository
	secret   string
	tokenTTL time.Duration
	log      *slog.Logger
}

// NewUseCase constructs the application layer. Dependencies are interfaces,
// so callers inject the concrete adapters at startup.
func NewUseCase(repo UserRepository, jwtSecret string, tokenTTL time.Duration, log *slog.Logger) *UseCase {
	return &UseCase{repo: repo, secret: jwtSecret, tokenTTL: tokenTTL, log: log}
}

// Register creates an account. The plaintext password exists only inside
// this function call: it is hashed here and never stored or logged.
func (uc *UseCase) Register(ctx context.Context, email, password, name string) (string, error) {
	if len(password) < domain.MinPasswordLength {
		return "", domain.ErrPasswordTooShort
	}

	user := &domain.User{
		Email: domain.NormalizeEmail(email),
		Name:  strings.TrimSpace(name),
	}
	if err := user.Validate(); err != nil {
		return "", err
	}

	// Hash with bcrypt. The cost parameter trades CPU time against
	// brute-force resistance; the default is the right choice for most apps.
	hash, err := auth.HashPassword(password)
	if err != nil {
		return "", fmt.Errorf("hash password: %w", err)
	}
	user.PasswordHash = hash

	if err := uc.repo.Create(ctx, user); err != nil {
		// A race between two registers with the same email surfaces here
		// as a unique-constraint violation; the adapter normalizes it to
		// domain.ErrEmailTaken so callers see one stable error.
		return "", err
	}
	uc.log.Info("user registered", "user_id", user.ID)
	return user.ID, nil
}

// Login verifies credentials and returns a signed session token plus the
// user id. Token verification happens later, statelessly, in the gateway.
func (uc *UseCase) Login(ctx context.Context, email, password string) (string, string, error) {
	user, err := uc.repo.GetByEmail(ctx, domain.NormalizeEmail(email))
	if err != nil {
		// Unknown email and wrong password deliberately collapse to the
		// same error: both mean "these credentials do not work".
		if errors.Is(err, domain.ErrUserNotFound) {
			return "", "", domain.ErrInvalidCredentials
		}
		return "", "", err
	}
	if err := auth.CheckPassword(user.PasswordHash, password); err != nil {
		return "", "", domain.ErrInvalidCredentials
	}

	token, err := auth.IssueToken(uc.secret, user.ID, uc.tokenTTL)
	if err != nil {
		return "", "", fmt.Errorf("issue token: %w", err)
	}
	uc.log.Info("user logged in", "user_id", user.ID)
	return token, user.ID, nil
}

// GetUser returns a user profile by id, without the password hash.
func (uc *UseCase) GetUser(ctx context.Context, id string) (*domain.User, error) {
	return uc.repo.GetByID(ctx, id)
}
