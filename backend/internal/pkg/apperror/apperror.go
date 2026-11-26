// Package apperror is the toolkit's application error: how the app describes a failure to its edges:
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

// Error is an application failure. Only KindInvalid, KindDeviceFailed and
// KindConflict carry problems, the kinds whose status alone is ambiguous; the
// constructors make any other combination impossible.
type Error struct {
	Kind     Kind
	problems []Problem
	cause    error
}

// Invalid reports bad input: at least one problem, each naming what is wrong.
func Invalid(first Problem, more ...Problem) *Error {
	return &Error{Kind: KindInvalid, problems: append([]Problem{first}, more...)}
}

// InvalidIf reports bad input for every candidate that is a problem, in
// order; it is nil when every candidate is nil.
func InvalidIf(candidates ...*Problem) error {
	var problems []Problem
	for _, p := range candidates {
		if p != nil {
			problems = append(problems, *p)
		}
	}
	if len(problems) == 0 {
		return nil
	}
	return &Error{Kind: KindInvalid, problems: problems}
}

// Problems are the client-safe problems; nil for every kind but KindInvalid.
func (e *Error) Problems() []Problem {
	return e.problems
}

// DeviceFailed reports that a Device didn't carry out a command, with the
// Problem saying how (e.g. it didn't answer, or refused).
func DeviceFailed(problem Problem, cause error) *Error {
	return &Error{Kind: KindDeviceFailed, problems: []Problem{problem}, cause: cause}
}

// Conflict reports that the request conflicts with the current state (e.g.
// it was based on settings someone has since changed), with the cause for
// the log.
func Conflict(problem Problem, cause error) *Error {
	return &Error{Kind: KindConflict, problems: []Problem{problem}, cause: cause}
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
	for _, p := range e.problems {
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
