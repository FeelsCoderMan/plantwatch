package main

import (
	"time"

	"github.com/FeelsCoderMan/plantwatch/backend/internal/pkg/logger"
)

// readHeaderTimeout bounds how long a client may take to send request headers (Slowloris guard).
const readHeaderTimeout = 5 * time.Second

// Log events.
const (
	eventServerStarted logger.Event = "http_server_started" // listening for requests
	eventServerStopped logger.Event = "http_server_stopped" // clean shutdown
	eventServerFailed  logger.Event = "http_server_failed"  // stopped with an error
)
