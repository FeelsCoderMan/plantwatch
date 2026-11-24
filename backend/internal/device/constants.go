package device

import (
	"github.com/FeelsCoderMan/plantwatch/backend/internal/pkg/logger"
)

// Log events.
const (
	eventDevicePollFailed    logger.Event = "device_poll_failed"   // a Poll failed; the connection is reopened next time
	eventMeasurementsDropped logger.Event = "measurements_dropped" // the channel was full, so a batch was discarded
)
