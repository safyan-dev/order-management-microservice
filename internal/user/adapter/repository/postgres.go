// Package repository implements the user usecase's UserRepository port on
// top of PostgreSQL. SQL lives here and nowhere else: the usecase layer
// never sees a query, only errors and entities.
package repository

import (
	"context"
	"database/sql"
	"errors"
	"fmt"

	"github.com/safyan-dev/order-management-microservice/internal/user/domain"

	"github.com/jackc/pgx/v5/pgconn"
)

// PostgresRepository adapts *sql.DB to the UserRepository interface.
type PostgresRepository struct {
	db *sql.DB
}

// NewPostgresRepository wraps an open connection pool.
func NewPostgresRepository(db *sql.DB) *PostgresRepository {
	return &PostgresRepository{db: db}
}

// Create inserts a new user. The database enforces email uniqueness with a
// unique index; a violation is translated into the domain error so usecase
// code never deals with driver specifics.
func (r *PostgresRepository) Create(ctx context.Context, u *domain.User) error {
	row := r.db.QueryRowContext(ctx, `
		INSERT INTO users (email, password_hash, name)
		VALUES ($1, $2, $3)
		RETURNING id, created_at`,
		u.Email, u.PasswordHash, u.Name,
	)
	if err := row.Scan(&u.ID, &u.CreatedAt); err != nil {
		if isUniqueViolation(err) {
			return domain.ErrEmailTaken
		}
		return fmt.Errorf("insert user: %w", err)
	}
	return nil
}

// GetByID returns the user with the given id, or domain.ErrUserNotFound.
func (r *PostgresRepository) GetByID(ctx context.Context, id string) (*domain.User, error) {
	return r.queryOne(ctx, `SELECT id, email, password_hash, name, created_at
		FROM users WHERE id = $1`, id)
}

// GetByEmail returns the user with the given (normalized) email, or
// domain.ErrUserNotFound.
func (r *PostgresRepository) GetByEmail(ctx context.Context, email string) (*domain.User, error) {
	return r.queryOne(ctx, `SELECT id, email, password_hash, name, created_at
		FROM users WHERE email = $1`, domain.NormalizeEmail(email))
}

func (r *PostgresRepository) queryOne(ctx context.Context, query string, args ...any) (*domain.User, error) {
	u := &domain.User{}
	err := r.db.QueryRowContext(ctx, query, args...).
		Scan(&u.ID, &u.Email, &u.PasswordHash, &u.Name, &u.CreatedAt)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, domain.ErrUserNotFound
	}
	if err != nil {
		return nil, fmt.Errorf("query user: %w", err)
	}
	return u, nil
}

// isUniqueViolation detects PostgreSQL's SQLSTATE 23505 (unique_violation)
// through the pgx error type, without leaking driver details into any
// other layer.
func isUniqueViolation(err error) bool {
	var pgErr *pgconn.PgError
	if errors.As(err, &pgErr) {
		return pgErr.Code == "23505"
	}
	return false
}
