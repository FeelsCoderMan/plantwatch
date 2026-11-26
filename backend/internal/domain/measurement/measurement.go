// Package measurement is the domain model of what Devices report: which
// Device, which Quantity, the value, and when it was measured. It has no
// storage or transport concerns.
package measurement

import (
	"time"

	"github.com/FeelsCoderMan/plantwatch/backend/internal/domain/device"
)

// Quantity names what a Measurement measures.
type Quantity string

// Measurement is one timestamped value of one Quantity reported by one Device.
type Measurement struct {
	Device     device.Device
	Quantity   Quantity
	Value      float64
	MeasuredAt time.Time
}

// HistoryQuery selects Measurements in the window [From, To). An empty Device
// or Quantity matches every Device or Quantity.
type HistoryQuery struct {
	Device   device.Device
	Quantity Quantity
	From     time.Time
	To       time.Time
}

// Unit is the unit q is measured in, or "" for an unknown Quantity.
func (q Quantity) Unit() string {
	return units[q]
}

// units declares each Quantity's unit once.
var units = map[Quantity]string{
	QuantityTemperature: "°C",
	QuantityHumidity:    "%",
}
