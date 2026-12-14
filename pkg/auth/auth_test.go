// Package auth tests cover the pieces that must be correct in isolation:
// token round-trips and password hashing. Everything else in the project is
// covered by integration tests.
package auth_test

import (
	"testing"
	"time"

	"github.com/safyan-dev/order-management-microservice/pkg/auth"
)

func TestIssueAndVerifyToken(t *testing.T) {
	secret := "test-secret"
	issued, err := auth.IssueToken(secret, "user-1", time.Hour)
	if err != nil {
		t.Fatalf("issue: %v", err)
	}

	claims, err := auth.VerifyToken(secret, issued)
	if err != nil {
		t.Fatalf("verify: %v", err)
	}
	if claims.UserID != "user-1" {
		t.Errorf("UserID = %q, want %q", claims.UserID, "user-1")
	}
}

func TestVerifyTokenWrongSecret(t *testing.T) {
	issued, err := auth.IssueToken("secret-a", "user-1", time.Hour)
	if err != nil {
		t.Fatalf("issue: %v", err)
	}
	if _, err := auth.VerifyToken("secret-b", issued); err == nil {
		t.Error("verification with a different secret should fail")
	}
}

func TestVerifyTokenExpired(t *testing.T) {
	// A token that expired a minute ago must be rejected.
	issued, err := auth.IssueToken("test-secret", "user-1", -time.Minute)
	if err != nil {
		t.Fatalf("issue: %v", err)
	}
	if _, err := auth.VerifyToken("test-secret", issued); err == nil {
		t.Error("expired token should fail verification")
	}
}

func TestHashAndCheckPassword(t *testing.T) {
	hash, err := auth.HashPassword("correct horse battery staple")
	if err != nil {
		t.Fatalf("hash: %v", err)
	}
	if hash == "correct horse battery staple" {
		t.Error("hash must not equal the plaintext")
	}
	if err := auth.CheckPassword(hash, "correct horse battery staple"); err != nil {
		t.Errorf("correct password should verify: %v", err)
	}
	if err := auth.CheckPassword(hash, "wrong password"); err == nil {
		t.Error("wrong password should not verify")
	}
}
