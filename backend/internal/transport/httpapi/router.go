// Package httpapi is the transport that serves the backend over HTTP:
// routing, middleware, the session guard, handlers that turn requests into
// service calls and answers (CODING_STANDARDS §8), and the live WebSocket.
// It holds no business rules.
package httpapi

import (
	"time"

	"github.com/gin-gonic/gin"

	"github.com/FeelsCoderMan/plantwatch/backend/internal/pkg/logger"
)

func init() {
	// Release mode: no debug route dump on stdout; requestLogger logs requests.
	gin.SetMode(gin.ReleaseMode)
}

// HandlerGroup is a set of related endpoints that mounts its own routes (a
// registry entry: the router mounts whatever groups it is given). Build
// groups with this package's constructors (e.g. NewHealth) and pass them to
// NewRouter.
type HandlerGroup interface {
	RegisterHandler(r gin.IRouter)
}

// NewRouter builds the backend's HTTP handler: shared middleware, the
// not-found handler, and every group passed in. It returns the engine itself
// so callers (and the route-table test) can list its routes.
func NewRouter(log *logger.Logger, groups ...HandlerGroup) *gin.Engine {
	r := gin.New()
	r.Use(requestID(), requestLogger(log, requestObserverIn(groups)), recoverPanic(), sameOriginWrites()) // ID first; logger outside recovery, so it sees panics
	r.NoRoute(notFound)

	for _, g := range groups {
		g.RegisterHandler(r)
	}
	return r
}

// RequestObserver sees every request once it is answered (the metrics). A
// handler group that is also a RequestObserver is given every request.
type RequestObserver interface {
	ObserveRequest(method, route string, status int, took time.Duration)
}

// requestObserverIn is the first group that observes requests, or none.
func requestObserverIn(groups []HandlerGroup) RequestObserver {
	for _, g := range groups {
		if o, ok := g.(RequestObserver); ok {
			return o
		}
	}
	return noRequestObserver{}
}

// noRequestObserver observes nothing (a router without metrics).
type noRequestObserver struct{}

func (noRequestObserver) ObserveRequest(string, string, int, time.Duration) {}
