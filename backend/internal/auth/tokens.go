package auth

import (
	"errors"
	"fmt"
	"slices"
	"time"

	"github.com/golang-jwt/jwt/v5"
)

// Identity is who a session belongs to and what they may do, until ExpiresAt.
type Identity struct {
	Username     string
	Capabilities []Capability
	ExpiresAt    time.Time
}

// Can reports whether the Identity holds c.
func (i Identity) Can(c Capability) bool {
	return slices.Contains(i.Capabilities, c)
}

// ErrInvalidToken means a token is missing, malformed, wrongly signed or expired.
var ErrInvalidToken = errors.New("invalid session token")

// Tokens issues and verifies HS256 session tokens signed with one key from
// the environment (RS256 tokens from Django will replace this).
type Tokens struct {
	key []byte
	ttl time.Duration
}

// NewTokens returns Tokens signing with key; issued tokens last ttl.
func NewTokens(key []byte, ttl time.Duration) *Tokens {
	return &Tokens{key: key, ttl: ttl}
}

// claims is a session token's payload: the username and the Capabilities
// ("perms", the claim Django will issue too), plus the standard expiry.
type claims struct {
	Username     string       `json:"username"`
	Capabilities []Capability `json:"perms"`
	jwt.RegisteredClaims
}

// Issue signs a token for username holding caps, valid from now for ttl.
func (t *Tokens) Issue(username string, caps []Capability) (string, Identity, error) {
	now := time.Now()
	id := Identity{Username: username, Capabilities: caps, ExpiresAt: now.Add(t.ttl)}
	token, err := jwt.NewWithClaims(jwt.SigningMethodHS256, claims{
		Username:     username,
		Capabilities: caps,
		RegisteredClaims: jwt.RegisteredClaims{
			IssuedAt:  jwt.NewNumericDate(now),
			ExpiresAt: jwt.NewNumericDate(id.ExpiresAt),
		},
	}).SignedString(t.key)
	if err != nil {
		return "", Identity{}, fmt.Errorf("sign session token: %w", err)
	}
	return token, id, nil
}

// Verify checks token's signature (HS256 only: "none" and every other
// algorithm are refused) and expiry, and returns its Identity.
func (t *Tokens) Verify(token string) (Identity, error) {
	var c claims
	_, err := jwt.ParseWithClaims(token, &c, func(*jwt.Token) (any, error) { return t.key, nil },
		jwt.WithValidMethods([]string{jwt.SigningMethodHS256.Alg()}),
		jwt.WithExpirationRequired(),
	)
	if err != nil {
		return Identity{}, fmt.Errorf("%w: %w", ErrInvalidToken, err)
	}
	return Identity{Username: c.Username, Capabilities: c.Capabilities, ExpiresAt: c.ExpiresAt.Time}, nil
}
