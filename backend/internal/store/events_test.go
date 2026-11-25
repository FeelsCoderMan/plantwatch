package store_test

import (
	"context"
	"encoding/json"
	"testing"
	"time"

	"github.com/google/go-cmp/cmp"
	"github.com/google/go-cmp/cmp/cmpopts"

	"github.com/FeelsCoderMan/plantwatch/backend/internal/audit"
	"github.com/FeelsCoderMan/plantwatch/backend/internal/measurement"
	"github.com/FeelsCoderMan/plantwatch/backend/internal/store"
)

func TestEvents(t *testing.T) {
	at := func(s int) time.Time { return t0.Add(time.Duration(s) * time.Second) }
	switched := func(s int, channel int) audit.Event {
		return audit.Event{
			At: at(s), Type: audit.RelaySwitched, Actor: "operator", Device: measurement.DeviceRelayCard,
			Details: json.RawMessage(`{"channel":` + itoa(channel) + `,"label":"Fan 1","on":true}`),
		}
	}

	tests := map[string]struct {
		appended []audit.Event
		limit    int
		want     []audit.Event
	}{
		"nothing recorded yet": {
			limit: 50,
			want:  []audit.Event{},
		},
		"the newest first, as many as asked for": {
			appended: []audit.Event{switched(1, 1), switched(3, 3), switched(2, 2)},
			limit:    2,
			want:     []audit.Event{switched(3, 3), switched(2, 2)},
		},
		"fewer recorded than asked for": {
			appended: []audit.Event{switched(1, 1)},
			limit:    50,
			want:     []audit.Event{switched(1, 1)},
		},
		"details of another shape round-trip": {
			appended: []audit.Event{{
				At: at(5), Type: audit.DeviceStatusChanged, Actor: audit.ActorSystem, Device: measurement.DeviceSensor,
				Details: json.RawMessage(`{"from":"online","to":"degraded","last_error":"timeout"}`),
			}},
			limit: 50,
			want: []audit.Event{{
				At: at(5), Type: audit.DeviceStatusChanged, Actor: audit.ActorSystem, Device: measurement.DeviceSensor,
				Details: json.RawMessage(`{"from":"online","to":"degraded","last_error":"timeout"}`),
			}},
		},
	}

	db := connect(t)
	for name, tc := range tests {
		t.Run(name, func(t *testing.T) {
			ctx := context.Background()
			emptyDatabase(t, db)
			events := store.NewEvents(db)
			for _, e := range tc.appended {
				if _, err := events.Append(ctx, e); err != nil {
					t.Fatalf("append: %v", err)
				}
			}

			got, err := events.Recent(ctx, tc.limit)
			if err != nil {
				t.Fatalf("recent: %v", err)
			}

			if diff := cmp.Diff(tc.want, got, equalTimes, cmpopts.IgnoreFields(audit.Event{}, "ID"), sameJSON); diff != "" {
				t.Fatalf("events mismatch (-want +got):\n%s", diff)
			}
		})
	}
}

// sameJSON compares JSON documents by content, not formatting (jsonb
// normalises spacing and key order).
var sameJSON = cmp.Comparer(func(a, b json.RawMessage) bool {
	var x, y any
	return json.Unmarshal(a, &x) == nil && json.Unmarshal(b, &y) == nil && cmp.Equal(x, y)
})

func itoa(n int) string {
	b, _ := json.Marshal(n)
	return string(b)
}
