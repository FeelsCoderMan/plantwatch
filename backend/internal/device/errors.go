package device

import (
	"context"
	"errors"
	"os"

	"github.com/simonvetter/modbus"
)

// Failure classes a Poll's error is wrapped in, so errorCode can name it.
var (
	errConnect    = errors.New("connect")                       // couldn't open the connection
	errMalformed  = errors.New("malformed response")            // the answer decoded to the wrong shape
	errOutOfRange = errors.New("value outside specified range") // a reading the Device can't really have measured
)

// errorCode names why a Poll failed, for clients (last_error).
func errorCode(err error) ErrorCode {
	switch {
	case errors.Is(err, errConnect):
		return ErrorConnectionFailed
	case errors.Is(err, errOutOfRange):
		return ErrorOutOfRange
	case isTimeout(err):
		return ErrorTimeout
	case isMalformed(err):
		return ErrorMalformedResponse
	case isModbusException(err):
		return ErrorModbusException
	default:
		return ErrorConnectionFailed // the connection broke mid-request (e.g. dropped)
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
