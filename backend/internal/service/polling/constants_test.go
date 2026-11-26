package polling_test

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

// Fault delays: one well past requestTimeout, one well within it.
const (
	longDelay  = 5 * requestTimeout
	shortDelay = requestTimeout / 8
)

// statusWait is how long a test waits for a Poll to change a Device's status.
const statusWait = 2 * time.Second

// faultHold is how long a test keeps a Device faulted after it went Offline:
// several retries at the backoff the test's short interval gives.
const faultHold = 20 * pollInterval

// relayUnitID is the unit ID test relay cards answer to.
const relayUnitID uint8 = 2

// slowAnswer delays each response well within requestTimeout: slow, not failed.
const slowAnswer = requestTimeout * 5 / 8

// loopInterval is the shared loop's interval in its schedule tests: long
// enough that rounding the requested pauses to loopRounding is exact.
const loopInterval = time.Second

// loopRounding absorbs the moments a fake Poll takes from a requested pause.
const loopRounding = 10 * time.Millisecond

// commandHold is how long a test waits to see that a command did not run.
const commandHold = 50 * time.Millisecond
