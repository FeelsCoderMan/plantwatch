package simulator_test

import (
	"math"
	"math/rand/v2"
	"testing"

	"github.com/FeelsCoderMan/plantwatch/backend/internal/simulator"
)

func TestSensorModel_StaysInBandWithBoundedSteps(t *testing.T) {
	tests := map[string]struct {
		start simulator.SensorState
		seed  uint64
	}{
		"from mid range":    {start: simulator.SensorState{Temperature: 26.5, Humidity: 55}, seed: 1},
		"from lower bounds": {start: simulator.SensorState{Temperature: minTemp, Humidity: minHum}, seed: 2},
		"from upper bounds": {start: simulator.SensorState{Temperature: maxTemp, Humidity: maxHum}, seed: 3},
	}

	for name, tc := range tests {
		t.Run(name, func(t *testing.T) {
			model := simulator.NewSensorModel(rand.New(rand.NewPCG(tc.seed, tc.seed)), tc.start) //nolint:gosec // seeded on purpose for reproducible walks
			prev := tc.start

			for i := range steps {
				got := model.Step()

				if !inRange(got.Temperature, minTemp, maxTemp) {
					t.Fatalf("step %d: temperature %.3f outside [%v, %v]", i, got.Temperature, minTemp, maxTemp)
				}
				if !inRange(got.Humidity, minHum, maxHum) {
					t.Fatalf("step %d: humidity %.3f outside [%v, %v]", i, got.Humidity, minHum, maxHum)
				}
				if d := math.Abs(got.Temperature - prev.Temperature); d > maxTempStep+floatTolerance {
					t.Fatalf("step %d: temperature jumped %.3f (max %v)", i, d, maxTempStep)
				}
				if d := math.Abs(got.Humidity - prev.Humidity); d > maxHumStep+floatTolerance {
					t.Fatalf("step %d: humidity jumped %.3f (max %v)", i, d, maxHumStep)
				}
				prev = got
			}
		})
	}
}

// inRange reports whether v lies within [lo, hi].
func inRange(v, lo, hi float64) bool {
	return v >= lo && v <= hi
}
