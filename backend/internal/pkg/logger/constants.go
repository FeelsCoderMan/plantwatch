package logger

// Supported levels, lowest to highest severity.
const (
	LevelDebug Level = "debug" // diagnostic detail
	LevelInfo  Level = "info"  // normal events
	LevelWarn  Level = "warn"  // degraded but recoverable
	LevelError Level = "error" // failures
)

// Supported formats.
const (
	FormatJSON Format = "json" // one JSON object per line; the default for every environment
	FormatText Format = "text" // key=value pairs, for reading locally
)

// eventNameKey is the field every record uses for its Event.
const eventNameKey = "event_name"
