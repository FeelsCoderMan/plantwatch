package logger

import (
	"fmt"
	"log/slog"
)

// Level is the minimum severity that gets logged.
type Level string

// Format is the log record encoding.
type Format string

// ParseLevel accepts debug, info, warn or error.
func ParseLevel(s string) (Level, error) {
	if _, ok := slogLevels[Level(s)]; !ok {
		return "", fmt.Errorf("must be one of %s, %s, %s, %s", LevelDebug, LevelInfo, LevelWarn, LevelError)
	}
	return Level(s), nil
}

// ParseFormat accepts json or text.
func ParseFormat(s string) (Format, error) {
	switch f := Format(s); f {
	case FormatJSON, FormatText:
		return f, nil
	}
	return "", fmt.Errorf("must be one of %s, %s", FormatJSON, FormatText)
}

func (l Level) slog() slog.Level {
	return slogLevels[l]
}

var slogLevels = map[Level]slog.Level{
	LevelDebug: slog.LevelDebug,
	LevelInfo:  slog.LevelInfo,
	LevelWarn:  slog.LevelWarn,
	LevelError: slog.LevelError,
}
