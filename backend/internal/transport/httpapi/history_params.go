package httpapi

import (
	"time"

	"github.com/gin-gonic/gin"

	"github.com/FeelsCoderMan/plantwatch/backend/internal/domain/device"
	"github.com/FeelsCoderMan/plantwatch/backend/internal/domain/measurement"
	"github.com/FeelsCoderMan/plantwatch/backend/internal/pkg/apperror"
)

// parseHistoryQuery reads ?from=&to=[&device=][&quantity=]. It reports every
// problem at once as an apperror.Invalid, so a client can fix them in one go.
func parseHistoryQuery(c *gin.Context) (measurement.HistoryQuery, error) {
	from, fromProblem := requiredTime(c, "from")
	to, toProblem := requiredTime(c, "to")
	if err := apperror.InvalidIf(fromProblem, toProblem); err != nil {
		return measurement.HistoryQuery{}, err
	}
	if err := apperror.InvalidIf(windowProblem(from, to)); err != nil {
		return measurement.HistoryQuery{}, err
	}
	return measurement.HistoryQuery{
		Device:   device.Device(c.Query("device")),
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

// windowProblem checks the pair of times: from before to, span within the maximum.
func windowProblem(from, to time.Time) *apperror.Problem {
	switch {
	case !from.Before(to):
		return &apperror.Problem{Code: codeWindowNotIncreasing}
	case to.Sub(from) > maxHistorySpan:
		return &apperror.Problem{Code: codeWindowTooLong}
	default:
		return nil
	}
}
