package config

// Supported Postgres sslmode values.
const (
	SSLModeDisable SSLMode = "disable" // no TLS (inside the Compose network)
	SSLModeAllow   SSLMode = "allow"   // TLS only if the server insists
)

// Modbus unit IDs that address a single Device (0 is broadcast, 248–255 reserved).
const (
	minUnitID = 1   // lowest device unit ID
	maxUnitID = 247 // highest device unit ID
)

// minSigningKeyBytes is the shortest session signing key accepted (256 bits).
const minSigningKeyBytes = 32
