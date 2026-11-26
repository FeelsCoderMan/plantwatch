package ingest

import (
	"time"

	"github.com/FeelsCoderMan/plantwatch/backend/internal/pkg/logger"
)

// drainTimeout bounds each write made after shutdown has begun.
const drainTimeout = 5 * time.Second

// Log events.
const (
	eventRecordFailed  logger.Event = "measurements_record_failed"  // a batch could not be stored
	eventPublishFailed logger.Event = "measurements_publish_failed" // a batch could not be sent to live subscribers
)
