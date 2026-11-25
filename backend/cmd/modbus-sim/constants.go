package main

import (
	"time"

	"github.com/FeelsCoderMan/plantwatch/backend/internal/pkg/logger"
)

// Device names in log records and the admin API.
const (
	sensorDeviceName = "sensor"     // the temperature/humidity Sensor
	relayDeviceName  = "relay_card" // the 8-Channel relay card
)

// The Modbus server listens only on loopback, at its Device's public port
// plus internalPortOffset; the fault proxy owns the public port (ADR 0008).
const (
	loopback           = "127.0.0.1"
	internalPortOffset = 10000 // 5020 → 15020
)

// Admin API HTTP server limits.
const (
	readHeaderTimeout    = 5 * time.Second // Slowloris guard
	adminShutdownTimeout = 5 * time.Second // in-flight admin requests get this long at shutdown
)

// Log events.
const (
	eventSimulatorStarted logger.Event = "simulator_started" // every Device is listening
	eventSimulatorStopped logger.Event = "simulator_stopped" // clean shutdown
	eventSimulatorFailed  logger.Event = "simulator_failed"  // stopped with an error
)
