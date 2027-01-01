package control_test

import (
	"testing"

	"github.com/google/go-cmp/cmp"

	"github.com/FeelsCoderMan/plantwatch/backend/internal/domain/control"
)

// defaultBand: on above 30 °C, off below 27 °C, strict. A literal, not
// control.DefaultSettings, so the tests can disagree with the code.
var defaultBand = control.Band{Lower: 27, Upper: 30}

func TestDecide(t *testing.T) {
	tests := map[string]struct {
		temperature float64
		fresh       bool
		want        control.Action
	}{
		"above the upper threshold turns the fan on":     {temperature: 30.1, fresh: true, want: control.TurnOn},
		"exactly on the upper threshold changes nothing": {temperature: 30, fresh: true, want: control.Leave},
		"inside the Band changes nothing":                {temperature: 28.5, fresh: true, want: control.Leave},
		"exactly on the lower threshold changes nothing": {temperature: 27, fresh: true, want: control.Leave},
		"below the lower threshold turns the fan off":    {temperature: 26.9, fresh: true, want: control.TurnOff},
		"far above, but not fresh, changes nothing":      {temperature: 35, fresh: false, want: control.Leave},
		"far below, but not fresh, changes nothing":      {temperature: 18, fresh: false, want: control.Leave},
	}

	for name, tc := range tests {
		t.Run(name, func(t *testing.T) {
			got := control.Decide(defaultBand, control.Reading{Temperature: tc.temperature, Fresh: tc.fresh})

			if diff := cmp.Diff(tc.want, got); diff != "" {
				t.Fatalf("action mismatch (-want +got):\n%s", diff)
			}
		})
	}
}

// A sweep across the Band, up then down, as `make sweep` does: applying
// each decision to the fan gives exactly one switch on and one switch off.
func TestSweepSwitchesOnceEachWay(t *testing.T) {
	var sweep []float64
	for t10 := 250; t10 <= 320; t10++ { // 25.0 → 32.0 °C in 0.1 °C steps
		sweep = append(sweep, float64(t10)/10)
	}
	for t10 := 320; t10 >= 250; t10-- { // and back
		sweep = append(sweep, float64(t10)/10)
	}

	on := false
	var switches []string
	for _, temp := range sweep {
		switch control.Decide(defaultBand, control.Reading{Temperature: temp, Fresh: true}) {
		case control.TurnOn:
			if !on {
				on = true
				switches = append(switches, "on")
			}
		case control.TurnOff:
			if on {
				on = false
				switches = append(switches, "off")
			}
		case control.Leave:
		}
	}

	if diff := cmp.Diff([]string{"on", "off"}, switches); diff != "" {
		t.Fatalf("switches mismatch (-want +got):\n%s", diff)
	}
}
