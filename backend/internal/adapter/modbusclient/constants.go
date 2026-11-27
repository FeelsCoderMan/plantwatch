package modbusclient

import (
	"errors"

	"github.com/FeelsCoderMan/plantwatch/backend/internal/pkg/logger"
)

// eventModbusClient tags the Modbus library's own messages, at debug.
const eventModbusClient logger.Event = "modbus_client"

// Failure classes a request's error is wrapped in, so classify can name it.
var (
	errConnect    = errors.New("connect")                       // couldn't open the connection
	errMalformed  = errors.New("malformed response")            // the answer decoded to the wrong shape
	errOutOfRange = errors.New("value outside specified range") // a reading the Device can't really have measured
)
