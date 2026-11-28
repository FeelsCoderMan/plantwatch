package config

import "github.com/FeelsCoderMan/plantwatch/backend/internal/pkg/logger"

// Process exit codes shared by every backend binary.
const (
	ExitOK      = 0 // clean exit
	ExitFailure = 1 // runtime or configuration failure
	ExitUsage   = 2 // invalid command-line arguments
)

// Log events.
const (
	EventStartupFailed logger.Event = "startup_failed" // a binary could not start (shared by every binary)
	eventConfigInvalid logger.Event = "config_invalid" // environment variables missing or invalid
)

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

// prometheusScheme is how the backend reaches Prometheus on the Compose network (plain HTTP).
const prometheusScheme = "http://"

// Fan control rules (ADR 0014).
const (
	fanControlRulesVariable = "FAN_CONTROL_RULES" // where the rules are configured
	maxFanControlRules      = 1                   // most distinct rule ids Fan control runs (README: To extend)
	maxChannelsPerRule      = 1                   // most Channels one rule drives (README: To extend)
	maxRuleIDLength         = 32                  // longest rule id (it goes into URLs and rule_id)
)
