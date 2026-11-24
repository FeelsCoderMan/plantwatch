package config

// Supported Postgres sslmode values.
const (
	SSLModeDisable SSLMode = "disable" // no TLS (inside the Compose network)
	SSLModeAllow   SSLMode = "allow"   // TLS only if the server insists
)
