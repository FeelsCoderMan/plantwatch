package ingest_test

import (
	"time"

	"github.com/FeelsCoderMan/plantwatch/backend/internal/measurement"
)

// runDeadline is how long Run may take to return once its channel is closed.
const runDeadline = 2 * time.Second

// Distinct example batches, one Measurement each.
var (
	batchA = []measurement.Measurement{{Device: measurement.DeviceSensor, Quantity: measurement.QuantityTemperature, Value: 21.0}}
	batchB = []measurement.Measurement{{Device: measurement.DeviceSensor, Quantity: measurement.QuantityTemperature, Value: 22.0}}
	batchC = []measurement.Measurement{{Device: measurement.DeviceSensor, Quantity: measurement.QuantityTemperature, Value: 23.0}}
)
