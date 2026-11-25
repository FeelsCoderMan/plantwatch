package api_test

import (
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/google/go-cmp/cmp"

	"github.com/FeelsCoderMan/plantwatch/backend/internal/api"
	"github.com/FeelsCoderMan/plantwatch/backend/internal/device"
	"github.com/FeelsCoderMan/plantwatch/backend/internal/measurement"
	"github.com/FeelsCoderMan/plantwatch/backend/internal/pkg/logger"
	"github.com/FeelsCoderMan/plantwatch/backend/internal/realtime"
)

var (
	seenAt   = time.Date(2026, 11, 25, 10, 42, 3, 0, time.UTC)
	failedAt = time.Date(2026, 11, 25, 10, 42, 9, 0, time.UTC)
)

// Device health as clients see it, over REST and pushed live.
var healthCases = map[string]struct {
	health device.Health
	want   string
}{
	"not Polled yet: everything unknown is null": {
		health: device.Health{Device: measurement.DeviceSensor, Status: device.StatusUnknown},
		want:   `{"device":"sensor","status":"unknown","last_seen":null,"last_error":null,"last_error_at":null}`,
	},
	"Online, never failed": {
		health: device.Health{Device: measurement.DeviceSensor, Status: device.StatusOnline, LastSeen: seenAt},
		want:   `{"device":"sensor","status":"online","last_seen":"2026-11-25T10:42:03Z","last_error":null,"last_error_at":null}`,
	},
	"Offline, with why and when": {
		health: device.Health{
			Device: measurement.DeviceSensor, Status: device.StatusOffline, LastSeen: seenAt,
			LastError: device.ErrorTimeout, LastErrorAt: failedAt,
		},
		want: `{"device":"sensor","status":"offline","last_seen":"2026-11-25T10:42:03Z","last_error":"timeout","last_error_at":"2026-11-25T10:42:09Z"}`,
	},
	"failed before ever answering": {
		health: device.Health{
			Device: measurement.DeviceSensor, Status: device.StatusDegraded,
			LastError: device.ErrorConnectionFailed, LastErrorAt: failedAt,
		},
		want: `{"device":"sensor","status":"degraded","last_seen":null,"last_error":"connection_failed","last_error_at":"2026-11-25T10:42:09Z"}`,
	},
}

func TestDevicesEndpoint(t *testing.T) {
	for name, tc := range healthCases {
		t.Run(name, func(t *testing.T) {
			router := api.NewRouter(logger.Discard(), api.NewDevices(fakeDevices{tc.health}, testAccess()))
			rec := httptest.NewRecorder()

			router.ServeHTTP(rec, asOperator(t, httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/api/devices", nil)))

			if diff := cmp.Diff(http.StatusOK, rec.Code); diff != "" {
				t.Fatalf("status mismatch (-want +got):\n%s", diff)
			}
			if diff := cmp.Diff(decodeJSON(t, "["+tc.want+"]"), decodeJSON(t, rec.Body.String())); diff != "" {
				t.Fatalf("body mismatch (-want +got):\n%s", diff)
			}
		})
	}
}

func TestDeviceStatusIsPushed(t *testing.T) {
	for name, tc := range healthCases {
		t.Run(name, func(t *testing.T) {
			hub := realtime.NewHub(liveQueueSize)
			srv := startLiveServer(t, hub, logger.Discard())
			conn := dialLive(t, srv)
			waitForSubscribers(t, hub, 1)

			if err := api.NewLivePublisher(hub, testLabels).PublishStatus(tc.health); err != nil {
				t.Fatalf("PublishStatus: %v", err)
			}

			want := decodeJSON(t, `{"type":"device_status","data":`+tc.want+`}`)
			if diff := cmp.Diff(want, decodeJSON(t, readFrame(t, conn))); diff != "" {
				t.Fatalf("message mismatch (-want +got):\n%s", diff)
			}
		})
	}
}

// fakeDevices serves fixed Device health.
type fakeDevices []device.Health

func (f fakeDevices) All() []device.Health { return f }
