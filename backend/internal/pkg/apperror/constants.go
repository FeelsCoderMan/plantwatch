package apperror

// Kinds of failure.
const (
	KindInternal     Kind = iota // something broke on our side
	KindInvalid                  // the input is wrong; Problems say how
	KindNotFound                 // the thing asked for does not exist
	KindUnavailable              // a dependency could not be reached
	KindDeviceFailed             // a Device didn't carry out a command; the Problem says how
	KindConflict                 // the request conflicts with the current state; the Problem says how
)

// kindNames label each Kind in error text (logs only).
var kindNames = map[Kind]string{
	KindInternal:     "internal",
	KindInvalid:      "invalid",
	KindNotFound:     "not found",
	KindUnavailable:  "unavailable",
	KindDeviceFailed: "device failed",
	KindConflict:     "conflict",
}
