// Package registers is the Register map: which Modbus register holds which
// quantity for each Device, and how each quantity is scaled into a 16-bit
// register. The Simulator encodes with it and the backend decodes with it, so
// the two can never disagree.
package registers

import "math"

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
