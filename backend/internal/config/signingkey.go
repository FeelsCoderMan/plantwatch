package config

import "fmt"

// parseSigningKey accepts a session signing key of at least
// minSigningKeyBytes: a shorter HS256 key can be brute-forced.
func parseSigningKey(s string) ([]byte, error) {
	if !isLongEnoughKey(s) {
		return nil, fmt.Errorf("must be at least %d characters (make env generates one)", minSigningKeyBytes)
	}
	return []byte(s), nil
}

// isLongEnoughKey reports whether key has at least minSigningKeyBytes.
func isLongEnoughKey(key string) bool {
	return len(key) >= minSigningKeyBytes
}
