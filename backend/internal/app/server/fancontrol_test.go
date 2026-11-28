package server

import (
	"context"
	"errors"
	"testing"

	"github.com/google/go-cmp/cmp"

	"github.com/FeelsCoderMan/plantwatch/backend/internal/config"
	"github.com/FeelsCoderMan/plantwatch/backend/internal/domain/control"
)

var labels = []string{"Fan 1", "Heater", "Lighting", "Aux Power", "Pump", "Alarm", "Spare 7", "Spare 8"}

// At start-up the configured rules are grouped by id and given their saved
// settings; rules whose saved Bands conflict on a shared Channel stop it,
// naming every conflict (a config change can bring them together).
func TestLoadingFanControlRules(t *testing.T) {
	fan1 := control.Fan{Channel: 1, Label: "Fan 1"}
	spare7 := control.Fan{Channel: 7, Label: "Spare 7"}
	band := func(lower, upper float64) control.Settings {
		return control.Settings{Mode: control.ModeAuto, Band: control.Band{Lower: lower, Upper: upper}}
	}

	tests := map[string]struct {
		entries       []config.FanControlRule
		saved         map[string]control.Settings
		want          []control.Applied
		wantConflicts []conflictRecord
	}{
		"the default rule, never saved, starts from the defaults": {
			entries: []config.FanControlRule{{ID: "fan-1", Channel: 1}},
			want:    []control.Applied{{Rule: control.Rule{ID: "fan-1", Fans: []control.Fan{fan1}}, Settings: control.DefaultSettings}},
		},
		"entries with one id make one rule; overlapping Bands share a Channel": {
			entries: []config.FanControlRule{{ID: "fan-1", Channel: 1}, {ID: "fan-1", Channel: 7}, {ID: "booster", Channel: 7}},
			saved:   map[string]control.Settings{"fan-1": band(27, 30), "booster": band(28, 32)},
			want: []control.Applied{
				{Rule: control.Rule{ID: "fan-1", Fans: []control.Fan{fan1, spare7}}, Settings: band(27, 30)},
				{Rule: control.Rule{ID: "booster", Fans: []control.Fan{spare7}}, Settings: band(28, 32)},
			},
		},
		"saved Bands conflicting on a shared Channel stop start-up": {
			entries: []config.FanControlRule{{ID: "fan-1", Channel: 1}, {ID: "fan-1", Channel: 7}, {ID: "booster", Channel: 7}},
			saved:   map[string]control.Settings{"fan-1": band(27, 30), "booster": band(31, 34)},
			wantConflicts: []conflictRecord{{
				Channel: 7, Label: "Spare 7",
				Rules: []ruleBandRecord{{Rule: "fan-1", Lower: 27, Upper: 30}, {Rule: "booster", Lower: 31, Upper: 34}},
			}},
		},
	}

	for name, tc := range tests {
		t.Run(name, func(t *testing.T) {
			rules := rulesOf(config.Server{RelayLabels: labels, FanControlRules: tc.entries})

			got, err := loadRules(t.Context(), savedRules(tc.saved), rules)

			if diff := cmp.Diff(tc.wantConflicts, conflictsIn(t, err)); diff != "" {
				t.Fatalf("conflicts mismatch (-want +got):\n%s", diff)
			}
			if diff := cmp.Diff(tc.want, got); diff != "" {
				t.Fatalf("rules mismatch (-want +got):\n%s", diff)
			}
		})
	}
}

// savedRules is a settings store holding saved, by rule id.
type savedRules map[string]control.Settings

func (s savedRules) Load(_ context.Context, rule string, defaults control.Settings) (control.Saved, error) {
	settings, ok := s[rule]
	if !ok {
		return control.Saved{Settings: defaults}, nil
	}
	return control.Saved{Settings: settings, Version: 1}, nil
}

// conflictsIn returns the conflicts err reports, or nil if err is nil.
func conflictsIn(t *testing.T, err error) []conflictRecord {
	t.Helper()
	if err == nil {
		return nil
	}
	var conflict *rulesConflictError
	if !errors.As(err, &conflict) {
		t.Fatalf("want *rulesConflictError, got %T: %v", err, err)
	}
	return conflict.Conflicts
}
