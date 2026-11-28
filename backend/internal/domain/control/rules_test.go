package control_test

import (
	"testing"

	"github.com/google/go-cmp/cmp"

	"github.com/FeelsCoderMan/plantwatch/backend/internal/domain/control"
)

var (
	fan1   = control.Fan{Channel: 1, Label: "Fan 1"}
	spare7 = control.Fan{Channel: 7, Label: "Spare 7"}
)

// applied is a rule driving fans with Mode mode and the Band lower–upper.
func applied(id string, mode control.Mode, lower, upper float64, fans ...control.Fan) control.Applied {
	return control.Applied{
		Rule:     control.Rule{ID: id, Fans: fans},
		Settings: control.Settings{Mode: mode, Band: control.Band{Lower: lower, Upper: upper}},
	}
}

func conflict(fan control.Fan, a, b control.Applied) control.Conflict {
	return control.Conflict{Fan: fan, Between: [2]control.RuleBand{
		{Rule: a.Rule.ID, Band: a.Settings.Band}, {Rule: b.Rule.ID, Band: b.Settings.Band},
	}}
}

// Two rules sharing a Channel conflict when some temperature makes one say
// on and the other off: one's upper threshold below the other's lower.
func TestConflicts(t *testing.T) {
	fan1Rule := applied("fan-1", control.ModeAuto, 27, 30, fan1, spare7)
	far := applied("booster", control.ModeAuto, 31, 34, spare7)
	farManual := applied("booster", control.ModeManual, 31, 34, spare7)
	farOnBoth := applied("booster", control.ModeAuto, 31, 34, fan1, spare7)
	overlapping := applied("booster", control.ModeAuto, 28, 32, spare7)
	touching := applied("booster", control.ModeAuto, 30, 33, spare7)
	below := applied("frost", control.ModeAuto, 20, 26.9, spare7)

	tests := map[string]struct {
		rules []control.Applied
		want  []control.Conflict
	}{
		"one rule never conflicts":               {rules: []control.Applied{fan1Rule}},
		"Bands far apart on different Channels":  {rules: []control.Applied{applied("fan-1", control.ModeAuto, 27, 30, fan1), far}},
		"overlapping Bands on a shared Channel":  {rules: []control.Applied{fan1Rule, overlapping}},
		"one's upper equal to the other's lower": {rules: []control.Applied{fan1Rule, touching}},
		"one's upper below the other's lower":    {rules: []control.Applied{fan1Rule, far}, want: []control.Conflict{conflict(spare7, fan1Rule, far)}},
		"the other way round":                    {rules: []control.Applied{fan1Rule, below}, want: []control.Conflict{conflict(spare7, fan1Rule, below)}},
		"whatever the Mode":                      {rules: []control.Applied{fan1Rule, farManual}, want: []control.Conflict{conflict(spare7, fan1Rule, farManual)}},
		"one conflict per shared Channel":        {rules: []control.Applied{fan1Rule, farOnBoth}, want: []control.Conflict{conflict(fan1, fan1Rule, farOnBoth), conflict(spare7, fan1Rule, farOnBoth)}},
		"only the conflicting pair of three":     {rules: []control.Applied{fan1Rule, overlapping, far}, want: []control.Conflict{conflict(spare7, fan1Rule, far)}},
	}

	for name, tc := range tests {
		t.Run(name, func(t *testing.T) {
			got := control.Conflicts(tc.rules)

			if diff := cmp.Diff(tc.want, got); diff != "" {
				t.Fatalf("conflicts mismatch (-want +got):\n%s", diff)
			}
		})
	}
}

// Every Auto rule on a Channel decides; any on → on, any off → off. The
// rule credited is the first in configured order that asked.
func TestDecideFan(t *testing.T) {
	fan1Rule := applied("fan-1", control.ModeAuto, 27, 30, spare7)
	booster := applied("booster", control.ModeAuto, 28, 32, spare7)
	manual := applied("fan-1", control.ModeManual, 27, 30, spare7)
	conflicting := applied("booster", control.ModeAuto, 31, 34, spare7)

	tests := map[string]struct {
		rules       []control.Applied
		temperature float64
		fresh       bool
		want        control.Decision
	}{
		"no rules leave it":                     {temperature: 40, fresh: true, want: control.Decision{Action: control.Leave}},
		"one Auto rule above its Band":          {rules: []control.Applied{fan1Rule}, temperature: 30.1, fresh: true, want: control.Decision{Action: control.TurnOn, Rule: "fan-1", Threshold: 30}},
		"a Manual rule never decides":           {rules: []control.Applied{manual}, temperature: 35, fresh: true, want: control.Decision{Action: control.Leave}},
		"a stale reading never decides":         {rules: []control.Applied{fan1Rule, booster}, temperature: 35, want: control.Decision{Action: control.Leave}},
		"one says on, the other leaves":         {rules: []control.Applied{fan1Rule, booster}, temperature: 31, fresh: true, want: control.Decision{Action: control.TurnOn, Rule: "fan-1", Threshold: 30}},
		"one says off, the other leaves":        {rules: []control.Applied{fan1Rule, booster}, temperature: 27.5, fresh: true, want: control.Decision{Action: control.TurnOff, Rule: "booster", Threshold: 28}},
		"both say on: the first is credited":    {rules: []control.Applied{fan1Rule, booster}, temperature: 33, fresh: true, want: control.Decision{Action: control.TurnOn, Rule: "fan-1", Threshold: 30}},
		"in the other order":                    {rules: []control.Applied{booster, fan1Rule}, temperature: 33, fresh: true, want: control.Decision{Action: control.TurnOn, Rule: "booster", Threshold: 32}},
		"inside both Bands leaves it":           {rules: []control.Applied{fan1Rule, booster}, temperature: 29, fresh: true, want: control.Decision{Action: control.Leave}},
		"on and off at once leaves it (unsafe)": {rules: []control.Applied{fan1Rule, conflicting}, temperature: 30.5, fresh: true, want: control.Decision{Action: control.Leave}},
	}

	for name, tc := range tests {
		t.Run(name, func(t *testing.T) {
			got := control.DecideFan(tc.rules, control.Reading{Temperature: tc.temperature, Fresh: tc.fresh})

			if diff := cmp.Diff(tc.want, got); diff != "" {
				t.Fatalf("decision mismatch (-want +got):\n%s", diff)
			}
		})
	}
}
