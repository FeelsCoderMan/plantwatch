package api

import (
	"errors"
	"net/http"

	"github.com/gin-gonic/gin"

	"github.com/FeelsCoderMan/plantwatch/backend/internal/pkg/apperror"
)

// respond writes status with body as JSON; a nil body sends the status alone.
// A non-nil err is attached to the request and logged once by requestLogger,
// in the request's single http_request record. err is never sent to the client.
func respond(c *gin.Context, status int, body any, err error) {
	recordError(c, err)
	if body == nil {
		c.Status(status)
		c.Writer.WriteHeaderNow() // otherwise gin fills NoRoute/NoMethod responses with its default text
		return
	}
	c.JSON(status, body)
}

// respondErr answers with the status for err's kind (rule 8): a body of error
// codes only for invalid input, where the status alone is ambiguous; the
// status alone otherwise. An error that isn't an *apperror.Error is a bare 500.
func respondErr(c *gin.Context, err error) {
	var appErr *apperror.Error
	if !errors.As(err, &appErr) {
		respond(c, http.StatusInternalServerError, nil, err)
		return
	}
	respond(c, statusFor(appErr.Kind), problemsBody(appErr), err)
}

// statusFor maps a failure kind to its HTTP status.
func statusFor(kind apperror.Kind) int {
	if status, ok := kindStatus[kind]; ok {
		return status
	}
	return http.StatusInternalServerError
}

// problemsBody is nil unless the error carries problems: one problem is sent
// as an object, several as an array.
func problemsBody(err *apperror.Error) any {
	problems := err.Problems()
	if only, ok := onlyProblem(problems); ok {
		return only
	}
	if hasProblems(problems) {
		return problems
	}
	return nil
}

// hasProblems reports whether any problem was recorded.
func hasProblems(problems []apperror.Problem) bool {
	return len(problems) > 0
}

// onlyProblem returns the single problem when there is exactly one.
func onlyProblem(problems []apperror.Problem) (apperror.Problem, bool) {
	if len(problems) != 1 {
		return apperror.Problem{}, false
	}
	return problems[0], true
}

// abort is respond for middleware: it also stops the handler chain.
func abort(c *gin.Context, status int, err error) {
	recordError(c, err)
	c.AbortWithStatus(status)
}

// recordError attaches err to the request for requestLogger.
func recordError(c *gin.Context, err error) {
	if err != nil {
		_ = c.Error(err)
	}
}

// requestError returns the error attached to the request, or nil.
func requestError(c *gin.Context) error {
	if last := c.Errors.Last(); last != nil {
		return last.Err
	}
	return nil
}
