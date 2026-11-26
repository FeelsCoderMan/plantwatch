package main

import (
	"time"

	"github.com/FeelsCoderMan/plantwatch/backend/internal/measurement"
	"github.com/FeelsCoderMan/plantwatch/backend/internal/pkg/logger"
)

// measurementBuffer is how many Poll batches may wait for the recorder before
// new ones are dropped (ADR 0007): about a minute at a 1 s poll interval.
const measurementBuffer = 64

// liveQueueSize is how many messages may wait for one live connection before
// it is dropped as too slow; it then reconnects and back-fills.
const liveQueueSize = 64

// polledDevices are the Devices the backend Polls, in the order
// GET /api/devices lists them.
var polledDevices = []measurement.Device{measurement.DeviceSensor, measurement.DeviceRelayCard}

// eventQueueSize is how many status Events may wait for the database before
// new ones are dropped with a warning (like ADR 0007's Measurements).
const eventQueueSize = 64

// The demo Users' usernames (their passwords come from the environment).
const (
	demoViewer   = "viewer"   // reads everything
	demoOperator = "operator" // reads and controls everything
)

// readHeaderTimeout bounds how long a client may take to send request headers (Slowloris guard).
const readHeaderTimeout = 5 * time.Second

// Log events.
const (
	eventServerStarted logger.Event = "http_server_started" // listening for requests
	eventServerStopped logger.Event = "http_server_stopped" // clean shutdown
	eventServerFailed  logger.Event = "http_server_failed"  // stopped with an error
)

// prometheusTimeout bounds each question asked of Prometheus (the console's
// poll success), like any request the console waits on.
const prometheusTimeout = 2 * time.Second
