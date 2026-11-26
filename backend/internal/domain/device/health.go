// Package device is the domain model of the plant's Devices: which Devices
// exist, their Device status and health after each Poll, how long to wait
// before the next Poll, the codes that say why a Poll or a switch failed, and
// the relay card's Channels. It does no I/O.
package device

import "time"

// Device names one of the plant's Devices.
type Device string

// Status is a Device status: how the Device is answering the backend.
type Status string

// ErrorCode names why a Poll failed. It is sent to clients, so it is a
// stable code, never error text.
type ErrorCode string

// PollOutcome is the result of one Poll: Err is empty when it succeeded.
// Cause is the full error behind Err, for the log only.
type PollOutcome struct {
	At    time.Time
	Took  time.Duration // how long the Poll took
	Err   ErrorCode
	Cause error
}

// Health is one Device's status, when it last answered, and its last error.
// LastError and LastErrorAt are kept after the Device recovers.
type Health struct {
	Device      Device
	Status      Status
	LastSeen    time.Time // zero until the first successful Poll
	LastError   ErrorCode // empty until the first failed Poll
	LastErrorAt time.Time

	failuresInARow int
	lastCause      error // the full error behind LastError, for the log only
}

// NewHealth is a Device's health before its first Poll: Unknown.
func NewHealth(d Device) Health {
	return Health{Device: d, Status: StatusUnknown}
}

// LastCause is the full error behind LastError, for the log only.
func (h Health) LastCause() error {
	return h.lastCause
}

// After returns h updated by one Poll's outcome: any success is Online; the
// first failure is Degraded; offlineAfterFailures in a row are Offline.
func (h Health) After(o PollOutcome) Health {
	if o.succeeded() {
		h.Status = StatusOnline
		h.LastSeen = o.At
		h.failuresInARow = 0
		return h
	}
	h.failuresInARow++
	h.LastError = o.Err
	h.LastErrorAt = o.At
	h.lastCause = o.Cause
	h.Status = statusAfterFailures(h.failuresInARow)
	return h
}

// succeeded reports whether the Poll answered.
func (o PollOutcome) succeeded() bool {
	return o.Err == ""
}

// statusAfterFailures is the status after n failed Polls in a row (n ≥ 1).
func statusAfterFailures(n int) Status {
	if n >= offlineAfterFailures {
		return StatusOffline
	}
	return StatusDegraded
}

// NextPollIn is how long to wait before the next Poll. A Device whose last
// Poll succeeded is Polled every interval. While Polls keep failing the wait
// starts at interval and doubles per failure up to maxRetryWait, jittered to
// between half and all of that so retries don't line up. random returns [0, 1).
func (h Health) NextPollIn(interval time.Duration, random func() float64) time.Duration {
	if h.failuresInARow == 0 {
		return interval
	}
	ceiling := retryCeiling(h.failuresInARow, interval)
	return ceiling/2 + time.Duration(random()*float64(ceiling/2))
}

// retryCeiling is interval doubled once per failure after the first, capped
// at maxRetryWait; doubling stops at the cap, so it never overflows.
func retryCeiling(failures int, interval time.Duration) time.Duration {
	ceiling := interval
	for range failures - 1 {
		if ceiling >= maxRetryWait {
			break
		}
		ceiling *= 2
	}
	return min(ceiling, maxRetryWait)
}
