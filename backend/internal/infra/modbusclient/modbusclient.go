// Package modbusclient is the infra wrapper around Modbus TCP: one client per
// Device, each keeping a long-lived connection, speaking in the plant's terms
// (Sensor values, relay Channels) and classifying every failure into a
// device.PollError.
package modbusclient

import (
	"context"
	"fmt"
	"time"

	"github.com/FeelsCoderMan/plantwatch/backend/internal/domain/device"
	"github.com/FeelsCoderMan/plantwatch/backend/internal/domain/registers"
)

// Endpoint is where a Device listens, the unit ID it answers to, and how long
// one request may take.
type Endpoint struct {
	Host    string
	Port    int
	UnitID  uint8
	Timeout time.Duration
}

// Sensor reads the temperature/humidity Sensor.
type Sensor struct {
	conn *connection
}

// NewSensor returns a client for the Sensor at endpoint; it connects on first use.
func NewSensor(endpoint Endpoint) *Sensor {
	return &Sensor{conn: newConnection(endpoint)}
}

// ReadSensor reads and decodes the Sensor's register block. A value outside
// the Sensor's specified range is a failure (out_of_range).
func (s *Sensor) ReadSensor(ctx context.Context) (device.SensorReading, error) {
	values, err := s.read(ctx)
	return values, classified(err)
}

func (s *Sensor) read(ctx context.Context) (device.SensorReading, error) {
	regs, err := s.conn.readInputRegisters(ctx, registers.SensorTemperature, registers.SensorRegisterCount)
	if err != nil {
		return device.SensorReading{}, err
	}
	values, err := registers.DecodeSensor(regs)
	if err != nil {
		return device.SensorReading{}, fmt.Errorf("%w: %w", errMalformed, err)
	}
	if !values.InSpecifiedRange() {
		return device.SensorReading{}, fmt.Errorf("%w: %+v", errOutOfRange, values)
	}
	return values, nil
}

// Close closes the connection, if one is open.
func (s *Sensor) Close() {
	s.conn.close()
}

// RelayCard reads and switches the relay card's Channels.
type RelayCard struct {
	conn *connection
}

// NewRelayCard returns a client for the relay card at endpoint; it connects on first use.
func NewRelayCard(endpoint Endpoint) *RelayCard {
	return &RelayCard{conn: newConnection(endpoint)}
}

// ReadRelays reads every Channel's state, Channel 1 first.
func (r *RelayCard) ReadRelays(ctx context.Context) ([]bool, error) {
	states, err := r.conn.readCoils(ctx, registers.RelayFirstCoil, device.RelayChannels)
	return states, classified(err)
}

// WriteRelay sets channel (1..device.RelayChannels) on or off.
func (r *RelayCard) WriteRelay(ctx context.Context, channel int, on bool) error {
	if !device.IsChannel(channel) {
		return device.ErrNoSuchChannel
	}
	return classified(r.conn.writeCoil(ctx, coilOf(channel), on))
}

// Close closes the connection, if one is open.
func (r *RelayCard) Close() {
	r.conn.close()
}

// coilOf is channel's coil; channel is known to be one of the card's.
func coilOf(channel int) uint16 {
	return registers.RelayFirstCoil + uint16(channel-1) //nolint:gosec // channel is checked by device.IsChannel
}
