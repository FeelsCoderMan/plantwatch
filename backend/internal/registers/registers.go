// Package registers is the Register map: which Modbus register holds which
// quantity for each Device, and how each quantity is scaled into a 16-bit
// register. The Simulator encodes with it and the backend decodes with it, so
// the two can never disagree.
package registers

import (
	"fmt"
	"math"
)

// EncodeTemperature scales °C into a register: tenths of a degree, as a signed
// 16-bit two's-complement value (−12.3 °C → 0xFF85).
func EncodeTemperature(celsius float64) uint16 {
	return uint16(int16(math.Round(celsius * tenths))) //nolint:gosec // reinterpreting the bits is two's-complement encoding
}

// DecodeTemperature is the inverse of EncodeTemperature.
func DecodeTemperature(register uint16) float64 {
	return float64(int16(register)) / tenths //nolint:gosec // reinterpreting the bits is two's-complement decoding
}

// EncodeHumidity scales % RH into a register: tenths of a percent, unsigned.
func EncodeHumidity(percent float64) uint16 {
	return uint16(math.Round(percent * tenths))
}

// DecodeHumidity is the inverse of EncodeHumidity.
func DecodeHumidity(register uint16) float64 {
	return float64(register) / tenths
}

// SensorValues are the Sensor's decoded quantities.
type SensorValues struct {
	Temperature float64 // °C
	Humidity    float64 // % RH
}

// DecodeSensor decodes the Sensor's input registers, read as one block
// starting at SensorTemperature.
func DecodeSensor(regs []uint16) (SensorValues, error) {
	if len(regs) != SensorRegisterCount {
		return SensorValues{}, fmt.Errorf("sensor: want %d registers, got %d", SensorRegisterCount, len(regs))
	}
	return SensorValues{
		Temperature: DecodeTemperature(regs[SensorTemperature]),
		Humidity:    DecodeHumidity(regs[SensorHumidity]),
	}, nil
}

// InSpecifiedRange reports whether every value lies within the Sensor's
// specified measuring range, edges included.
func (v SensorValues) InSpecifiedRange() bool {
	return within(v.Temperature, sensorMinTemperature, sensorMaxTemperature) &&
		within(v.Humidity, sensorMinHumidity, sensorMaxHumidity)
}

// within reports whether lo ≤ x ≤ hi.
func within(x, lo, hi float64) bool {
	return x >= lo && x <= hi
}
