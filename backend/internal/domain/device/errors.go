package device

import (
	"errors"
	"fmt"
)

// Why switching a Channel failed.
var (
	ErrNoSuchChannel    = errors.New("no such Channel")                          // outside 1..RelayChannels
	ErrRelayUnreachable = errors.New("the relay card didn't answer")             // no answer, too slow, or garbled
	ErrRelayRejected    = errors.New("the relay card refused the write")         // a Modbus exception
	ErrReadbackMismatch = errors.New("the relay card didn't take the new state") // read back as the old state
)

// SwitchErrorCode names why a switch failed, as the API and the Event log
// say it (part of the API contract).
func SwitchErrorCode(err error) ErrorCode {
	switch {
	case errors.Is(err, ErrRelayRejected):
		return codeRelayRejected
	case errors.Is(err, ErrReadbackMismatch):
		return codeReadbackMismatch
	default:
		return codeRelayUnreachable
	}
}

// PollError is why talking to a Device failed: the code clients see, and the
// full cause for the log. Field clients (adapter/modbusclient) classify every
// failure into one.
type PollError struct {
	Code  ErrorCode
	Cause error
}

func (e *PollError) Error() string {
	return fmt.Sprintf("%s: %v", e.Code, e.Cause)
}

func (e *PollError) Unwrap() error {
	return e.Cause
}

// CodeOf names why err failed a Poll: the code of the PollError it wraps, or
// ErrorConnectionFailed for anything unclassified (the connection broke).
func CodeOf(err error) ErrorCode {
	var pe *PollError
	if errors.As(err, &pe) {
		return pe.Code
	}
	return ErrorConnectionFailed
}

// SwitchFailure classifies why talking to the relay card failed during a
// switch: a refusal (a Modbus exception) is ErrRelayRejected, anything else
// ErrRelayUnreachable.
func SwitchFailure(err error) error {
	if CodeOf(err) == ErrorModbusException {
		return fmt.Errorf("%w: %w", ErrRelayRejected, err)
	}
	return fmt.Errorf("%w: %w", ErrRelayUnreachable, err)
}
