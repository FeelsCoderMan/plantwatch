package repository

// Table names, one per repository.
const (
	// measurementsTable holds one row per Measurement.
	measurementsTable = "measurements"
	// eventsTable holds the Event log.
	eventsTable = "events"
	// fanControlsTable holds Fan control's saved settings, one row per rule.
	fanControlsTable = "fan_controls"
)

// Column names of eventsTable, for GORM's query builder.
const (
	columnID = "id" // the Event's row ID, a tiebreak for equal times
	columnAt = "at" // when the Event happened
)

// Column names of measurementsTable, for GORM's query builder.
const (
	columnDevice     = "device"      // which Device took the Measurement
	columnQuantity   = "quantity"    // what was measured (temperature, humidity)
	columnMeasuredAt = "measured_at" // when the Poll that took it completed
)
