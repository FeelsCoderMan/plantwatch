package metrics

// namespace prefixes every metric this platform exposes.
const namespace = "plantwatch"

// outcomeOK is a successful Poll's outcome label (a failure's is its error code).
const outcomeOK = "ok"

// Label names (bounded values only: Devices, Quantities, Channels,
// outcomes, methods, route templates, statuses).
const (
	labelDevice   = "device"
	labelOutcome  = "outcome"
	labelStatus   = "status"
	labelQuantity = "quantity"
	labelChannel  = "channel"
	labelLabel    = "label"
	labelOn       = "on"
	labelRule     = "rule"
	labelMethod   = "method"
	labelRoute    = "route"
)
