package api

import (
	"time"

	"github.com/gin-gonic/gin"

	"github.com/FeelsCoderMan/plantwatch/backend/internal/measurement"
	"github.com/FeelsCoderMan/plantwatch/backend/internal/pkg/apperror"
)

// parseHistoryQuery reads ?from=&to=[&device=][&quantity=]. It reports every
// problem at once as an apperror.Invalid, so a client can fix them in one go.
func parseHistoryQuery(c *gin.Context) (measurement.HistoryQuery, error) {
	from, fromProblem := requiredTime(c, "from")
	to, toProblem := requiredTime(c, "to")
	problems := present(fromProblem, toProblem)
	if bothParsed(fromProblem, toProblem) {
		problems = windowProblems(from, to)
	}
	if first, rest, ok := splitProblems(problems); ok {
		return measurement.HistoryQuery{}, apperror.Invalid(first, rest...)
	}
	return measurement.HistoryQuery{
		Device:   measurement.Device(c.Query("device")),
		Quantity: measurement.Quantity(c.Query("quantity")),
		From:     from,
		To:       to,
	}, nil
}

// requiredTime parses an RFC 3339 query parameter, or says why it can't.
func requiredTime(c *gin.Context, param string) (time.Time, *apperror.Problem) {
	raw := c.Query(param)
	if raw == "" {
		return time.Time{}, &apperror.Problem{Field: param, Code: codeRequired}
	}
	t, err := time.Parse(time.RFC3339Nano, raw)
	if err != nil {
		return time.Time{}, &apperror.Problem{Field: param, Code: codeInvalidTimestamp}
	}
	return t.UTC(), nil
}

// bothParsed reports whether both times came through without a problem.
func bothParsed(fromProblem, toProblem *apperror.Problem) bool {
	return fromProblem == nil && toProblem == nil
}

// present collects the problems that actually occurred, in order.
func present(candidates ...*apperror.Problem) []apperror.Problem {
	var out []apperror.Problem
	for _, p := range candidates {
		if p != nil {
			out = append(out, *p)
		}
	}
	return out
}

// splitProblems returns the first problem and the rest; ok is false when none.
func splitProblems(problems []apperror.Problem) (first apperror.Problem, rest []apperror.Problem, ok bool) {
	if !hasProblems(problems) {
		return apperror.Problem{}, nil, false
	}
	return problems[0], problems[1:], true
}

// windowProblems checks the pair of times: from before to, span within the maximum.
func windowProblems(from, to time.Time) []apperror.Problem {
	switch {
	case !from.Before(to):
		return []apperror.Problem{{Code: codeWindowNotIncreasing}}
	case to.Sub(from) > maxHistorySpan:
		return []apperror.Problem{{Code: codeWindowTooLong}}
	}
	return nil
}
