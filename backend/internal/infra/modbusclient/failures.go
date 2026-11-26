package modbusclient

import (
	"context"
	"errors"
	"os"

	"github.com/simonvetter/modbus"

	"github.com/FeelsCoderMan/plantwatch/backend/internal/domain/device"
)

// classified wraps a failed request's err in a device.PollError naming why
// it failed (nil stays nil).
func classified(err error) error {
	if err == nil {
		return nil
	}
	return &device.PollError{Code: errorCode(err), Cause: err}
}

// errorCode names why a request failed, for clients (last_error).
func errorCode(err error) device.ErrorCode {
	switch {
	case errors.Is(err, errConnect):
		return device.ErrorConnectionFailed
	case errors.Is(err, errOutOfRange):
		return device.ErrorOutOfRange
	case isTimeout(err):
		return device.ErrorTimeout
	case isMalformed(err):
		return device.ErrorMalformedResponse
	case isModbusException(err):
		return device.ErrorModbusException
	default:
		return device.ErrorConnectionFailed // the connection broke mid-request (e.g. dropped)
	}
}

// isTimeout reports whether no answer came within the request timeout.
func isTimeout(err error) bool {
	return errors.Is(err, modbus.ErrRequestTimedOut) || errors.Is(err, os.ErrDeadlineExceeded) ||
		errors.Is(err, context.DeadlineExceeded)
}

// isMalformed reports whether the answer wasn't a valid Modbus response.
func isMalformed(err error) bool {
	return errors.Is(err, errMalformed) || errors.Is(err, modbus.ErrProtocolError) ||
		errors.Is(err, modbus.ErrBadTransactionId) || errors.Is(err, modbus.ErrUnknownProtocolId)
}

// isModbusException reports whether the Device answered with an exception.
func isModbusException(err error) bool {
	for _, e := range modbusExceptions {
		if errors.Is(err, e) {
			return true
		}
	}
	return false
}

// modbusExceptions are the library's errors for each exception reply.
var modbusExceptions = []error{
	modbus.ErrIllegalFunction, modbus.ErrIllegalDataAddress, modbus.ErrIllegalDataValue,
	modbus.ErrServerDeviceFailure, modbus.ErrAcknowledge, modbus.ErrServerDeviceBusy,
	modbus.ErrMemoryParityError, modbus.ErrGWPathUnavailable, modbus.ErrGWTargetFailedToRespond,
}
