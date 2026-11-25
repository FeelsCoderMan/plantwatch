package api_test

import (
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/golang-jwt/jwt/v5"
	"github.com/google/go-cmp/cmp"

	"github.com/FeelsCoderMan/plantwatch/backend/internal/api"
	"github.com/FeelsCoderMan/plantwatch/backend/internal/auth"
	"github.com/FeelsCoderMan/plantwatch/backend/internal/pkg/logger"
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
				return issue(t, auth.NewTokens([]byte("another key, 32 bytes long......"), time.Hour), auth.RoleViewer)
			},
			wantStatus: http.StatusUnauthorized,
		},
		"an expired token": {
			cookie: func(t *testing.T) string {
				return issue(t, auth.NewTokens(testSigningKey, -time.Minute), auth.RoleViewer)
			},
			wantStatus: http.StatusUnauthorized,
		},
		"an unsigned token (alg none)": {
			cookie:     unsignedToken,
			wantStatus: http.StatusUnauthorized,
		},
		"a valid session without the Capability": {
			cookie:     func(t *testing.T) string { return issueWith(t, auth.ReadSensor) },
			wantStatus: http.StatusForbidden,
		},
		"a valid session with the Capability": {
			cookie:     func(t *testing.T) string { return issueWith(t, auth.ReadDeviceStatus) },
			wantStatus: http.StatusOK,
		},
	}

	for name, tc := range tests {
		t.Run(name, func(t *testing.T) {
			router := api.NewRouter(logger.Discard(), api.NewDevices(fakeDevices{}, testAccess()))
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

// issue signs a token for role with tokens; the username is the Role's name.
func issue(t *testing.T, tokens *auth.Tokens, role auth.Role) string {
	t.Helper()
	token, _, err := tokens.Issue(string(role), role.Capabilities())
	if err != nil {
		t.Fatalf("issue: %v", err)
	}
	return token
}

// issueWith signs a valid token holding exactly caps.
func issueWith(t *testing.T, caps ...auth.Capability) string {
	t.Helper()
	token, _, err := auth.NewTokens(testSigningKey, time.Hour).Issue("someone", caps)
	if err != nil {
		t.Fatalf("issue: %v", err)
	}
	return token
}

// unsignedToken is a token claiming every Capability with alg "none": it
// must never be accepted.
func unsignedToken(t *testing.T) string {
	t.Helper()
	claims := jwt.MapClaims{
		"username": "intruder",
		"perms":    auth.RoleOperator.Capabilities(),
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
		req.Header.Add("Cookie", api.SessionCookie+"="+token) // sent by a client: Secure/HttpOnly are the server's to set
	}
}

// testAccess guards routes with sessions signed by testSigningKey.
func testAccess() api.Access {
	return api.NewAccess(auth.NewTokens(testSigningKey, time.Hour))
}

// asOperator signs req in as an operator, who holds every Capability.
func asOperator(t *testing.T, req *http.Request) *http.Request {
	t.Helper()
	withSession(req, issue(t, auth.NewTokens(testSigningKey, time.Hour), auth.RoleOperator))
	return req
}

// The guard hands the handler who is signed in: /api/auth/me answers with
// the session's own username and Capabilities.
func TestGuardPassesTheIdentityOn(t *testing.T) {
	router := api.NewRouter(logger.Discard(),
		api.NewAuth(fakeUsers{}, auth.NewTokens(testSigningKey, time.Hour), api.CookieSettings{}, testAccess()))
	req := httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/api/auth/me", nil)
	withSession(req, issueWith(t, auth.ReadSensor))
	rec := httptest.NewRecorder()

	router.ServeHTTP(rec, req)

	want := decodeJSON(t, `{"username":"someone","perms":["read:sensor"]}`)
	if diff := cmp.Diff(want, decodeBodyWithoutExpiry(t, rec.Body.String())); diff != "" {
		t.Fatalf("identity mismatch (-want +got):\n%s", diff)
	}
}
