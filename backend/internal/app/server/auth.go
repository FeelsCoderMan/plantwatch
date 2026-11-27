package server

import (
	"fmt"
	"os"

	"github.com/FeelsCoderMan/plantwatch/backend/internal/adapter/tokens"
	"github.com/FeelsCoderMan/plantwatch/backend/internal/config"
)

// newVerifier reads the identity service's public key once, at start: a
// missing or unreadable key stops the server (ADR 0011).
func newVerifier(a config.Auth) (*tokens.RS256, error) {
	key, err := os.ReadFile(a.PublicKeyPath)
	if err != nil {
		return nil, fmt.Errorf("read JWT_PUBLIC_KEY_PATH: %w", err)
	}
	return tokens.NewRS256(key)
}
