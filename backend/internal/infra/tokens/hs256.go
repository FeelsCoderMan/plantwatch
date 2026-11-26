// Package tokens is the infra wrapper around JSON Web Tokens: it issues and
// verifies the session tokens that carry an access.Identity.
package tokens

import (
	"fmt"
	"time"

	"github.com/golang-jwt/jwt/v5"

	"github.com/FeelsCoderMan/plantwatch/backend/internal/domain/access"
)

// HS256 issues and verifies HS256 session tokens signed with one key from
// the environment (RS256 tokens from Django come later).
type HS256 struct {
	key []byte
	ttl time.Duration
}

// NewHS256 returns tokens signed with key; issued tokens last ttl.
func NewHS256(key []byte, ttl time.Duration) *HS256 {
	return &HS256{key: key, ttl: ttl}
}

// claims is a session token's payload: the username and the Capabilities
// ("perms", the claim Django will issue too), plus the standard expiry.
type claims struct {
	Username     string              `json:"username"`
	Capabilities []access.Capability `json:"perms"`
	jwt.RegisteredClaims
}

// Issue signs a token for username holding caps, valid from now for ttl.
func (t *HS256) Issue(username string, caps []access.Capability) (string, access.Identity, error) {
	now := time.Now()
	id := access.Identity{Username: username, Capabilities: caps, ExpiresAt: now.Add(t.ttl)}
	token, err := jwt.NewWithClaims(jwt.SigningMethodHS256, claims{
		Username:     username,
		Capabilities: caps,
		RegisteredClaims: jwt.RegisteredClaims{
			IssuedAt:  jwt.NewNumericDate(now),
			ExpiresAt: jwt.NewNumericDate(id.ExpiresAt),
		},
	}).SignedString(t.key)
	if err != nil {
		return "", access.Identity{}, fmt.Errorf("sign session token: %w", err)
	}
	return token, id, nil
}

// Verify checks token's signature (HS256 only: "none" and every other
// algorithm are refused) and expiry, and returns its Identity.
func (t *HS256) Verify(token string) (access.Identity, error) {
	var c claims
	_, err := jwt.ParseWithClaims(token, &c, func(*jwt.Token) (any, error) { return t.key, nil },
		jwt.WithValidMethods([]string{jwt.SigningMethodHS256.Alg()}),
		jwt.WithExpirationRequired(),
	)
	if err != nil {
		return access.Identity{}, fmt.Errorf("%w: %w", access.ErrInvalidToken, err)
	}
	return access.Identity{Username: c.Username, Capabilities: c.Capabilities, ExpiresAt: c.ExpiresAt.Time}, nil
}
