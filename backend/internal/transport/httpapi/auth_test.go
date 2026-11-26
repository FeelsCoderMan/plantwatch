package httpapi_test

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/google/go-cmp/cmp"

	"github.com/FeelsCoderMan/plantwatch/backend/internal/domain/access"
	"github.com/FeelsCoderMan/plantwatch/backend/internal/infra/password"
	"github.com/FeelsCoderMan/plantwatch/backend/internal/infra/tokens"
	"github.com/FeelsCoderMan/plantwatch/backend/internal/pkg/logger"
	"github.com/FeelsCoderMan/plantwatch/backend/internal/service/session"
	"github.com/FeelsCoderMan/plantwatch/backend/internal/transport/httpapi"
)

func TestSignIn(t *testing.T) {
	tests := map[string]struct {
		body       string
		secure     bool // SESSION_COOKIE_SECURE
		wantStatus int
		wantBody   string // "" = no body
		wantUser   string // "" = no session cookie
	}{
		"the right password signs in, with the Role's Capabilities": {
			body:       `{"username":"operator","password":"op-pass"}`,
			wantStatus: http.StatusOK,
			wantBody: `{"username":"operator","perms":[
				"read:sensor","read:relay","read:thermocouple","read:fan_speed","read:events","read:device_status",
				"write:relay","write:fan_speed","write:thresholds","write:reset"]}`,
			wantUser: "operator",
		},
		"a viewer gets only read Capabilities": {
			body:       `{"username":"viewer","password":"view-pass"}`,
			wantStatus: http.StatusOK,
			wantBody: `{"username":"viewer","perms":[
				"read:sensor","read:relay","read:thermocouple","read:fan_speed","read:events","read:device_status"]}`,
			wantUser: "viewer",
		},
		"a wrong password is a bare 401": {
			body:       `{"username":"operator","password":"guess"}`,
			wantStatus: http.StatusUnauthorized,
		},
		"an unknown username is the same bare 401": {
			body:       `{"username":"nobody","password":"guess"}`,
			wantStatus: http.StatusUnauthorized,
		},
		"missing fields are named": {
			body:       `{}`,
			wantStatus: http.StatusBadRequest,
			wantBody:   `[{"field":"username","error_code":"required"},{"field":"password","error_code":"required"}]`,
		},
		"behind HTTPS the cookie is Secure": {
			body:       `{"username":"viewer","password":"view-pass"}`,
			secure:     true,
			wantStatus: http.StatusOK,
			wantBody: `{"username":"viewer","perms":[
				"read:sensor","read:relay","read:thermocouple","read:fan_speed","read:events","read:device_status"]}`,
			wantUser: "viewer",
		},
		"a body too large to be credentials is refused unread": {
			body:       `{"username":"operator","password":"` + strings.Repeat("x", 5<<10) + `"}`,
			wantStatus: http.StatusBadRequest,
			wantBody:   `{"error_code":"invalid_json"}`,
		},
		"a body that isn't JSON": {
			body:       `operator:op-pass`,
			wantStatus: http.StatusBadRequest,
			wantBody:   `{"error_code":"invalid_json"}`,
		},
	}

	for name, tc := range tests {
		t.Run(name, func(t *testing.T) {
			tokens := tokens.NewHS256(testSigningKey, sessionTTL)
			router := authRouterWith(t, tokens, httpapi.CookieSettings{Secure: tc.secure})
			rec := httptest.NewRecorder()

			router.ServeHTTP(rec, sameOrigin(httptest.NewRequestWithContext(t.Context(), http.MethodPost, "/api/auth/login", strings.NewReader(tc.body))))

			if diff := cmp.Diff(tc.wantStatus, rec.Code); diff != "" {
				t.Fatalf("status mismatch (-want +got):\n%s", diff)
			}
			if diff := cmp.Diff(decodeBodyWithoutExpiry(t, tc.wantBody), decodeBodyWithoutExpiry(t, rec.Body.String())); diff != "" {
				t.Fatalf("body mismatch (-want +got):\n%s", diff)
			}
			cookie := sessionCookie(rec)
			if tc.wantUser == "" {
				if cookie != nil {
					t.Fatalf("a failed sign-in set a session cookie: %v", cookie)
				}
				return
			}
			assertSessionCookie(t, cookie, tokens, tc.wantUser, tc.secure)
			assertExpiresAt(t, rec.Body.String())
		})
	}
}

// Both failures answer identically, so the response can't tell whether a
// username exists.
func TestSignInFailuresLookAlike(t *testing.T) {
	router := authRouter(t, tokens.NewHS256(testSigningKey, sessionTTL))
	answer := func(body string) (int, string, http.Header) {
		rec := httptest.NewRecorder()
		router.ServeHTTP(rec, sameOrigin(httptest.NewRequestWithContext(t.Context(), http.MethodPost, "/api/auth/login", strings.NewReader(body))))
		header := rec.Header().Clone()
		header.Del("X-Request-ID") // differs per request by design
		return rec.Code, rec.Body.String(), header
	}
	wrongStatus, wrongBody, wrongHeader := answer(`{"username":"operator","password":"guess"}`)
	unknownStatus, unknownBody, unknownHeader := answer(`{"username":"nobody","password":"guess"}`)

	if diff := cmp.Diff([]any{wrongStatus, wrongBody, wrongHeader}, []any{unknownStatus, unknownBody, unknownHeader}); diff != "" {
		t.Fatalf("wrong password and unknown user answer differently (-wrong +unknown):\n%s", diff)
	}
}

func TestSignOutAndMe(t *testing.T) {
	tests := map[string]struct {
		method     string
		path       string
		session    bool
		wantStatus int
		wantBody   string
		wantClears bool // the response clears the session cookie
	}{
		"me says who is signed in": {
			method: http.MethodGet, path: "/api/auth/me", session: true,
			wantStatus: http.StatusOK,
			wantBody: `{"username":"operator","perms":[
				"read:sensor","read:relay","read:thermocouple","read:fan_speed","read:events","read:device_status",
				"write:relay","write:fan_speed","write:thresholds","write:reset"]}`,
		},
		"me without a session is a bare 401": {
			method: http.MethodGet, path: "/api/auth/me",
			wantStatus: http.StatusUnauthorized,
		},
		"sign out clears the session": {
			method: http.MethodPost, path: "/api/auth/logout", session: true,
			wantStatus: http.StatusNoContent,
			wantClears: true,
		},
		"sign out without a session still answers 204": {
			method: http.MethodPost, path: "/api/auth/logout",
			wantStatus: http.StatusNoContent,
			wantClears: true,
		},
	}

	for name, tc := range tests {
		t.Run(name, func(t *testing.T) {
			router := authRouter(t, tokens.NewHS256(testSigningKey, sessionTTL))
			req := sameOrigin(httptest.NewRequestWithContext(t.Context(), tc.method, tc.path, nil))
			if tc.session {
				asOperator(t, req)
			}
			rec := httptest.NewRecorder()

			router.ServeHTTP(rec, req)

			if diff := cmp.Diff(tc.wantStatus, rec.Code); diff != "" {
				t.Fatalf("status mismatch (-want +got):\n%s", diff)
			}
			if diff := cmp.Diff(decodeBodyWithoutExpiry(t, tc.wantBody), decodeBodyWithoutExpiry(t, rec.Body.String())); diff != "" {
				t.Fatalf("body mismatch (-want +got):\n%s", diff)
			}
			if diff := cmp.Diff(tc.wantClears, clearsSession(rec)); diff != "" {
				t.Fatalf("clears the session mismatch (-want +got):\n%s", diff)
			}
		})
	}
}

// authRouter serves the auth endpoints with two demo Users, over HTTP.
func authRouter(t *testing.T, tokens *tokens.HS256) http.Handler {
	t.Helper()
	return authRouterWith(t, tokens, httpapi.CookieSettings{Secure: false})
}

// authRouterWith is authRouter with the given cookie settings.
func authRouterWith(t *testing.T, tokens *tokens.HS256, cookies httpapi.CookieSettings) http.Handler {
	t.Helper()
	users, err := demoUsers()
	if err != nil {
		t.Fatalf("hash demo passwords: %v", err)
	}
	return httpapi.NewRouter(logger.Discard(), httpapi.NewAuth(session.New(users, password.NewBcrypt(), tokens), cookies, testAccess()))
}

// demoUsers hashes the demo passwords once per test run: bcrypt is slow on
// purpose, and slower still under the race detector.
var demoUsers = sync.OnceValues(func() (fakeUsers, error) {
	users := fakeUsers{}
	for _, d := range []access.DemoUser{
		{Username: "operator", Password: "op-pass", Role: access.RoleOperator},
		{Username: "viewer", Password: "view-pass", Role: access.RoleViewer},
	} {
		hash, err := password.NewBcrypt().Hash(d.Password)
		if err != nil {
			return nil, err
		}
		users[d.Username] = access.User{Username: d.Username, PasswordHash: hash, Role: d.Role}
	}
	return users, nil
})

// fakeUsers finds Users by username; nothing seeds them through it.
type fakeUsers map[string]access.User

func (f fakeUsers) Find(_ context.Context, username string) (access.User, bool, error) {
	u, ok := f[username]
	return u, ok, nil
}

func (fakeUsers) Save(context.Context, []access.User) error { return nil }

// sameOrigin marks req as sent by the console itself (httptest's host).
func sameOrigin(req *http.Request) *http.Request {
	req.Header.Set("Origin", "http://"+req.Host)
	return req
}

// sessionCookie is the session cookie the response sets, or nil.
func sessionCookie(rec *httptest.ResponseRecorder) *http.Cookie {
	for _, c := range rec.Result().Cookies() {
		if c.Name == httpapi.SessionCookie {
			return c
		}
	}
	return nil
}

// clearsSession reports whether the response tells the browser to drop the
// session cookie.
func clearsSession(rec *httptest.ResponseRecorder) bool {
	c := sessionCookie(rec)
	return c != nil && c.MaxAge < 0
}

// assertSessionCookie checks the cookie's attributes (ADR 0009) and that its
// token verifies as wantUser.
func assertSessionCookie(t *testing.T, c *http.Cookie, tokens *tokens.HS256, wantUser string, wantSecure bool) {
	t.Helper()
	if c == nil {
		t.Fatal("no session cookie set")
	}
	got := struct {
		HTTPOnly bool
		SameSite http.SameSite
		Path     string
		MaxAge   int
		Secure   bool
	}{c.HttpOnly, c.SameSite, c.Path, c.MaxAge, c.Secure}
	want := struct {
		HTTPOnly bool
		SameSite http.SameSite
		Path     string
		MaxAge   int
		Secure   bool
	}{true, http.SameSiteStrictMode, "/api", int(sessionTTL.Seconds()), wantSecure}
	if diff := cmp.Diff(want, got); diff != "" {
		t.Fatalf("cookie attributes mismatch (-want +got):\n%s", diff)
	}
	id, err := tokens.Verify(c.Value)
	if err != nil {
		t.Fatalf("the cookie's token doesn't verify: %v", err)
	}
	if diff := cmp.Diff(wantUser, id.Username); diff != "" {
		t.Fatalf("token user mismatch (-want +got):\n%s", diff)
	}
}

// assertExpiresAt checks expires_at is about one session lifetime from now.
func assertExpiresAt(t *testing.T, body string) {
	t.Helper()
	var got struct {
		ExpiresAt time.Time `json:"expires_at"`
	}
	if err := json.Unmarshal([]byte(body), &got); err != nil {
		t.Fatalf("decode: %v", err)
	}
	if off := time.Until(got.ExpiresAt) - sessionTTL; off.Abs() > clockSlack {
		t.Fatalf("expires_at %v is not about %s from now", got.ExpiresAt, sessionTTL)
	}
}

// decodeBodyWithoutExpiry parses a JSON body ("" = none) and drops
// expires_at, which assertExpiresAt checks on its own.
func decodeBodyWithoutExpiry(t *testing.T, s string) any {
	t.Helper()
	if s == "" {
		return nil
	}
	v := decodeJSON(t, s)
	if obj, ok := v.(map[string]any); ok {
		delete(obj, "expires_at")
	}
	return v
}
