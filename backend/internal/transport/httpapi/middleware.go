package httpapi

import (
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"slices"
	"strings"
	"time"

	"github.com/gin-gonic/gin"

	"github.com/FeelsCoderMan/plantwatch/backend/internal/pkg/httperror"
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
func requestLogger(log *logger.Logger, observer RequestObserver) gin.HandlerFunc {
	return func(c *gin.Context) {
		start := time.Now()
		c.Next()

		ctx := c.Request.Context()
		status := c.Writer.Status()
		observer.ObserveRequest(methodLabel(c), routeLabel(c), status, time.Since(start))
		err := requestError(c)
		fields := []logger.Field{
			logger.String(requestIDKey, c.GetString(requestIDKey)),
			logger.String("method", c.Request.Method),
			logger.String("path", routePath(c)),
			logger.Int("status", status),
			logger.Duration("duration", time.Since(start)),
		}
		switch {
		case httperror.IsServerError(status):
			log.Error(ctx, eventHTTPRequest, "http request failed", err, fields...)
		case httperror.IsClientError(status):
			log.Warn(ctx, eventHTTPRequest, "http request rejected", logger.WithErr(fields, err)...)
		case err != nil: // a success status, but it ended badly (e.g. a WebSocket client dropped)
			log.Warn(ctx, eventHTTPRequest, "http request ended with error", logger.WithErr(fields, err)...)
		default:
			log.Info(ctx, eventHTTPRequest, "http request", fields...)
		}
	}
}

// sameOriginWrites refuses, with a bare 403, any state-changing request
// whose Origin isn't the host it was sent to: a page on another site can't
// make the browser act with the operator's session (ADR 0009, with
// SameSite=Strict). Reads never change state, so they aren't checked.
func sameOriginWrites() gin.HandlerFunc {
	return func(c *gin.Context) {
		if changesState(c.Request.Method) && !fromOwnOrigin(c.Request) {
			abort(c, http.StatusForbidden, errors.New("cross-origin or origin-less write refused"))
			return
		}
		c.Next()
	}
}

// changesState reports whether method may change state (anything but a read).
func changesState(method string) bool {
	switch method {
	case http.MethodGet, http.MethodHead, http.MethodOptions:
		return false
	default:
		return true
	}
}

// fromOwnOrigin reports whether the request's Origin names the host (and
// port) the request was sent to. A missing or opaque ("null") Origin never does.
func fromOwnOrigin(r *http.Request) bool {
	origin, err := url.Parse(r.Header.Get("Origin"))
	if err != nil {
		return false
	}
	return origin.Host != "" && strings.EqualFold(origin.Host, r.Host)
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

// routePath is the matched route template (e.g. /api/relays/:ch), or the raw
// path when no route matched, so unknown-route records still say what was asked.
func routePath(c *gin.Context) string {
	return routeOr(c, c.Request.URL.Path)
}

// routeLabel is the route template for metrics; a path no route matched is
// "unmatched", so a scan of random paths can't grow the label without bound.
func routeLabel(c *gin.Context) string {
	return routeOr(c, unmatchedRoute)
}

// routeOr is the matched route template, or fallback when none matched.
func routeOr(c *gin.Context, fallback string) string {
	if route := c.FullPath(); route != "" {
		return route
	}
	return fallback
}

// methodLabel is the request's method for metrics: a standard one as is,
// anything else "other", so made-up methods can't grow the label either.
func methodLabel(c *gin.Context) string {
	if slices.Contains(standardMethods, c.Request.Method) {
		return c.Request.Method
	}
	return otherMethod
}
