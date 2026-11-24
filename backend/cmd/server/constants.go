package main

import (
	"time"

	"github.com/FeelsCoderMan/plantwatch/backend/internal/pkg/logger"
)

// measurementBuffer is how many Poll batches may wait for the recorder before
// new ones are dropped (ADR 0007): about a minute at a 1 s poll interval.
const measurementBuffer = 64

// readHeaderTimeout bounds how long a client may take to send request headers (Slowloris guard).
const readHeaderTimeout = 5 * time.Second

// Log events.
const (
	eventServerStarted logger.Event = "http_server_started" // listening for requests
	eventServerStopped logger.Event = "http_server_stopped" // clean shutdown
	eventServerFailed  logger.Event = "http_server_failed"  // stopped with an error
)
