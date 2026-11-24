package api

import (
	"time"

	"github.com/FeelsCoderMan/plantwatch/backend/internal/pkg/logger"
)

// readinessPingTimeout bounds how long /readyz waits for the database.
const readinessPingTimeout = 2 * time.Second

// eventHTTPRequest names the single log record written per HTTP request.
const eventHTTPRequest logger.Event = "http_request"
