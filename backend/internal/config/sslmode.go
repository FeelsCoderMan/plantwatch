package config

import "fmt"

// SSLMode is the Postgres sslmode connection parameter.
type SSLMode string

// ParseSSLMode accepts the modes this deployment supports: disable or allow.
func ParseSSLMode(s string) (SSLMode, error) {
	switch m := SSLMode(s); m {
	case SSLModeDisable, SSLModeAllow:
		return m, nil
	}
	return "", fmt.Errorf("must be one of %s, %s", SSLModeDisable, SSLModeAllow)
}
