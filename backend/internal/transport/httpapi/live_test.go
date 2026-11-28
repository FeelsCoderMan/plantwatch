package httpapi_test

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/coder/websocket"
	"github.com/google/go-cmp/cmp"

	"github.com/FeelsCoderMan/plantwatch/backend/internal/domain/access"
	"github.com/FeelsCoderMan/plantwatch/backend/internal/domain/control"
	"github.com/FeelsCoderMan/plantwatch/backend/internal/domain/device"
	"github.com/FeelsCoderMan/plantwatch/backend/internal/domain/measurement"
	"github.com/FeelsCoderMan/plantwatch/backend/internal/pkg/logger"
	"github.com/FeelsCoderMan/plantwatch/backend/internal/transport/httpapi"
	"github.com/FeelsCoderMan/plantwatch/backend/internal/transport/livehub"
)

func TestLivePublishesBatches(t *testing.T) {
	at := time.Date(2026, 11, 25, 10, 0, 1, 0, time.UTC)

	tests := map[string]struct {
		batches    [][]measurement.Measurement
		wantFrames []string
	}{
		"a batch arrives as one measurements message, shaped like the REST answer": {
			batches: [][]measurement.Measurement{{
				{Device: device.Sensor, Quantity: measurement.QuantityTemperature, Value: 26.4, MeasuredAt: at},
				{Device: device.Sensor, Quantity: measurement.QuantityHumidity, Value: 55.1, MeasuredAt: at},
			}},
			wantFrames: []string{`{"type":"measurements","data":[
				{"device":"sensor","quantity":"temperature","value":26.4,"unit":"°C","measured_at":"2026-11-25T10:00:01Z"},
				{"device":"sensor","quantity":"humidity","value":55.1,"unit":"%","measured_at":"2026-11-25T10:00:01Z"}
			]}`},
		},
		"batches arrive in publish order": {
			batches: [][]measurement.Measurement{
				{{Device: device.Sensor, Quantity: measurement.QuantityTemperature, Value: 21, MeasuredAt: at}},
				{{Device: device.Sensor, Quantity: measurement.QuantityTemperature, Value: 22, MeasuredAt: at}},
			},
			wantFrames: []string{
				`{"type":"measurements","data":[{"device":"sensor","quantity":"temperature","value":21,"unit":"°C","measured_at":"2026-11-25T10:00:01Z"}]}`,
				`{"type":"measurements","data":[{"device":"sensor","quantity":"temperature","value":22,"unit":"°C","measured_at":"2026-11-25T10:00:01Z"}]}`,
			},
		},
	}

	for name, tc := range tests {
		t.Run(name, func(t *testing.T) {
			hub := livehub.NewHub(liveQueueSize)
			srv := startLiveServer(t, hub, logger.Discard())
			conns := []*websocket.Conn{dialLive(t, srv), dialLive(t, srv)} // two tabs, each gets the stream
			waitForSubscribers(t, hub, len(conns))

			publisher := httpapi.NewLivePublisher(hub, testLabels)
			for _, b := range tc.batches {
				if err := publisher.Publish(b); err != nil {
					t.Fatalf("Publish: %v", err)
				}
			}

			for i, conn := range conns {
				var got []any
				for range tc.wantFrames {
					got = append(got, decodeJSON(t, readFrame(t, conn)))
				}
				var want []any
				for _, f := range tc.wantFrames {
					want = append(want, decodeJSON(t, f))
				}
				if diff := cmp.Diff(want, got); diff != "" {
					t.Fatalf("tab %d frames mismatch (-want +got):\n%s", i+1, diff)
				}
			}
		})
	}
}

// A rule's saved settings arrive as one fan_control message naming the
// rule, shaped like one item of GET /api/fan-control.
func TestLivePublishesFanControl(t *testing.T) {
	hub := livehub.NewHub(liveQueueSize)
	srv := startLiveServer(t, hub, logger.Discard())
	conn := dialLive(t, srv)
	waitForSubscribers(t, hub, 1)
	booster := control.SavedRule{
		Rule:  control.Rule{ID: "booster", Fans: []control.Fan{{Channel: 7, Label: "Spare 7"}}},
		Saved: control.Saved{Settings: control.Settings{Mode: control.ModeAuto, Band: control.Band{Lower: 31, Upper: 33}}, Version: 2, UpdatedBy: "operator", UpdatedAt: savedAt},
	}

	if err := httpapi.NewLivePublisher(hub, testLabels).PublishFanControl(booster); err != nil {
		t.Fatalf("PublishFanControl: %v", err)
	}

	want := `{"type":"fan_control","data":{` + boosterChannels + `,"mode":"auto","lower":31,"upper":33,"version":2,"updated_by":"operator","updated_at":"2026-11-26T09:00:00Z"}}`
	if diff := cmp.Diff(decodeJSON(t, want), decodeJSON(t, readFrame(t, conn))); diff != "" {
		t.Fatalf("frame mismatch (-want +got):\n%s", diff)
	}
}

// Each connection carries only the messages its session may read: one of
// every type is published, and the session sees just its own, in order.
func TestLiveSendsOnlyWhatTheSessionMayRead(t *testing.T) {
	tests := map[string]struct {
		caps      []access.Capability
		wantTypes []string
	}{
		"the Sensor only: measurements": {
			caps:      []access.Capability{access.ReadSensor},
			wantTypes: []string{"measurements"},
		},
		"device status only: status changes": {
			caps:      []access.Capability{access.ReadDeviceStatus},
			wantTypes: []string{"device_status"},
		},
		"the relays only: relay states and Fan control": {
			caps:      []access.Capability{access.ReadRelay},
			wantTypes: []string{"relay_states", "fan_control"},
		},
		"Events only: Events": {
			caps:      []access.Capability{access.ReadEvents},
			wantTypes: []string{"event"},
		},
		"the Sensor and Events: both, nothing else": {
			caps:      []access.Capability{access.ReadSensor, access.ReadEvents},
			wantTypes: []string{"measurements", "event"},
		},
		"every read: everything": {
			caps:      everyRead,
			wantTypes: []string{"measurements", "device_status", "relay_states", "fan_control", "event"},
		},
	}

	for name, tc := range tests {
		t.Run(name, func(t *testing.T) {
			hub := livehub.NewHub(oneOfEachQueue)
			srv := startLiveServer(t, hub, logger.Discard())
			conn, status, err := dialAs(t, srv, issueWith(t, tc.caps...))
			if err != nil {
				t.Fatalf("dial: %v (HTTP %d)", err, status)
			}
			waitForSubscribers(t, hub, 1)

			publishOneOfEach(t, httpapi.NewLivePublisher(hub, testLabels))

			if diff := cmp.Diff(tc.wantTypes, readTypesUntilQuiet(t, conn)); diff != "" {
				t.Fatalf("message types mismatch (-want +got):\n%s", diff)
			}
		})
	}
}

// publishOneOfEach publishes one message of every live type, in a fixed order.
func publishOneOfEach(t *testing.T, p *httpapi.LivePublisher) {
	t.Helper()
	at := time.Date(2026, 11, 25, 10, 0, 1, 0, time.UTC)
	booster := control.SavedRule{
		Rule:  control.Rule{ID: "booster", Fans: []control.Fan{{Channel: 7, Label: "Spare 7"}}},
		Saved: control.Saved{Settings: control.Settings{Mode: control.ModeAuto, Band: control.Band{Lower: 31, Upper: 33}}},
	}
	publish := []func() error{
		func() error {
			return p.Publish([]measurement.Measurement{{Device: device.Sensor, Quantity: measurement.QuantityTemperature, Value: 26.4, MeasuredAt: at}})
		},
		func() error { return p.PublishStatus(device.NewHealth(device.Sensor)) },
		func() error { return p.PublishRelayStates(nil) },
		func() error { return p.PublishFanControl(booster) },
		func() error { return p.PublishEvent(switchedFan) },
	}
	for _, send := range publish {
		if err := send(); err != nil {
			t.Fatalf("publish: %v", err)
		}
	}
}

// readTypesUntilQuiet returns the type of every frame that arrives until
// none has for liveQuiet.
func readTypesUntilQuiet(t *testing.T, conn *websocket.Conn) []string {
	t.Helper()
	var types []string
	for {
		ctx, cancel := context.WithTimeout(t.Context(), liveQuiet)
		_, data, err := conn.Read(ctx)
		cancel()
		if err != nil {
			return types
		}
		var msg struct {
			Type string `json:"type"`
		}
		if err := json.Unmarshal(data, &msg); err != nil {
			t.Fatalf("decode frame %s: %v", data, err)
		}
		types = append(types, msg.Type)
	}
}

func TestLiveDisconnects(t *testing.T) {
	tests := map[string]struct {
		end        func(t *testing.T, hub *livehub.Hub)
		wantStatus websocket.StatusCode // the close code the client sees; -1 when the connection is just cut
		wantLog    string               // in the connection's http_request record
	}{
		// Messages arrive faster than they can be written, so the client's
		// queue overflows and the hub drops it.
		"a client whose queue overflows is disconnected": {
			end: func(_ *testing.T, hub *livehub.Hub) {
				for range overflowFrames {
					hub.Publish([]byte(`{"type":"event","data":"m"}`))
				}
			},
			wantStatus: -1,
			wantLog:    `"level":"WARN"`,
		},
		// Fewer frames than the queue holds, but more bytes than the socket
		// buffers take while the client reads nothing: only the write time
		// limit can end this connection.
		"a client that stops reading is disconnected by the write time limit": {
			end: func(_ *testing.T, hub *livehub.Hub) {
				huge := []byte(`{"type":"event","data":"` + strings.Repeat("x", stuckFrameBytes) + `"}`) // one the session may read
				for range stuckFrames {
					hub.Publish(huge)
				}
				time.Sleep(stuckPause) // read nothing for longer than the server waits
			},
			wantStatus: -1,
			wantLog:    `"level":"WARN"`,
		},
		// Shutdown waits for the handler, which closes politely first.
		"shutdown closes the connection as going away, and waits for it": {
			end: func(t *testing.T, hub *livehub.Hub) {
				t.Helper()
				go func() {
					ctx, cancel := context.WithTimeout(context.Background(), liveWait)
					defer cancel()
					if err := hub.Shutdown(ctx); err != nil {
						t.Errorf("Shutdown: %v", err)
					}
				}()
			},
			wantStatus: websocket.StatusGoingAway,
			wantLog:    `"level":"INFO"`,
		},
	}

	for name, tc := range tests {
		t.Run(name, func(t *testing.T) {
			hub := livehub.NewHub(liveQueueSize)
			logs := &syncBuffer{}
			srv := startLiveServer(t, hub, logger.New(logs, logger.LevelInfo, logger.FormatJSON))
			conn := dialLive(t, srv)
			waitForSubscribers(t, hub, 1)

			tc.end(t, hub)

			err := readUntilClosed(t, conn, disconnectWait)
			if err == nil {
				t.Fatal("connection still open")
			}
			if diff := cmp.Diff(tc.wantStatus, websocket.CloseStatus(err)); diff != "" {
				t.Fatalf("close status mismatch (-want +got):\n%s", diff)
			}
			record := waitForLog(t, logs, `"path":"/api/ws"`)
			if !strings.Contains(record, tc.wantLog) {
				t.Fatalf("http_request record %s does not contain %s", record, tc.wantLog)
			}
		})
	}
}

// startLiveServer serves the live endpoint on a test HTTP server.
func startLiveServer(t *testing.T, hub *livehub.Hub, log *logger.Logger) *httptest.Server {
	t.Helper()
	srv := httptest.NewServer(httpapi.NewRouter(log, httpapi.NewLive(hub, testAccess())))
	t.Cleanup(srv.Close)
	t.Cleanup(hub.Close) // first, so handlers return before the server waits for them
	return srv
}

// dialLive opens a WebSocket to the live endpoint.
func dialLive(t *testing.T, srv *httptest.Server) *websocket.Conn {
	t.Helper()
	conn, status, err := dialAs(t, srv, identityService.Access(t, "operator", everyCapability, time.Hour))
	if err != nil {
		t.Fatalf("dial: %v (HTTP %d)", err, status)
	}
	return conn
}

// dialAs opens a WebSocket to the live endpoint with session token ("" = no
// cookie), returning the handshake's HTTP status when it is refused.
func dialAs(t *testing.T, srv *httptest.Server, token string) (*websocket.Conn, int, error) {
	t.Helper()
	ctx, cancel := context.WithTimeout(t.Context(), liveWait)
	defer cancel()
	header := http.Header{}
	if token != "" {
		header.Set("Cookie", httpapi.SessionCookie+"="+token)
	}
	conn, resp, err := websocket.Dial(ctx, "ws"+strings.TrimPrefix(srv.URL, "http")+"/api/ws", &websocket.DialOptions{HTTPHeader: header})
	status := 0
	if resp != nil {
		status = resp.StatusCode
	}
	if hasBody(resp) {
		_ = resp.Body.Close() // a failed handshake's answer; a successful one has no body
	}
	if err != nil {
		return nil, status, err
	}
	conn.SetReadLimit(-1)
	t.Cleanup(func() { _ = conn.CloseNow() })
	return conn, status, nil
}

// waitForSubscribers waits until n connections are subscribed, so nothing
// published afterwards can be missed.
func waitForSubscribers(t *testing.T, hub *livehub.Hub, n int) {
	t.Helper()
	deadline := time.Now().Add(liveWait)
	for hub.Subscribers() < n {
		if time.Now().After(deadline) {
			t.Fatalf("only %d of %d clients subscribed", hub.Subscribers(), n)
		}
		time.Sleep(time.Millisecond)
	}
}

// readFrame reads one text frame.
func readFrame(t *testing.T, conn *websocket.Conn) string {
	t.Helper()
	ctx, cancel := context.WithTimeout(t.Context(), liveWait)
	defer cancel()
	typ, data, err := conn.Read(ctx)
	if err != nil {
		t.Fatalf("read: %v", err)
	}
	if typ != websocket.MessageText {
		t.Fatalf("frame type %v, want text", typ)
	}
	return string(data)
}

// readUntilClosed reads and discards frames until the connection ends, and
// returns why it ended; nil means it was still open after wait.
func readUntilClosed(t *testing.T, conn *websocket.Conn, wait time.Duration) error {
	t.Helper()
	ctx, cancel := context.WithTimeout(t.Context(), wait)
	defer cancel()
	for {
		_, _, err := conn.Read(ctx)
		if errors.Is(err, context.DeadlineExceeded) {
			return nil
		}
		if err != nil {
			return err
		}
	}
}

// hasBody reports whether the handshake left a response body to close.
func hasBody(resp *http.Response) bool {
	return resp != nil && resp.Body != nil
}

// syncBuffer is a log sink safe to write from handlers and read from the test.
type syncBuffer struct {
	mu  sync.Mutex
	buf bytes.Buffer
}

func (b *syncBuffer) Write(p []byte) (int, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.buf.Write(p)
}

func (b *syncBuffer) String() string {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.buf.String()
}

// waitForLog waits for a log line containing want (the handler logs after
// the client already sees its connection end) and returns that line.
func waitForLog(t *testing.T, logs *syncBuffer, want string) string {
	t.Helper()
	deadline := time.Now().Add(liveWait)
	for time.Now().Before(deadline) {
		for line := range strings.Lines(logs.String()) {
			if strings.Contains(line, want) {
				return line
			}
		}
		time.Sleep(time.Millisecond)
	}
	t.Fatalf("no log line containing %s in:\n%s", want, logs.String())
	return ""
}

// The live stream needs a session that may read any one of what it carries;
// the connection ends, with close code 4401, when that session expires.
func TestLiveSessions(t *testing.T) {
	tests := map[string]struct {
		token      func(t *testing.T) string
		wantStatus int                  // the handshake's HTTP status when refused; 0 = accepted
		wantClose  websocket.StatusCode // how an accepted connection ends; 0 = it stays open
	}{
		"no session: refused before the upgrade": {
			token:      func(*testing.T) string { return "" },
			wantStatus: http.StatusUnauthorized,
		},
		"a session that may read nothing the stream carries: refused": {
			token:      func(t *testing.T) string { return issueWith(t, access.ReadThermocouple, access.WriteRelay) },
			wantStatus: http.StatusForbidden,
		},
		"a session that may read only the Sensor stays open": {
			token: func(t *testing.T) string { return issueWith(t, access.ReadSensor) },
		},
		"a session that may read only device status stays open": {
			token: func(t *testing.T) string { return issueWith(t, access.ReadDeviceStatus) },
		},
		"a session that may read only the relays stays open": {
			token: func(t *testing.T) string { return issueWith(t, access.ReadRelay) },
		},
		"a session that may read only Events stays open": {
			token: func(t *testing.T) string { return issueWith(t, access.ReadEvents) },
		},
		"a viewer's session stays open": {
			token: func(t *testing.T) string {
				return identityService.Access(t, "viewer", everyRead, time.Hour)
			},
		},
		"a session about to expire is closed with 4401 when it does": {
			token: func(t *testing.T) string {
				return identityService.Access(t, "viewer", everyRead, shortSession)
			},
			wantClose: sessionExpiredClose,
		},
	}

	for name, tc := range tests {
		t.Run(name, func(t *testing.T) {
			hub := livehub.NewHub(liveQueueSize)
			srv := startLiveServer(t, hub, logger.Discard())

			conn, status, err := dialAs(t, srv, tc.token(t))

			if tc.wantStatus != 0 {
				if diff := cmp.Diff(tc.wantStatus, status); diff != "" {
					t.Fatalf("handshake status mismatch (-want +got): %v\n%s", err, diff)
				}
				return
			}
			if err != nil {
				t.Fatalf("dial: %v (HTTP %d)", err, status)
			}
			got := websocket.CloseStatus(readUntilClosed(t, conn, 2*shortSession))
			if diff := cmp.Diff(closeOrOpen(tc.wantClose), got); diff != "" {
				t.Fatalf("how the connection ended mismatch (-want +got):\n%s", diff)
			}
		})
	}
}

// closeOrOpen is the CloseStatus readUntilClosed reports: the close code, or
// -1 when the connection was still open (no close error) at the deadline.
func closeOrOpen(code websocket.StatusCode) websocket.StatusCode {
	if code == 0 {
		return -1
	}
	return code
}
