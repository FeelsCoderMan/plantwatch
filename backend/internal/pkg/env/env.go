// Package env is the toolkit's environment reader: it reads required variables and collects every
// missing or invalid one into a single error, so they can be fixed in one go.
// There are no defaults: an empty value counts as missing.
package env

import (
	"strings"
)

// Reader reads variables through a lookup function (os.LookupEnv in production).
type Reader struct {
	lookup   func(string) (string, bool)
	keys     []string
	problems []Problem
}

// Problem is one missing or invalid variable.
type Problem struct {
	Variable string `json:"variable"`
	Reason   string `json:"reason"`
}

// Error lists every problem found.
type Error struct {
	Problems []Problem
}

func (e *Error) Error() string {
	parts := make([]string, len(e.Problems))
	for i, p := range e.Problems {
		parts[i] = p.Variable + ": " + p.Reason
	}
	return "invalid environment: " + strings.Join(parts, "; ")
}

// NewReader returns a Reader over lookup.
func NewReader(lookup func(string) (string, bool)) *Reader {
	return &Reader{lookup: lookup}
}

// String returns a required variable's raw value.
func (r *Reader) String(key string) string {
	r.keys = append(r.keys, key)
	v, _ := r.lookup(key)
	if v == "" {
		r.fail(key, "is required")
	}
	return v
}

// Parse reads a required variable and converts it with parse. A parse error's
// message becomes the problem's reason.
func Parse[T any](r *Reader, key string, parse func(string) (T, error)) T {
	var zero T
	v := r.String(key)
	if v == "" {
		return zero
	}
	out, err := parse(v)
	if err != nil {
		r.fail(key, err.Error())
		return zero
	}
	return out
}

// Reject records a problem with key found by a check spanning several
// variables (e.g. one must be shorter than another).
func (r *Reader) Reject(key, reason string) {
	r.fail(key, reason)
}

// Err returns an *Error listing every problem, or nil if there were none.
func (r *Reader) Err() error {
	if !r.hasProblems() {
		return nil
	}
	return &Error{Problems: r.problems}
}

// Keys returns every variable name read so far, in order.
func (r *Reader) Keys() []string {
	return r.keys
}

// hasProblems reports whether any variable was missing or invalid.
func (r *Reader) hasProblems() bool {
	return len(r.problems) > 0
}

func (r *Reader) fail(key, reason string) {
	r.problems = append(r.problems, Problem{Variable: key, Reason: reason})
}
