package device_test

import "time"

const (
	simUnitID      uint8 = 1                     // unit ID the test Simulator answers to
	pollInterval         = 50 * time.Millisecond // fast polling keeps tests quick
	requestTimeout       = 40 * time.Millisecond // shorter than pollInterval, as config requires
)

// shutdownDeadline is how long Run may take to stop after cancel.
const shutdownDeadline = time.Second

// fullFor is how long the channel stays full: several poll intervals.
const fullFor = 5 * pollInterval

// unreachableHost is a non-routable address: connecting to it never succeeds
// or fails on its own, so only our timeout can end the attempt.
const unreachableHost = "10.255.255.1"

// unreachableDeadline is how soon Run must stop when cancelled mid-connect:
// a few request timeouts, far below the library's fixed 5 s connect timeout.
const unreachableDeadline = 4 * requestTimeout
