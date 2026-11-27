package httpapi_test

import (
	"net/http"
	"net/http/httptest"
	"sync"
	"testing"
	"time"

	"github.com/golang-jwt/jwt/v5"
	"github.com/google/go-cmp/cmp"

	"github.com/FeelsCoderMan/plantwatch/backend/internal/adapter/tokens"
	"github.com/FeelsCoderMan/plantwatch/backend/internal/domain/access"
	"github.com/FeelsCoderMan/plantwatch/backend/internal/pkg/logger"
	"github.com/FeelsCoderMan/plantwatch/backend/internal/testutil/testtokens"
	"github.com/FeelsCoderMan/plantwatch/backend/internal/transport/httpapi"
)

// A guarded route answers only a session that holds its Capability:
// /api/devices needs read:device_status.
func TestCapabilityGuard(t *testing.T) {
	tests := map[string]struct {
		cookie     func(t *testing.T) string // "" = no cookie
		wantStatus int
	}{
		"no session": {
			cookie:     func(*testing.T) string { return "" },
			wantStatus: http.StatusUnauthorized,
		},
		"a session that isn't a token": {
			cookie:     func(*testing.T) string { return "not-a-token" },
			wantStatus: http.StatusUnauthorized,
		},
		"a token signed with another key": {
			cookie: func(t *testing.T) string {
				return testtokens.New().Access(t, "viewer", everyRead, time.Hour)
			},
			wantStatus: http.StatusUnauthorized,
		},
		"an expired token": {
			cookie: func(t *testing.T) string {
				return identityService.Access(t, "viewer", everyRead, -time.Minute)
			},
			wantStatus: http.StatusUnauthorized,
		},
		"an unsigned token (alg none)": {
			cookie:     unsignedToken,
			wantStatus: http.StatusUnauthorized,
		},
		"a valid session without the Capability": {
			cookie:     func(t *testing.T) string { return issueWith(t, access.ReadSensor) },
			wantStatus: http.StatusForbidden,
		},
		"a valid session with the Capability": {
			cookie:     func(t *testing.T) string { return issueWith(t, access.ReadDeviceStatus) },
			wantStatus: http.StatusOK,
		},
	}

	for name, tc := range tests {
		t.Run(name, func(t *testing.T) {
			router := httpapi.NewRouter(logger.Discard(), httpapi.NewDevices(fakeDevices{}, testAccess()))
			req := httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/api/devices", nil)
			withSession(req, tc.cookie(t))
			rec := httptest.NewRecorder()

			router.ServeHTTP(rec, req)

			if diff := cmp.Diff(tc.wantStatus, rec.Code); diff != "" {
				t.Fatalf("status mismatch (-want +got):\n%s", diff)
			}
			if tc.wantStatus == http.StatusOK {
				return
			}
			if diff := cmp.Diff("", rec.Body.String()); diff != "" {
				t.Fatalf("a refusal has no body (rule 8) (-want +got):\n%s", diff)
			}
		})
	}
}

// issueWith signs a valid access token holding exactly caps.
func issueWith(t *testing.T, caps ...access.Capability) string {
	t.Helper()
	return identityService.Access(t, "someone", caps, time.Hour)
}

// unsignedToken is a token claiming every Capability with alg "none": it
// must never be accepted.
func unsignedToken(t *testing.T) string {
	t.Helper()
	claims := jwt.MapClaims{
		"username": "intruder",
		"perms":    everyCapability,
		"exp":      time.Now().Add(time.Hour).Unix(),
	}
	token, err := jwt.NewWithClaims(jwt.SigningMethodNone, claims).SignedString(jwt.UnsafeAllowNoneSignatureType)
	if err != nil {
		t.Fatalf("sign none: %v", err)
	}
	return token
}

// withSession attaches the session cookie, unless token is "".
func withSession(req *http.Request, token string) {
	if token != "" {
		req.Header.Add("Cookie", httpapi.SessionCookie+"="+token) // sent by a client: Secure/HttpOnly are the server's to set
	}
}

// testAccess guards routes with sessions the test identity service signed.
func testAccess() httpapi.Access {
	return httpapi.NewAccess(testVerifier())
}

// testVerifier checks tokens against the test identity service's public key.
var testVerifier = sync.OnceValue(func() *tokens.RS256 {
	v, err := tokens.NewRS256(identityService.PublicKeyPEM())
	if err != nil {
		panic(err)
	}
	return v
})

// asOperator signs req in as an operator, who holds every Capability.
func asOperator(t *testing.T, req *http.Request) *http.Request {
	t.Helper()
	withSession(req, identityService.Access(t, "operator", everyCapability, time.Hour))
	return req
}
