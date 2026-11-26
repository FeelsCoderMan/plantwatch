package httpapi_test

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/google/go-cmp/cmp"

	"github.com/FeelsCoderMan/plantwatch/backend/internal/pkg/logger"
	"github.com/FeelsCoderMan/plantwatch/backend/internal/transport/httpapi"
)

type fakeDB struct{ err error }

func (f fakeDB) Ping(context.Context) error { return f.err }

func TestHealthEndpoints(t *testing.T) {
	errUnreachable := errors.New("connection refused")

	tests := map[string]struct {
		path       string
		dbErr      error
		wantStatus int
	}{
		"readyz ok when database reachable": {
			path: "/readyz", wantStatus: http.StatusOK,
		},
		"readyz unavailable when database unreachable": {
			path: "/readyz", dbErr: errUnreachable, wantStatus: http.StatusServiceUnavailable,
		},
		"healthz ok when database reachable": {
			path: "/healthz", wantStatus: http.StatusOK,
		},
		"healthz ok even when database unreachable": {
			path: "/healthz", dbErr: errUnreachable, wantStatus: http.StatusOK,
		},
		"unknown route not found": {
			path: "/nope", wantStatus: http.StatusNotFound,
		},
	}

	for name, tc := range tests {
		t.Run(name, func(t *testing.T) {
			log := logger.Discard()
			router := httpapi.NewRouter(log, httpapi.NewHealth(fakeDB{err: tc.dbErr}))
			rec := httptest.NewRecorder()

			router.ServeHTTP(rec, httptest.NewRequestWithContext(t.Context(), http.MethodGet, tc.path, nil))

			if diff := cmp.Diff(tc.wantStatus, rec.Code); diff != "" {
				t.Fatalf("GET %s status mismatch (-want +got):\n%s", tc.path, diff)
			}
		})
	}
}
