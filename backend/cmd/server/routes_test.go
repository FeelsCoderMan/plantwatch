package main

import (
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/google/go-cmp/cmp"

	"github.com/FeelsCoderMan/plantwatch/backend/internal/api"
	"github.com/FeelsCoderMan/plantwatch/backend/internal/auth"
	"github.com/FeelsCoderMan/plantwatch/backend/internal/device"
	"github.com/FeelsCoderMan/plantwatch/backend/internal/measurement"
	"github.com/FeelsCoderMan/plantwatch/backend/internal/metrics"
	"github.com/FeelsCoderMan/plantwatch/backend/internal/pkg/logger"
	"github.com/FeelsCoderMan/plantwatch/backend/internal/realtime"
	"github.com/FeelsCoderMan/plantwatch/backend/internal/registers"
)

// guard is what a route demands.
type guard struct {
	public bool              // anyone, signed in or not
	needs  []auth.Capability // with a session: every one of these (none = any session)
}

// routeGuards is every route the server mounts and what it demands. A route
// missing from here fails the test, so a new route can't ship unguarded.
var routeGuards = map[string]guard{
	"GET /healthz":                  {public: true},
	"GET /readyz":                   {public: true},
	"GET /metrics":                  {public: true}, // Prometheus scrapes it without a session
	"POST /api/auth/login":          {public: true},
	"POST /api/auth/logout":         {public: true},
	"GET /api/auth/me":              {},
	"GET /api/measurements":         {needs: []auth.Capability{auth.ReadSensor}},
	"GET /api/measurements/latest":  {needs: []auth.Capability{auth.ReadSensor}},
	"GET /api/devices":              {needs: []auth.Capability{auth.ReadDeviceStatus}},
	"GET /api/relays":               {needs: []auth.Capability{auth.ReadRelay}},
	"POST /api/relays/:channel":     {needs: []auth.Capability{auth.WriteRelay}},
	"GET /api/events":               {needs: []auth.Capability{auth.ReadEvents}},
	"GET /api/metrics/poll-success": {needs: []auth.Capability{auth.ReadDeviceStatus}},
	"GET /api/fan-control":          {needs: []auth.Capability{auth.ReadRelay}},
	"PUT /api/fan-control":          {needs: []auth.Capability{auth.WriteThresholds}},
	"GET /api/ws":                   {needs: []auth.Capability{auth.ReadSensor, auth.ReadDeviceStatus, auth.ReadRelay, auth.ReadEvents}},
}

func TestEveryRouteIsGuarded(t *testing.T) {
	tokens := auth.NewTokens([]byte("route table test key, 32 bytes."), time.Hour)
	router := testRouter(tokens)

	mounted := map[string]bool{}
	for _, r := range router.Routes() {
		key := r.Method + " " + r.Path
		mounted[key] = true
		if _, known := routeGuards[key]; !known {
			t.Errorf("%s is not in routeGuards: say what it demands", key)
		}
	}
	for key := range routeGuards {
		if !mounted[key] {
			t.Errorf("%s is in routeGuards but not mounted", key)
		}
	}

	for key, g := range routeGuards {
		if g.public {
			t.Run(key+" is open without a session", func(t *testing.T) {
				assertNotRefused(t, router, key)
			})
			continue
		}
		t.Run(key+" without a session", func(t *testing.T) {
			assertStatus(t, router, key, "", http.StatusUnauthorized)
		})
		for _, needed := range g.needs {
			t.Run(key+" without "+string(needed), func(t *testing.T) {
				assertStatus(t, router, key, sessionWithout(t, tokens, needed), http.StatusForbidden)
			})
		}
	}
}

// testRouter mounts the server's real handler groups; their stores are never
// reached, because every probe here is refused before its handler runs.
func testRouter(tokens *auth.Tokens) *gin.Engine {
	board := device.NewStatusBoard([]measurement.Device{measurement.DeviceSensor}, nil, nil, logger.Discard())
	hub := realtime.NewHub(1)
	parts := serverParts{
		hub: hub, board: board, relayLabels: make([]string, registers.RelayChannels),
		metrics: metrics.New(make([]string, registers.RelayChannels), hub.Subscribers),
	}
	return api.NewRouter(logger.Discard(), handlerGroups(parts, sessions{tokens: tokens})...)
}

// sessionWithout signs a session holding the whole catalog except missing.
func sessionWithout(t *testing.T, tokens *auth.Tokens, missing auth.Capability) string {
	t.Helper()
	caps := slices.DeleteFunc(auth.RoleOperator.Capabilities(), func(c auth.Capability) bool { return c == missing })
	token, _, err := tokens.Issue("tester", caps)
	if err != nil {
		t.Fatalf("issue: %v", err)
	}
	return token
}

// assertStatus sends "METHOD path" with session token ("" = none), from the
// console's own origin, so the session guard (not the CSRF check) answers.
func assertStatus(t *testing.T, router http.Handler, key, token string, want int) {
	t.Helper()
	method, path, _ := strings.Cut(key, " ")
	req := httptest.NewRequestWithContext(t.Context(), method, strings.Replace(path, ":channel", "1", 1), nil)
	req.Header.Set("Origin", "http://"+req.Host)
	if token != "" {
		req.Header.Add("Cookie", api.SessionCookie+"="+token) // sent by a client: Secure/HttpOnly are the server's to set
	}
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, req)
	if diff := cmp.Diff(want, rec.Code); diff != "" {
		t.Fatalf("status mismatch (-want +got):\n%s", diff)
	}
}

// assertNotRefused sends "METHOD path" with no session, from the console's own
// origin, and fails if the answer is a refusal (401 or 403). What the handler
// then does with no database behind it doesn't matter here.
func assertNotRefused(t *testing.T, router http.Handler, key string) {
	t.Helper()
	method, path, _ := strings.Cut(key, " ")
	req := httptest.NewRequestWithContext(t.Context(), method, path, nil)
	req.Header.Set("Origin", "http://"+req.Host)
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, req)
	if isRefusal(rec.Code) {
		t.Fatalf("a public route refused a request without a session: %d", rec.Code)
	}
}

// isRefusal reports whether status refuses a caller for who they are.
func isRefusal(status int) bool {
	return status == http.StatusUnauthorized || status == http.StatusForbidden
}
