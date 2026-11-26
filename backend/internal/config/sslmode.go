package config

import "fmt"

// SSLMode is the Postgres sslmode connection parameter. It is an alias of
// string so Postgres converts straight to postgres.Options.
type SSLMode = string

// ParseSSLMode accepts the modes this deployment supports: disable or allow.
func ParseSSLMode(s string) (SSLMode, error) {
	switch s {
	case SSLModeDisable, SSLModeAllow:
		return s, nil
	}
	return "", fmt.Errorf("must be one of %s, %s", SSLModeDisable, SSLModeAllow)
}
