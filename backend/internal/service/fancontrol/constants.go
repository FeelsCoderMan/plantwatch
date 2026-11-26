package fancontrol

import (
	"time"

	"github.com/FeelsCoderMan/plantwatch/backend/internal/pkg/logger"
)

// retryAfter is how long Fan control waits after a failed switch before it
// tries again, so a stuck relay card can't add an Event every Poll.
const retryAfter = 10 * time.Second

// actTimeout bounds what Fan control does for the plant once it has
// decided (a switch and its Event, or recording a change), however long the
// caller who triggered it waits.
const actTimeout = 5 * time.Second

// Log events.
const (
	eventRecordFailed  logger.Event = "fan_control_record_failed"  // a control.Fan control Event could not be recorded
	eventPublishFailed logger.Event = "fan_control_publish_failed" // a settings change could not be pushed live
)
