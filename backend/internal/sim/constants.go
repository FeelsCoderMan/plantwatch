package sim

import (
	"time"

	"github.com/FeelsCoderMan/plantwatch/backend/internal/pkg/logger"
)

// Sensor walk bounds and step limits (18–35 °C, 30–80 % RH).
const (
	minTemperature     = 18.0 // °C
	maxTemperature     = 35.0 // °C
	minHumidity        = 30.0 // % RH
	maxHumidity        = 80.0 // % RH
	maxTemperatureStep = 0.2  // largest temperature change per tick, °C
	maxHumidityStep    = 0.5  // largest humidity change per tick, % RH
)

// Where the Sensor's walk starts: the middle of each range.
const (
	SensorStartTemperature = (minTemperature + maxTemperature) / 2 // 26.5 °C
	SensorStartHumidity    = (minHumidity + maxHumidity) / 2       // 55 % RH
)

// Modbus server limits for each simulated Device.
const (
	idleClientTimeout   = 30 * time.Second // a client idle this long is disconnected
	maxClients          = 5                // the backend plus the occasional mbpoll
	sensorRegisterCount = 2                // input registers 0 (temperature) and 1 (humidity)
)

// Log events.
const (
	eventModbusServer logger.Event = "modbus_server" // the Modbus library's own messages
)
