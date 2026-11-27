// Package testtokens mints session tokens the way the identity service does
// (RS256, with its claims), for tests of everything that verifies them; and
// lists the Capability catalog those tests grant.
package testtokens

import (
	"crypto/rand"
	"crypto/rsa"
	"crypto/x509"
	"encoding/pem"
	"fmt"
	"testing"
	"time"

	"github.com/golang-jwt/jwt/v5"

	"github.com/FeelsCoderMan/plantwatch/backend/internal/adapter/tokens"
	"github.com/FeelsCoderMan/plantwatch/backend/internal/domain/access"
)

// Issuer signs tokens with its own throwaway RSA key.
type Issuer struct {
	key *rsa.PrivateKey
}

// New returns an Issuer with a fresh key. It panics if the system can't
// make one: tests can't run without it (a package-level issuer needs no t).
func New() *Issuer {
	key, err := rsa.GenerateKey(rand.Reader, keyBits)
	if err != nil {
		panic(fmt.Sprintf("generate test RSA key: %v", err))
	}
	return &Issuer{key: key}
}

// PublicKeyPEM is the public key a verifier needs, PEM-encoded as the
// identity service writes it.
func (i *Issuer) PublicKeyPEM() []byte {
	der, err := x509.MarshalPKIXPublicKey(&i.key.PublicKey)
	if err != nil {
		panic(fmt.Sprintf("encode test public key: %v", err))
	}
	return pem.EncodeToMemory(&pem.Block{Type: "PUBLIC KEY", Bytes: der})
}

// PrivateKey is the signing key, for tests that forge tokens themselves.
func (i *Issuer) PrivateKey() *rsa.PrivateKey {
	return i.key
}

// Claims are what a token says; Access fills in a valid access token's.
type Claims struct {
	Username  string
	Perms     []access.Capability
	TTL       time.Duration // from now; negative for one already expired
	Issuer    string
	Audience  string
	TokenType string
}

// AccessClaims are a valid access token's claims for username holding caps,
// lasting ttl.
func AccessClaims(username string, caps []access.Capability, ttl time.Duration) Claims {
	return Claims{
		Username:  username,
		Perms:     caps,
		TTL:       ttl,
		Issuer:    tokens.Issuer,
		Audience:  tokens.Audience,
		TokenType: tokens.TokenTypeAccess,
	}
}

// Access signs a valid access token for username holding caps, lasting ttl.
func (i *Issuer) Access(t testing.TB, username string, caps []access.Capability, ttl time.Duration) string {
	t.Helper()
	return i.Sign(t, AccessClaims(username, caps, ttl))
}

// Sign signs c with RS256 and this Issuer's key.
func (i *Issuer) Sign(t testing.TB, c Claims) string {
	t.Helper()
	signed, err := jwt.NewWithClaims(jwt.SigningMethodRS256, MapClaims(c)).SignedString(i.key)
	if err != nil {
		t.Fatalf("sign test token: %v", err)
	}
	return signed
}

// MapClaims are c as the token's JSON payload.
func MapClaims(c Claims) jwt.MapClaims {
	now := time.Now()
	return jwt.MapClaims{
		"username":   c.Username,
		"perms":      c.Perms,
		"token_type": c.TokenType,
		"iss":        c.Issuer,
		"aud":        c.Audience,
		"iat":        now.Unix(),
		"exp":        now.Add(c.TTL).Unix(),
		"jti":        "test-token",
	}
}
