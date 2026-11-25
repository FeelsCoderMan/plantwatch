// Package apperror is how the application describes a failure to its edges:
// what kind of failure it is, client-safe error codes when the kind alone is
// ambiguous, and the real cause, kept for logs only. It knows nothing of HTTP;
// the API layer maps each Kind to a status.
package apperror

import "strings"

// Kind classifies a failure.
type Kind int

// Code is a stable, snake_case name for one problem, part of the API contract.
type Code string

// Problem is one client-safe problem: a Code, and the input Field when the
// problem is about one input.
type Problem struct {
	Field string `json:"field,omitempty"`
	Code  Code   `json:"error_code"`
}

// Error is an application failure.
type Error struct {
	Kind     Kind
	Problems []Problem // only for KindInvalid
	cause    error
}

// Invalid reports bad input; each problem names what is wrong.
func Invalid(problems ...Problem) *Error {
	return &Error{Kind: KindInvalid, Problems: problems}
}

// NotFound reports that the thing asked for does not exist.
func NotFound(cause error) *Error {
	return &Error{Kind: KindNotFound, cause: cause}
}

// Unavailable reports that a dependency could not be reached.
func Unavailable(cause error) *Error {
	return &Error{Kind: KindUnavailable, cause: cause}
}

// Internal reports a failure the client can do nothing about.
func Internal(cause error) *Error {
	return &Error{Kind: KindInternal, cause: cause}
}

func (e *Error) Error() string {
	var b strings.Builder
	b.WriteString(kindNames[e.Kind])
	for _, p := range e.Problems {
		b.WriteString(" " + p.Field + ":" + string(p.Code))
	}
	if e.cause != nil {
		b.WriteString(": " + e.cause.Error())
	}
	return b.String()
}

// Unwrap exposes the cause to errors.Is / errors.As (for logs).
func (e *Error) Unwrap() error {
	return e.cause
}
