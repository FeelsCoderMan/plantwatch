package main

import (
	"github.com/FeelsCoderMan/plantwatch/backend/internal/pkg/logger"
)

// sensorDeviceName labels the Sensor in log records.
const sensorDeviceName = "sensor"

// Log events.
const (
	eventSimulatorStarted logger.Event = "simulator_started" // every Device is listening
	eventSimulatorStopped logger.Event = "simulator_stopped" // clean shutdown
	eventSimulatorFailed  logger.Event = "simulator_failed"  // stopped with an error
)
