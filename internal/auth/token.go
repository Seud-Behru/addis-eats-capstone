package auth

import (
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"strings"
	"time"

	"Seud-Behru/addis-eats-capstone/internal/user"
)

var (
	ErrInvalidToken = errors.New("invalid token")
	ErrExpiredToken = errors.New("token has expired")
	ErrWeakSecret   = errors.New("signing secret must be at least 16 bytes")
)

const (
	TokenIssuer            = "addis-eats"
	DefaultAccessTokenTTL  = 15 * time.Minute
	DefaultRefreshTokenTTL = 7 * 24 * time.Hour
	DefaultStreamTicketTTL = 2 * time.Minute
)

// Claims represents the payload embedded in an Addis Eats access token.
type Claims struct {
	Subject   string    `json:"sub"`
	Role      user.Role `json:"role"`
	Issuer    string    `json:"iss"`
	IssuedAt  int64     `json:"iat"`
	ExpiresAt int64     `json:"exp"`
}

// RefreshToken stores only the SHA-256 hash of a refresh token.
type RefreshToken struct {
	Hash      string    `json:"hash"`
	UserID    string    `json:"user_id"`
	ExpiresAt time.Time `json:"expires_at"`
}

// StreamTicket stores only the SHA-256 hash of a short-lived WebSocket stream ticket.
type StreamTicket struct {
	Hash      string    `json:"hash"`
	UserID    string    `json:"user_id"`
	OrderID   string    `json:"order_id"`
	ExpiresAt time.Time `json:"expires_at"`
}

type jwtHeader struct {
	Alg string `json:"alg"`
	Typ string `json:"typ"`
}

// TokenManager issues and validates HS256 JWT access tokens.
type TokenManager struct {
	secret    []byte
	issuer    string
	accessTTL time.Duration
	now       func() time.Time
}

// NewTokenManager creates a TokenManager using the provided HMAC secret.
func NewTokenManager(secret []byte, accessTTL time.Duration) (*TokenManager, error) {
	if len(secret) < 16 {
		return nil, ErrWeakSecret
	}
	if accessTTL <= 0 {
		accessTTL = DefaultAccessTokenTTL
	}
	copied := make([]byte, len(secret))
	copy(copied, secret)
	return &TokenManager{
		secret:    copied,
		issuer:    TokenIssuer,
		accessTTL: accessTTL,
		now:       func() time.Time { return time.Now().UTC() },
	}, nil
}

// GenerateAccessToken signs a new HS256 JWT for the given user.
func (tm *TokenManager) GenerateAccessToken(u user.User) (string, time.Time, error) {
	now := tm.now()
	exp := now.Add(tm.accessTTL)

	headerBytes, err := json.Marshal(jwtHeader{Alg: "HS256", Typ: "JWT"})
	if err != nil {
		return "", time.Time{}, err
	}
	claims := Claims{
		Subject:   u.ID,
		Role:      u.Role,
		Issuer:    tm.issuer,
		IssuedAt:  now.Unix(),
		ExpiresAt: exp.Unix(),
	}
	claimsBytes, err := json.Marshal(claims)
	if err != nil {
		return "", time.Time{}, err
	}

	signingInput := base64.RawURLEncoding.EncodeToString(headerBytes) + "." +
		base64.RawURLEncoding.EncodeToString(claimsBytes)
	sig := tm.sign(signingInput)
	return signingInput + "." + base64.RawURLEncoding.EncodeToString(sig), exp, nil
}

// VerifyAccessToken checks algorithm, signature, issuer, and expiration.
func (tm *TokenManager) VerifyAccessToken(tokenStr string) (Claims, error) {
	parts := strings.Split(tokenStr, ".")
	if len(parts) != 3 {
		return Claims{}, ErrInvalidToken
	}

	headerBytes, err := base64.RawURLEncoding.DecodeString(parts[0])
	if err != nil {
		return Claims{}, ErrInvalidToken
	}
	var hdr jwtHeader
	if err := json.Unmarshal(headerBytes, &hdr); err != nil {
		return Claims{}, ErrInvalidToken
	}
	if hdr.Alg != "HS256" {
		return Claims{}, ErrInvalidToken
	}

	gotSig, err := base64.RawURLEncoding.DecodeString(parts[2])
	if err != nil {
		return Claims{}, ErrInvalidToken
	}
	expectedSig := tm.sign(parts[0] + "." + parts[1])
	if !hmac.Equal(gotSig, expectedSig) {
		return Claims{}, ErrInvalidToken
	}

	payloadBytes, err := base64.RawURLEncoding.DecodeString(parts[1])
	if err != nil {
		return Claims{}, ErrInvalidToken
	}
	var claims Claims
	if err := json.Unmarshal(payloadBytes, &claims); err != nil {
		return Claims{}, ErrInvalidToken
	}
	if claims.Issuer != tm.issuer || claims.Subject == "" || !claims.Role.Valid() {
		return Claims{}, ErrInvalidToken
	}
	if tm.now().Unix() >= claims.ExpiresAt {
		return Claims{}, ErrExpiredToken
	}
	return claims, nil
}

func (tm *TokenManager) sign(input string) []byte {
	mac := hmac.New(sha256.New, tm.secret)
	mac.Write([]byte(input))
	return mac.Sum(nil)
}

// GenerateOpaqueToken produces a cryptographically random base64url token and its SHA-256 hash.
func GenerateOpaqueToken() (raw string, hash string, err error) {
	buf := make([]byte, 32)
	if _, err := rand.Read(buf); err != nil {
		return "", "", err
	}
	raw = base64.RawURLEncoding.EncodeToString(buf)
	hash = HashToken(raw)
	return raw, hash, nil
}

// HashToken returns the hex-encoded SHA-256 digest of a raw opaque token.
func HashToken(raw string) string {
	sum := sha256.Sum256([]byte(raw))
	return hex.EncodeToString(sum[:])
}
