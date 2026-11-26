package simulator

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
	drive Drive
}

// NewSensor returns a Sensor holding start until Run advances it; its
// temperature walks until driven otherwise.
func NewSensor(start SensorState) *Sensor {
	return &Sensor{state: start, drive: Drive{Mode: DriveWalk}}
}

// Drive returns how the temperature is driven now.
func (s *Sensor) Drive() Drive {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.drive
}

// SetDrive changes how the temperature is driven; a hold applies at once.
func (s *Sensor) SetDrive(d Drive) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.drive = d
	if d.Mode == DriveHold {
		s.state.Temperature = d.Value
	}
}

// State returns the Sensor's current values.
func (s *Sensor) State() SensorState {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.state
}

// Run advances the Sensor every tick until ctx is cancelled: humidity walks,
// and temperature follows the drive.
func (s *Sensor) Run(ctx context.Context, rng *rand.Rand, tick time.Duration) {
	model := NewSensorModel(rng, s.State())
	ticker := time.NewTicker(tick)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			s.advance(model, tick.Seconds())
		}
	}
}

// advance moves the Sensor one tick; the walk continues from whatever
// temperature the drive left, so switching back to walk never jumps.
func (s *Sensor) advance(model *SensorModel, tickSeconds float64) {
	s.mu.Lock()
	defer s.mu.Unlock()
	model.state.Temperature = s.state.Temperature
	walked := model.Step()
	temperature, drive := s.drive.next(s.state.Temperature, walked.Temperature, tickSeconds)
	model.state.Temperature = temperature
	s.state, s.drive = SensorState{Temperature: temperature, Humidity: walked.Humidity}, drive
}
