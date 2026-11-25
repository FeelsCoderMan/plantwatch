package device_test

import (
	"testing"
	"time"

	"github.com/google/go-cmp/cmp"
	"github.com/google/go-cmp/cmp/cmpopts"

	"github.com/FeelsCoderMan/plantwatch/backend/internal/device"
	"github.com/FeelsCoderMan/plantwatch/backend/internal/measurement"
)

func TestHealthAfter(t *testing.T) {
	// One Poll a second from t0; ok / fail(code) build each Poll's outcome.
	t0 := time.Date(2026, 11, 25, 10, 0, 0, 0, time.UTC)
	at := func(s int) time.Time { return t0.Add(time.Duration(s) * time.Second) }
	ok := func(s int) device.PollOutcome { return device.PollOutcome{At: at(s)} }
	fail := func(s int, code device.ErrorCode) device.PollOutcome {
		return device.PollOutcome{At: at(s), Err: code}
	}

	tests := map[string]struct {
		polls        []device.PollOutcome
		wantStatuses []device.Status // after each Poll
		want         device.Health   // after the last Poll
	}{
		"no Poll yet is Unknown": {
			want: device.Health{Device: measurement.DeviceSensor, Status: device.StatusUnknown},
		},
		"a successful Poll is Online": {
			polls:        []device.PollOutcome{ok(0)},
			wantStatuses: []device.Status{device.StatusOnline},
			want:         device.Health{Device: measurement.DeviceSensor, Status: device.StatusOnline, LastSeen: at(0)},
		},
		"a first Poll that fails is Degraded, never seen": {
			polls:        []device.PollOutcome{fail(0, device.ErrorConnectionFailed)},
			wantStatuses: []device.Status{device.StatusDegraded},
			want: device.Health{
				Device: measurement.DeviceSensor, Status: device.StatusDegraded,
				LastError: device.ErrorConnectionFailed, LastErrorAt: at(0),
			},
		},
		"three failures in a row are Offline": {
			polls: []device.PollOutcome{
				ok(0), fail(1, device.ErrorTimeout), fail(2, device.ErrorTimeout), fail(3, device.ErrorMalformedResponse),
			},
			wantStatuses: []device.Status{
				device.StatusOnline, device.StatusDegraded, device.StatusDegraded, device.StatusOffline,
			},
			want: device.Health{
				Device: measurement.DeviceSensor, Status: device.StatusOffline, LastSeen: at(0),
				LastError: device.ErrorMalformedResponse, LastErrorAt: at(3),
			},
		},
		"further failures stay Offline": {
			polls: []device.PollOutcome{
				fail(0, device.ErrorTimeout), fail(1, device.ErrorTimeout), fail(2, device.ErrorTimeout), fail(3, device.ErrorTimeout),
			},
			wantStatuses: []device.Status{
				device.StatusDegraded, device.StatusDegraded, device.StatusOffline, device.StatusOffline,
			},
			want: device.Health{
				Device: measurement.DeviceSensor, Status: device.StatusOffline,
				LastError: device.ErrorTimeout, LastErrorAt: at(3),
			},
		},
		"one success brings an Offline Device back Online, keeping the last error": {
			polls: []device.PollOutcome{
				fail(0, device.ErrorTimeout), fail(1, device.ErrorTimeout), fail(2, device.ErrorTimeout), ok(3),
			},
			wantStatuses: []device.Status{
				device.StatusDegraded, device.StatusDegraded, device.StatusOffline, device.StatusOnline,
			},
			want: device.Health{
				Device: measurement.DeviceSensor, Status: device.StatusOnline, LastSeen: at(3),
				LastError: device.ErrorTimeout, LastErrorAt: at(2),
			},
		},
		"a success in between restarts the count toward Offline": {
			polls: []device.PollOutcome{
				fail(0, device.ErrorTimeout), fail(1, device.ErrorTimeout), ok(2), fail(3, device.ErrorTimeout), fail(4, device.ErrorTimeout),
			},
			wantStatuses: []device.Status{
				device.StatusDegraded, device.StatusDegraded, device.StatusOnline, device.StatusDegraded, device.StatusDegraded,
			},
			want: device.Health{
				Device: measurement.DeviceSensor, Status: device.StatusDegraded, LastSeen: at(2),
				LastError: device.ErrorTimeout, LastErrorAt: at(4),
			},
		},
	}

	for name, tc := range tests {
		t.Run(name, func(t *testing.T) {
			h := device.NewHealth(measurement.DeviceSensor)
			var statuses []device.Status
			for _, p := range tc.polls {
				h = h.After(p)
				statuses = append(statuses, h.Status)
			}

			if diff := cmp.Diff(tc.wantStatuses, statuses); diff != "" {
				t.Fatalf("status after each Poll mismatch (-want +got):\n%s", diff)
			}
			if diff := cmp.Diff(tc.want, h, cmpopts.IgnoreUnexported(device.Health{})); diff != "" {
				t.Fatalf("health mismatch (-want +got):\n%s", diff)
			}
		})
	}
}
