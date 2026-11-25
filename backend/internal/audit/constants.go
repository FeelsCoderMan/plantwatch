package audit

import (
	"time"

	"github.com/FeelsCoderMan/plantwatch/backend/internal/pkg/logger"
)

// Event types (part of the API contract: never rename or reuse one).
const (
	RelaySwitched       Type = "relay_switched"        // a Channel was switched and the card confirmed it
	RelaySwitchFailed   Type = "relay_switch_failed"   // switching a Channel failed
	DeviceStatusChanged Type = "device_status_changed" // a Device's status changed
)

// ActorSystem is the Actor of Events the platform causes itself.
const ActorSystem = "system"

// drainTimeout bounds each write made after shutdown has begun.
const drainTimeout = 5 * time.Second

// Log events.
const (
	eventRecordFailed       logger.Event = "event_record_failed"        // an Event could not be stored
	eventPublishFailed      logger.Event = "event_publish_failed"       // a stored Event could not be pushed live
	eventStatusEventDropped logger.Event = "event_status_event_dropped" // the queue was full, so a status Event was dropped
)
