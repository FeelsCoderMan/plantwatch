package registers_test

import (
	"testing"

	"github.com/google/go-cmp/cmp"

	"github.com/FeelsCoderMan/plantwatch/backend/internal/domain/registers"
)

func TestTemperatureEncoding(t *testing.T) {
	tests := map[string]struct {
		celsius  float64
		register uint16
	}{
		"zero":                  {celsius: 0, register: 0x0000},
		"positive":              {celsius: 26.5, register: 265},
		"negative":              {celsius: -12.3, register: 0xFF85},
		"lowest representable":  {celsius: -3276.8, register: 0x8000},
		"highest representable": {celsius: 3276.7, register: 0x7FFF},
		"minus one tenth":       {celsius: -0.1, register: 0xFFFF},
	}

	for name, tc := range tests {
		t.Run(name, func(t *testing.T) {
			if diff := cmp.Diff(tc.register, registers.EncodeTemperature(tc.celsius)); diff != "" {
				t.Fatalf("encode mismatch (-want +got):\n%s", diff)
			}
			if diff := cmp.Diff(tc.celsius, registers.DecodeTemperature(tc.register)); diff != "" {
				t.Fatalf("decode mismatch (-want +got):\n%s", diff)
			}
		})
	}
}

func TestHumidityEncoding(t *testing.T) {
	tests := map[string]struct {
		percent  float64
		register uint16
	}{
		"zero":            {percent: 0, register: 0},
		"mid range":       {percent: 55, register: 550},
		"one decimal":     {percent: 30.7, register: 307},
		"fully saturated": {percent: 100, register: 1000},
	}

	for name, tc := range tests {
		t.Run(name, func(t *testing.T) {
			if diff := cmp.Diff(tc.register, registers.EncodeHumidity(tc.percent)); diff != "" {
				t.Fatalf("encode mismatch (-want +got):\n%s", diff)
			}
			if diff := cmp.Diff(tc.percent, registers.DecodeHumidity(tc.register)); diff != "" {
				t.Fatalf("decode mismatch (-want +got):\n%s", diff)
			}
		})
	}
}
