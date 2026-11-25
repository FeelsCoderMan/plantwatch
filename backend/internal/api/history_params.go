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
	var problems []apperror.Problem
	from, fromOK := requiredTime(c, "from", &problems)
	to, toOK := requiredTime(c, "to", &problems)
	if fromOK && toOK {
		problems = append(problems, windowProblems(from, to)...)
	}
	if hasProblems(problems) {
		return measurement.HistoryQuery{}, apperror.Invalid(problems...)
	}
	return measurement.HistoryQuery{
		Device:   measurement.Device(c.Query("device")),
		Quantity: measurement.Quantity(c.Query("quantity")),
		From:     from,
		To:       to,
	}, nil
}

// requiredTime parses an RFC 3339 query parameter, recording a problem if it
// is missing or malformed.
func requiredTime(c *gin.Context, param string, problems *[]apperror.Problem) (time.Time, bool) {
	raw := c.Query(param)
	if raw == "" {
		*problems = append(*problems, apperror.Problem{Field: param, Code: codeRequired})
		return time.Time{}, false
	}
	t, err := time.Parse(time.RFC3339Nano, raw)
	if err != nil {
		*problems = append(*problems, apperror.Problem{Field: param, Code: codeInvalidTimestamp})
		return time.Time{}, false
	}
	return t.UTC(), true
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
