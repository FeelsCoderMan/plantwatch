package logger

import (
	"context"
	"log"
	"strings"
)

// AsStdLogger adapts l for third-party code that only accepts a standard
// *log.Logger. The result is an adapter, not a second logger: every line it
// receives becomes one info record of l under event, and it writes nothing itself.
func (l *Logger) AsStdLogger(event Event) *log.Logger {
	return log.New(stdLogAdapter{log: l, event: event}, "", 0)
}

// stdLogAdapter forwards each write from a *log.Logger as one info record of log.
type stdLogAdapter struct {
	log   *Logger
	event Event
}

func (w stdLogAdapter) Write(p []byte) (int, error) {
	w.log.Info(context.Background(), w.event, strings.TrimSpace(string(p)))
	return len(p), nil
}
