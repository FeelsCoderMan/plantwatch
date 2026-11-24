package api

import (
	"github.com/gin-gonic/gin"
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
