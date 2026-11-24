package api

import (
	"fmt"
	"io"
	"net/http"
	"time"

	"github.com/gin-gonic/gin"

	"github.com/FeelsCoderMan/plantwatch/backend/internal/pkg/logger"
)

// requestLogger writes the single log record for each request: level by
// status class (5xx error, 4xx warn, otherwise info), including any error a
// handler attached. It must run outside recoverPanic to see panics.
func requestLogger(log *logger.Logger) gin.HandlerFunc {
	return func(c *gin.Context) {
		start := time.Now()
		c.Next()

		ctx := c.Request.Context()
		status := c.Writer.Status()
		err := requestError(c)
		fields := []logger.Field{
			logger.String("method", c.Request.Method),
			logger.String("path", routePath(c)),
			logger.Int("status", status),
			logger.Duration("duration", time.Since(start)),
		}
		switch {
		case isServerError(status):
			log.Error(ctx, eventHTTPRequest, "http request failed", err, fields...)
		case isClientError(status):
			log.Warn(ctx, eventHTTPRequest, "http request rejected", withError(fields, err)...)
		default:
			log.Info(ctx, eventHTTPRequest, "http request", fields...)
		}
	}
}

// recoverPanic turns a handler panic into a 500 (gin's default recovery
// writes to its own logger, bypassing ours); requestLogger logs it.
func recoverPanic() gin.HandlerFunc {
	return gin.CustomRecoveryWithWriter(io.Discard, func(c *gin.Context, recovered any) {
		abort(c, http.StatusInternalServerError, fmt.Errorf("handler panicked: %v", recovered))
	})
}

// notFound answers requests that match no route.
func notFound(c *gin.Context) {
	respond(c, http.StatusNotFound, nil, nil)
}

// isServerError reports whether status is in the 5xx class.
func isServerError(status int) bool {
	return status >= http.StatusInternalServerError
}

// isClientError reports whether status is in the 4xx class.
func isClientError(status int) bool {
	return status >= http.StatusBadRequest && status < http.StatusInternalServerError
}

// routePath is the matched route template (e.g. /api/relays/:ch), or the raw
// path when no route matched, so unknown-route records still say what was asked.
func routePath(c *gin.Context) string {
	if route := c.FullPath(); route != "" {
		return route
	}
	return c.Request.URL.Path
}

// withError adds err to fields when there is one.
func withError(fields []logger.Field, err error) []logger.Field {
	if err == nil {
		return fields
	}
	return append(fields, logger.Err(err))
}
