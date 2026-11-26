package httpapi_test

import (
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/google/go-cmp/cmp"

	"github.com/FeelsCoderMan/plantwatch/backend/internal/infra/password"
	"github.com/FeelsCoderMan/plantwatch/backend/internal/infra/tokens"
	"github.com/FeelsCoderMan/plantwatch/backend/internal/pkg/logger"
	"github.com/FeelsCoderMan/plantwatch/backend/internal/service/session"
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
			method: http.MethodPost, path: "/api/auth/logout", origin: "http://example.com",
			wantStatus: http.StatusNoContent,
		},
		"a POST from another site": {
			method: http.MethodPost, path: "/api/auth/logout", origin: "http://evil.example",
			wantStatus: http.StatusForbidden,
		},
		"a POST from the same host on another port": {
			method: http.MethodPost, path: "/api/auth/logout", origin: "http://example.com:8080",
			wantStatus: http.StatusForbidden,
		},
		"a POST without an Origin": {
			method: http.MethodPost, path: "/api/auth/logout",
			wantStatus: http.StatusForbidden,
		},
		"a POST from an opaque origin": {
			method: http.MethodPost, path: "/api/auth/logout", origin: "null",
			wantStatus: http.StatusForbidden,
		},
		"a GET needs no Origin": {
			method: http.MethodGet, path: "/api/auth/me",
			wantStatus: http.StatusUnauthorized, // refused for having no session, not for its origin
		},
	}

	for name, tc := range tests {
		t.Run(name, func(t *testing.T) {
			router := httpapi.NewRouter(logger.Discard(),
				httpapi.NewAuth(session.New(fakeUsers{}, password.NewBcrypt(), tokens.NewHS256(testSigningKey, time.Hour)), httpapi.CookieSettings{}, testAccess()))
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
