package httpapi_test

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/google/go-cmp/cmp"

	"github.com/FeelsCoderMan/plantwatch/backend/internal/pkg/logger"
	"github.com/FeelsCoderMan/plantwatch/backend/internal/transport/httpapi"
)

// A state-changing request must come from the console's own origin
// (ADR 0009); reads are never refused for it.
func TestCrossSiteRequestsAreRefused(t *testing.T) {
	tests := map[string]struct {
		method     string
		path       string
		origin     string // "" = no Origin header
		wantStatus int
	}{
		"a POST from the console's own origin": {
			method: http.MethodPost, path: "/api/nowhere", origin: "http://example.com",
			wantStatus: http.StatusNotFound, // let through: no such route
		},
		"a POST from another site": {
			method: http.MethodPost, path: "/api/nowhere", origin: "http://evil.example",
			wantStatus: http.StatusForbidden,
		},
		"a POST from the same host on another port": {
			method: http.MethodPost, path: "/api/nowhere", origin: "http://example.com:8080",
			wantStatus: http.StatusForbidden,
		},
		"a POST without an Origin": {
			method: http.MethodPost, path: "/api/nowhere",
			wantStatus: http.StatusForbidden,
		},
		"a POST from an opaque origin": {
			method: http.MethodPost, path: "/api/nowhere", origin: "null",
			wantStatus: http.StatusForbidden,
		},
		"a GET needs no Origin": {
			method: http.MethodGet, path: "/api/devices",
			wantStatus: http.StatusUnauthorized, // refused for having no session, not for its origin
		},
	}

	for name, tc := range tests {
		t.Run(name, func(t *testing.T) {
			router := httpapi.NewRouter(logger.Discard(), httpapi.NewDevices(fakeDevices{}, testAccess()))
			req := httptest.NewRequestWithContext(t.Context(), tc.method, tc.path, nil) // host: example.com
			if tc.origin != "" {
				req.Header.Set("Origin", tc.origin)
			}
			rec := httptest.NewRecorder()

			router.ServeHTTP(rec, req)

			if diff := cmp.Diff(tc.wantStatus, rec.Code); diff != "" {
				t.Fatalf("status mismatch (-want +got):\n%s", diff)
			}
		})
	}
}

// sameOrigin gives req the console's own Origin (the host it is sent to).
func sameOrigin(req *http.Request) *http.Request {
	req.Header.Set("Origin", "http://"+req.Host)
	return req
}
