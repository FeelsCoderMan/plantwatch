// Package tokens is the infra wrapper around JSON Web Tokens: it verifies the
// session tokens the identity service issues (ADR 0011). It can't issue one:
// it holds only the identity service's public key.
package tokens

import (
	"crypto/rsa"
	"errors"
	"fmt"

	"github.com/golang-jwt/jwt/v5"

	"github.com/FeelsCoderMan/plantwatch/backend/internal/domain/access"
)

// RS256 verifies session tokens against the identity service's public key.
type RS256 struct {
	key *rsa.PublicKey
}

// NewRS256 returns a verifier for publicKeyPEM; anything but a PEM RSA
// public key is an error.
func NewRS256(publicKeyPEM []byte) (*RS256, error) {
	key, err := jwt.ParseRSAPublicKeyFromPEM(publicKeyPEM)
	if err != nil {
		return nil, fmt.Errorf("read the identity service's public key: %w", err)
	}
	return &RS256{key: key}, nil
}

// Verify accepts only an access token the identity service signed (RS256,
// with its key) for this backend, unexpired; it returns the Identity the
// token carries. Anything else is access.ErrInvalidToken.
func (v *RS256) Verify(token string) (access.Identity, error) {
	var c claims
	_, err := jwt.ParseWithClaims(token, &c, func(*jwt.Token) (any, error) { return v.key, nil },
		// Only RS256. The key below is RSA, so the library already refuses an
		// HS256 or "none" token for a key-type mismatch; this says so outright.
		jwt.WithValidMethods([]string{jwt.SigningMethodRS256.Alg()}),
		jwt.WithExpirationRequired(),
		jwt.WithIssuer(Issuer),
		jwt.WithAudience(Audience),
		jwt.WithLeeway(leeway),
	)
	if err == nil && !isAccessToken(c) {
		err = errNotAccessToken
	}
	if err != nil {
		return access.Identity{}, fmt.Errorf("%w: %w", access.ErrInvalidToken, err)
	}
	return access.Identity{Username: c.Username, Capabilities: c.Capabilities, ExpiresAt: c.ExpiresAt.Time}, nil
}

// claims is a session token's payload, as the identity service writes it.
type claims struct {
	Username     string              `json:"username"`
	Capabilities []access.Capability `json:"perms"`
	TokenType    string              `json:"token_type"`
	jwt.RegisteredClaims
}

// errNotAccessToken means a token is valid but isn't an access token (a
// refresh token can't be used as a session).
var errNotAccessToken = errors.New("not an access token")

// isAccessToken reports whether c is an access token.
func isAccessToken(c claims) bool {
	return c.TokenType == TokenTypeAccess
}
