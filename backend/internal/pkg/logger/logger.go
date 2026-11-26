// Package logger is the toolkit's logger, the application's only logging entry point. It is the
// only package that imports log/slog; everything else logs through *Logger
// and builds fields with the helpers in fields.go.
package logger

import (
	"context"
	"io"
	"log/slog"
)

// Event names what happened. Every record carries one under the event_name
// key, so failures can be tracked by event. Log exactly one record per event.
type Event string

// Logger writes structured log records. Pass it to the modules that need it.
type Logger struct {
	s *slog.Logger
}

// New returns a logger writing to w at the given level and format.
func New(w io.Writer, level Level, format Format) *Logger {
	opts := &slog.HandlerOptions{Level: level.slog()}
	if format == FormatText {
		return &Logger{s: slog.New(slog.NewTextHandler(w, opts))}
	}
	return &Logger{s: slog.New(slog.NewJSONHandler(w, opts))}
}

// Discard returns a logger that drops every record; for tests.
func Discard() *Logger {
	return &Logger{s: slog.New(slog.DiscardHandler)}
}

// With returns a logger that adds fields to every record.
func (l *Logger) With(fields ...Field) *Logger {
	return &Logger{s: slog.New(l.s.Handler().WithAttrs(attrs(fields)))}
}

// Debug logs diagnostic detail.
func (l *Logger) Debug(ctx context.Context, event Event, msg string, fields ...Field) {
	l.log(ctx, slog.LevelDebug, event, msg, fields)
}

// Info logs a normal event.
func (l *Logger) Info(ctx context.Context, event Event, msg string, fields ...Field) {
	l.log(ctx, slog.LevelInfo, event, msg, fields)
}

// Warn logs a degraded but recoverable condition.
func (l *Logger) Warn(ctx context.Context, event Event, msg string, fields ...Field) {
	l.log(ctx, slog.LevelWarn, event, msg, fields)
}

// Error logs a failure. err is recorded under the "error" field; it may be nil.
func (l *Logger) Error(ctx context.Context, event Event, msg string, err error, fields ...Field) {
	if err != nil {
		fields = append(fields, Err(err))
	}
	l.log(ctx, slog.LevelError, event, msg, fields)
}

// log writes one record; every record carries the event_name field.
func (l *Logger) log(ctx context.Context, level slog.Level, event Event, msg string, fields []Field) {
	l.s.LogAttrs(ctx, level, msg, append([]slog.Attr{slog.String(eventNameKey, string(event))}, attrs(fields)...)...)
}
