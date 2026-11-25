package api

import (
	"crypto/rand"
	"encoding/hex"
	"fmt"
	"io"
	"net/http"
	"time"

	"github.com/gin-gonic/gin"

	"github.com/FeelsCoderMan/plantwatch/backend/internal/pkg/logger"
)

// requestID gives every request an ID: the caller's X-Request-ID when it is
// safe to log, otherwise a fresh random one. It is echoed in the response and
// carried on the request's http_request log record.
func requestID() gin.HandlerFunc {
	return func(c *gin.Context) {
		id := c.GetHeader(requestIDHeader)
		if !isSafeRequestID(id) {
			id = newRequestID()
		}
		c.Set(requestIDKey, id)
		c.Header(requestIDHeader, id)
		c.Next()
	}
}

// isSafeRequestID reports whether a caller-supplied ID may be trusted into
// logs and headers: 1–64 characters of letters, digits, '.', '_' or '-'.
func isSafeRequestID(id string) bool {
	return safeRequestID.MatchString(id)
}

// newRequestID returns 128 random bits as 32 hex digits.
func newRequestID() string {
	var b [requestIDBytes]byte
	_, _ = rand.Read(b[:]) // crypto/rand.Read never fails on supported platforms
	return hex.EncodeToString(b[:])
}

// requestLogger writes the single log record for each request: level by
// status class (5xx error, 4xx warn, otherwise info, or warn when a handler
// attached an error), including any error a handler attached. It must run outside recoverPanic to see panics.
func requestLogger(log *logger.Logger) gin.HandlerFunc {
	return func(c *gin.Context) {
		start := time.Now()
		c.Next()

		ctx := c.Request.Context()
		status := c.Writer.Status()
		err := requestError(c)
		fields := []logger.Field{
			logger.String(requestIDKey, c.GetString(requestIDKey)),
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
		case err != nil: // a success status, but it ended badly (e.g. a WebSocket client dropped)
			log.Warn(ctx, eventHTTPRequest, "http request ended with error", withError(fields, err)...)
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
