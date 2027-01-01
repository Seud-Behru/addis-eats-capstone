package auth

import (
	"strings"
	"testing"
	"time"

	"Seud-Behru/addis-eats-capstone/internal/user"
)

func TestPasswordHashAndCheck(t *testing.T) {
	hash, err := HashPassword("s3cr3t-pass!")
	if err != nil {
		t.Fatalf("HashPassword failed: %v", err)
	}
	if err := CheckPassword(hash, "s3cr3t-pass!"); err != nil {
		t.Fatalf("expected password to match: %v", err)
	}
	if err := CheckPassword(hash, "wrong-pass"); err == nil {
		t.Fatal("expected wrong password to fail")
	}
}

func TestAccessTokenLifecycle(t *testing.T) {
	tm, err := NewTokenManager([]byte("0123456789abcdef0123456789abcdef"), 5*time.Minute)
	if err != nil {
		t.Fatalf("NewTokenManager failed: %v", err)
	}

	u := user.User{ID: "cust-1", Phone: "+251911223344", Role: user.RoleCustomer}
	tok, _, err := tm.GenerateAccessToken(u)
	if err != nil {
		t.Fatalf("GenerateAccessToken failed: %v", err)
	}

	claims, err := tm.VerifyAccessToken(tok)
	if err != nil {
		t.Fatalf("VerifyAccessToken failed: %v", err)
	}
	if claims.Subject != u.ID || claims.Role != u.Role {
		t.Fatalf("unexpected claims: %+v", claims)
	}

	// Tampered token must fail.
	parts := strings.Split(tok, ".")
	tampered := parts[0] + "." + parts[1] + ".invalidsig"
	if _, err := tm.VerifyAccessToken(tampered); err != ErrInvalidToken {
		t.Fatalf("expected ErrInvalidToken for tampered token, got %v", err)
	}

	// Expired token must fail.
	tm.now = func() time.Time { return time.Now().UTC().Add(10 * time.Minute) }
	if _, err := tm.VerifyAccessToken(tok); err != ErrExpiredToken {
		t.Fatalf("expected ErrExpiredToken, got %v", err)
	}
}

func TestOpaqueTokenHashing(t *testing.T) {
	raw, hash, err := GenerateOpaqueToken()
	if err != nil {
		t.Fatalf("GenerateOpaqueToken failed: %v", err)
	}
	if raw == "" || hash == "" || raw == hash {
		t.Fatalf("invalid opaque token output: raw=%q hash=%q", raw, hash)
	}
	if HashToken(raw) != hash {
		t.Fatal("HashToken did not reproduce expected digest")
	}
}
