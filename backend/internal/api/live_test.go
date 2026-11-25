package api_test

import (
	"bytes"
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/coder/websocket"
	"github.com/google/go-cmp/cmp"

	"github.com/FeelsCoderMan/plantwatch/backend/internal/api"
	"github.com/FeelsCoderMan/plantwatch/backend/internal/measurement"
	"github.com/FeelsCoderMan/plantwatch/backend/internal/pkg/logger"
	"github.com/FeelsCoderMan/plantwatch/backend/internal/realtime"
)

func TestLivePublishesBatches(t *testing.T) {
	at := time.Date(2026, 11, 25, 10, 0, 1, 0, time.UTC)

	tests := map[string]struct {
		batches    [][]measurement.Measurement
		wantFrames []string
	}{
		"a batch arrives as one measurements message, shaped like the REST answer": {
			batches: [][]measurement.Measurement{{
				{Device: measurement.DeviceSensor, Quantity: measurement.QuantityTemperature, Value: 26.4, MeasuredAt: at},
				{Device: measurement.DeviceSensor, Quantity: measurement.QuantityHumidity, Value: 55.1, MeasuredAt: at},
			}},
			wantFrames: []string{`{"type":"measurements","data":[
				{"device":"sensor","quantity":"temperature","value":26.4,"unit":"°C","measured_at":"2026-11-25T10:00:01Z"},
				{"device":"sensor","quantity":"humidity","value":55.1,"unit":"%","measured_at":"2026-11-25T10:00:01Z"}
			]}`},
		},
		"batches arrive in publish order": {
			batches: [][]measurement.Measurement{
				{{Device: measurement.DeviceSensor, Quantity: measurement.QuantityTemperature, Value: 21, MeasuredAt: at}},
				{{Device: measurement.DeviceSensor, Quantity: measurement.QuantityTemperature, Value: 22, MeasuredAt: at}},
			},
			wantFrames: []string{
				`{"type":"measurements","data":[{"device":"sensor","quantity":"temperature","value":21,"unit":"°C","measured_at":"2026-11-25T10:00:01Z"}]}`,
				`{"type":"measurements","data":[{"device":"sensor","quantity":"temperature","value":22,"unit":"°C","measured_at":"2026-11-25T10:00:01Z"}]}`,
			},
		},
	}

	for name, tc := range tests {
		t.Run(name, func(t *testing.T) {
			hub := realtime.NewHub(liveQueueSize)
			srv := startLiveServer(t, hub, logger.Discard())
			conns := []*websocket.Conn{dialLive(t, srv), dialLive(t, srv)} // two tabs, each gets the stream
			waitForSubscribers(t, hub, len(conns))

			publisher := api.NewMeasurementPublisher(hub)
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

func TestLiveDisconnects(t *testing.T) {
	tests := map[string]struct {
		end        func(t *testing.T, hub *realtime.Hub)
		wantStatus websocket.StatusCode // the close code the client sees; -1 when the connection is just cut
		wantLog    string               // in the connection's http_request record
	}{
		// Messages arrive faster than they can be written, so the client's
		// queue overflows and the hub drops it.
		"a client whose queue overflows is disconnected": {
			end: func(_ *testing.T, hub *realtime.Hub) {
				for range overflowFrames {
					hub.Publish([]byte(`"m"`))
				}
			},
			wantStatus: -1,
			wantLog:    `"level":"WARN"`,
		},
		// Fewer frames than the queue holds, but more bytes than the socket
		// buffers take while the client reads nothing: only the write time
		// limit can end this connection.
		"a client that stops reading is disconnected by the write time limit": {
			end: func(_ *testing.T, hub *realtime.Hub) {
				huge := []byte(`"` + strings.Repeat("x", stuckFrameBytes) + `"`)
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
			end: func(t *testing.T, hub *realtime.Hub) {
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
			hub := realtime.NewHub(liveQueueSize)
			logs := &syncBuffer{}
			srv := startLiveServer(t, hub, logger.New(logs, logger.LevelInfo, logger.FormatJSON))
			conn := dialLive(t, srv)
			waitForSubscribers(t, hub, 1)

			tc.end(t, hub)

			err := readUntilClosed(t, conn)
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
func startLiveServer(t *testing.T, hub *realtime.Hub, log *logger.Logger) *httptest.Server {
	t.Helper()
	srv := httptest.NewServer(api.NewRouter(log, api.NewLive(hub)))
	t.Cleanup(srv.Close)
	t.Cleanup(hub.Close) // first, so handlers return before the server waits for them
	return srv
}

// dialLive opens a WebSocket to the live endpoint.
func dialLive(t *testing.T, srv *httptest.Server) *websocket.Conn {
	t.Helper()
	ctx, cancel := context.WithTimeout(t.Context(), liveWait)
	defer cancel()
	conn, resp, err := websocket.Dial(ctx, "ws"+strings.TrimPrefix(srv.URL, "http")+"/api/ws", nil)
	if hasBody(resp) {
		_ = resp.Body.Close() // a failed handshake's answer; a successful one has no body
	}
	if err != nil {
		t.Fatalf("dial: %v", err)
	}
	conn.SetReadLimit(-1)
	t.Cleanup(func() { _ = conn.CloseNow() })
	return conn
}

// waitForSubscribers waits until n connections are subscribed, so nothing
// published afterwards can be missed.
func waitForSubscribers(t *testing.T, hub *realtime.Hub, n int) {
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
// returns why it ended; nil means it was still open when time ran out.
func readUntilClosed(t *testing.T, conn *websocket.Conn) error {
	t.Helper()
	ctx, cancel := context.WithTimeout(t.Context(), disconnectWait)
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
