package journal

import (
	"time"

	"github.com/FeelsCoderMan/plantwatch/backend/internal/pkg/logger"
)

// drainTimeout bounds each write made after shutdown has begun.
const drainTimeout = 5 * time.Second

// Log events.
const (
	eventRecorded           logger.Event = "event_recorded"             // an Event was stored (its type, Actor, Device and details)
	eventRecordFailed       logger.Event = "event_record_failed"        // an Event could not be stored
	eventPublishFailed      logger.Event = "event_publish_failed"       // a stored Event could not be pushed live
	eventStatusEventDropped logger.Event = "event_status_event_dropped" // the queue was full, so a status Event was dropped
)
