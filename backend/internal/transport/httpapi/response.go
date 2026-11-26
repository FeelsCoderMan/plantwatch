package httpapi

import (
	"errors"
	"net/http"

	"github.com/gin-gonic/gin"

	"github.com/FeelsCoderMan/plantwatch/backend/internal/pkg/apperror"
	"github.com/FeelsCoderMan/plantwatch/backend/internal/pkg/httperror"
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
	respond(c, httperror.StatusFor(appErr.Kind), httperror.ProblemsBody(appErr), err)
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
