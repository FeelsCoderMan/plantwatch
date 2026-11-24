package sim

import (
	"context"
	"math/rand/v2"
	"sync"
	"time"
)

// Sensor is the simulated Sensor Device: the current state the Modbus server
// answers from, safe for concurrent reads while the walk updates it.
type Sensor struct {
	mu    sync.RWMutex
	state SensorState
}

// NewSensor returns a Sensor holding start until Run advances it.
func NewSensor(start SensorState) *Sensor {
	return &Sensor{state: start}
}

// State returns the Sensor's current values.
func (s *Sensor) State() SensorState {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.state
}

// Run advances the Sensor's random walk every tick until ctx is cancelled.
func (s *Sensor) Run(ctx context.Context, rng *rand.Rand, tick time.Duration) {
	model := NewSensorModel(rng, s.State())
	ticker := time.NewTicker(tick)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			s.set(model.Step())
		}
	}
}

func (s *Sensor) set(state SensorState) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.state = state
}
