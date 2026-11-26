package polling

import (
	"github.com/FeelsCoderMan/plantwatch/backend/internal/pkg/logger"
)

// Log events.
const (
	eventDevicePollFailed    logger.Event = "device_poll_failed"           // debug: one Poll failed; the connection is reopened next time
	eventMeasurementsDropped logger.Event = "measurements_dropped"         // the channel was full, so a batch was discarded
	eventDeviceStatusChanged logger.Event = "device_status_changed"        // a Device's status changed (one record per change)
	eventStatusPublishFailed logger.Event = "device_status_publish_failed" // a status change could not be sent to live subscribers
	eventRelayPublishFailed  logger.Event = "relay_states_publish_failed"  // relay states could not be sent to live subscribers
)
