package logger

import (
	"log/slog"
	"time"
)

// Field is one key/value pair on a log record.
type Field struct {
	attr slog.Attr
}

// String builds a string field.
func String(key, value string) Field { return Field{slog.String(key, value)} }

// Int builds an integer field.
func Int(key string, value int) Field { return Field{slog.Int(key, value)} }

// Duration builds a duration field.
func Duration(key string, value time.Duration) Field { return Field{slog.Duration(key, value)} }

// Any builds a field from any value (structs and slices are rendered as JSON objects/arrays).
func Any(key string, value any) Field { return Field{slog.Any(key, value)} }

// Err builds the standard "error" field.
func Err(err error) Field { return Field{slog.Any("error", err)} }

// WithErr adds an Err field to fields when err is not nil.
func WithErr(fields []Field, err error) []Field {
	if err == nil {
		return fields
	}
	return append(fields, Err(err))
}

func attrs(fields []Field) []slog.Attr {
	out := make([]slog.Attr, len(fields))
	for i, f := range fields {
		out[i] = f.attr
	}
	return out
}
