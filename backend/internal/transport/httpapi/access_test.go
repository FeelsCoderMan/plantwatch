package httpapi_test

import (
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/golang-jwt/jwt/v5"
	"github.com/google/go-cmp/cmp"

	"github.com/FeelsCoderMan/plantwatch/backend/internal/domain/access"
	"github.com/FeelsCoderMan/plantwatch/backend/internal/infra/password"
	"github.com/FeelsCoderMan/plantwatch/backend/internal/infra/tokens"
	"github.com/FeelsCoderMan/plantwatch/backend/internal/pkg/logger"
	"github.com/FeelsCoderMan/plantwatch/backend/internal/service/session"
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
				return issue(t, tokens.NewHS256([]byte("another key, 32 bytes long......"), time.Hour), access.RoleViewer)
			},
			wantStatus: http.StatusUnauthorized,
		},
		"an expired token": {
			cookie: func(t *testing.T) string {
				return issue(t, tokens.NewHS256(testSigningKey, -time.Minute), access.RoleViewer)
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

// issue signs a token for role with tokens; the username is the Role's name.
func issue(t *testing.T, tokens *tokens.HS256, role access.Role) string {
	t.Helper()
	token, _, err := tokens.Issue(string(role), role.Capabilities())
	if err != nil {
		t.Fatalf("issue: %v", err)
	}
	return token
}

// issueWith signs a valid token holding exactly caps.
func issueWith(t *testing.T, caps ...access.Capability) string {
	t.Helper()
	token, _, err := tokens.NewHS256(testSigningKey, time.Hour).Issue("someone", caps)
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
		"perms":    access.RoleOperator.Capabilities(),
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

// testAccess guards routes with sessions signed by testSigningKey.
func testAccess() httpapi.Access {
	return httpapi.NewAccess(tokens.NewHS256(testSigningKey, time.Hour))
}

// asOperator signs req in as an operator, who holds every Capability.
func asOperator(t *testing.T, req *http.Request) *http.Request {
	t.Helper()
	withSession(req, issue(t, tokens.NewHS256(testSigningKey, time.Hour), access.RoleOperator))
	return req
}

// The guard hands the handler who is signed in: /api/auth/me answers with
// the session's own username and Capabilities.
func TestGuardPassesTheIdentityOn(t *testing.T) {
	router := httpapi.NewRouter(logger.Discard(),
		httpapi.NewAuth(session.New(fakeUsers{}, password.NewBcrypt(), tokens.NewHS256(testSigningKey, time.Hour)), httpapi.CookieSettings{}, testAccess()))
	req := httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/api/auth/me", nil)
	withSession(req, issueWith(t, access.ReadSensor))
	rec := httptest.NewRecorder()

	router.ServeHTTP(rec, req)

	want := decodeJSON(t, `{"username":"someone","perms":["read:sensor"]}`)
	if diff := cmp.Diff(want, decodeBodyWithoutExpiry(t, rec.Body.String())); diff != "" {
		t.Fatalf("identity mismatch (-want +got):\n%s", diff)
	}
}
