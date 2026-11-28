package server

import (
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/google/go-cmp/cmp"

	"github.com/FeelsCoderMan/plantwatch/backend/internal/adapter/metrics"
	"github.com/FeelsCoderMan/plantwatch/backend/internal/adapter/tokens"
	"github.com/FeelsCoderMan/plantwatch/backend/internal/domain/access"
	"github.com/FeelsCoderMan/plantwatch/backend/internal/domain/device"
	"github.com/FeelsCoderMan/plantwatch/backend/internal/pkg/logger"
	"github.com/FeelsCoderMan/plantwatch/backend/internal/service/polling"
	"github.com/FeelsCoderMan/plantwatch/backend/internal/testutil/testtokens"
	"github.com/FeelsCoderMan/plantwatch/backend/internal/transport/httpapi"
	"github.com/FeelsCoderMan/plantwatch/backend/internal/transport/livehub"
)

// guard is what a route demands.
type guard struct {
	public bool                // anyone, signed in or not
	needs  []access.Capability // with a session: every one of these (none = any session)
	anyOf  []access.Capability // with a session: at least one of these
}

// needsAnyOne reports whether the route takes a session holding any one of anyOf.
func (g guard) needsAnyOne() bool {
	return len(g.anyOf) > 0
}

// routeGuards is every route the server mounts and what it demands. A route
// missing from here fails the test, so a new route can't ship unguarded.
var routeGuards = map[string]guard{
	"GET /healthz":                  {public: true},
	"GET /readyz":                   {public: true},
	"GET /metrics":                  {public: true}, // Prometheus scrapes it without a session
	"GET /api/measurements":         {needs: []access.Capability{access.ReadSensor}},
	"GET /api/measurements/latest":  {needs: []access.Capability{access.ReadSensor}},
	"GET /api/devices":              {needs: []access.Capability{access.ReadDeviceStatus}},
	"GET /api/relays":               {needs: []access.Capability{access.ReadRelay}},
	"POST /api/relays/:channel":     {needs: []access.Capability{access.WriteRelay}},
	"GET /api/events":               {needs: []access.Capability{access.ReadEvents}},
	"GET /api/metrics/poll-success": {needs: []access.Capability{access.ReadDeviceStatus}},
	"GET /api/fan-control":          {needs: []access.Capability{access.ReadRelay}},
	"PUT /api/fan-control/:rule":    {needs: []access.Capability{access.WriteThresholds}},
	"GET /api/ws":                   {anyOf: []access.Capability{access.ReadSensor, access.ReadDeviceStatus, access.ReadRelay, access.ReadEvents}},
}

func TestEveryRouteIsGuarded(t *testing.T) {
	identity := testtokens.New()
	router := testRouter(t, identity)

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
				assertNotRefused(t, router, key, "")
			})
			continue
		}
		t.Run(key+" without a session", func(t *testing.T) {
			assertStatus(t, router, key, "", http.StatusUnauthorized)
		})
		for _, needed := range g.needs {
			t.Run(key+" without "+string(needed), func(t *testing.T) {
				assertStatus(t, router, key, sessionWithout(t, identity, needed), http.StatusForbidden)
			})
		}
		if g.needsAnyOne() {
			assertAnyOf(t, router, identity, key, g.anyOf)
		}
	}
}

// assertAnyOf checks a route that needs at least one of caps: a session
// holding none of them is refused, one holding just one of them is not.
func assertAnyOf(t *testing.T, router http.Handler, identity *testtokens.Issuer, key string, caps []access.Capability) {
	t.Helper()
	t.Run(key+" with none of its Capabilities", func(t *testing.T) {
		assertStatus(t, router, key, sessionWithout(t, identity, caps...), http.StatusForbidden)
	})
	for _, c := range caps {
		t.Run(key+" with only "+string(c), func(t *testing.T) {
			assertNotRefused(t, router, key, identity.Access(t, "tester", []access.Capability{c}, time.Hour))
		})
	}
}

// testRouter mounts the server's real handler groups; their stores are never
// reached, because every probe here is refused before its handler runs.
func testRouter(t *testing.T, identity *testtokens.Issuer) *gin.Engine {
	t.Helper()
	verifier, err := tokens.NewRS256(identity.PublicKeyPEM())
	if err != nil {
		t.Fatalf("NewRS256: %v", err)
	}
	board := polling.NewStatusBoard([]device.Device{device.Sensor}, fanOut{}, nil, logger.Discard())
	hub := livehub.NewHub(1)
	parts := serverParts{
		hub: hub, board: board, relayLabels: make([]string, device.RelayChannels),
		metrics: metrics.New(polledDevices, make([]string, device.RelayChannels), []string{"fan-1"}, hub.Subscribers),
	}
	return httpapi.NewRouter(logger.Discard(), handlerGroups(parts, verifier)...)
}

// sessionWithout signs a session holding the whole catalog except missing.
func sessionWithout(t *testing.T, identity *testtokens.Issuer, missing ...access.Capability) string {
	t.Helper()
	caps := slices.DeleteFunc(slices.Clone(testtokens.Catalog), func(c access.Capability) bool { return slices.Contains(missing, c) })
	return identity.Access(t, "tester", caps, time.Hour)
}

// assertStatus sends "METHOD path" with session token ("" = none), from the
// console's own origin, so the session guard (not the CSRF check) answers.
func assertStatus(t *testing.T, router http.Handler, key, token string, want int) {
	t.Helper()
	method, path, _ := strings.Cut(key, " ")
	req := httptest.NewRequestWithContext(t.Context(), method, strings.Replace(path, ":channel", "1", 1), nil)
	req.Header.Set("Origin", "http://"+req.Host)
	if token != "" {
		req.Header.Add("Cookie", httpapi.SessionCookie+"="+token) // sent by a client: Secure/HttpOnly are the server's to set
	}
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, req)
	if diff := cmp.Diff(want, rec.Code); diff != "" {
		t.Fatalf("status mismatch (-want +got):\n%s", diff)
	}
}

// assertNotRefused sends "METHOD path" with session token ("" = none), from
// the console's own origin, and fails if the answer is a refusal (401 or
// 403). What the handler then does with no database behind it doesn't matter
// here.
func assertNotRefused(t *testing.T, router http.Handler, key, token string) {
	t.Helper()
	method, path, _ := strings.Cut(key, " ")
	req := httptest.NewRequestWithContext(t.Context(), method, path, nil)
	req.Header.Set("Origin", "http://"+req.Host)
	if token != "" {
		req.Header.Add("Cookie", httpapi.SessionCookie+"="+token)
	}
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, req)
	if isRefusal(rec.Code) {
		t.Fatalf("%s refused the request: %d", key, rec.Code)
	}
}

// isRefusal reports whether status refuses a caller for who they are.
func isRefusal(status int) bool {
	return status == http.StatusUnauthorized || status == http.StatusForbidden
}
