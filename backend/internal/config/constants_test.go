package config_test

import (
	"time"

	"github.com/FeelsCoderMan/plantwatch/backend/internal/config"
)

// wantModbus is the server's Modbus section for validVars.
var wantModbus = config.Modbus{
	SimHost:        "modbus-sim",
	Sensor:         config.ModbusDevice{Port: 5020, UnitID: 1},
	RelayCard:      config.ModbusDevice{Port: 5021, UnitID: 2},
	PollInterval:   time.Second,
	RequestTimeout: 500 * time.Millisecond,
}

// composeMarker starts the comment line above a variable read only by docker-compose.yml.
const composeMarker = "# COMPOSE:"

// identityMarker starts the comment line above a variable read only by the identity service.
const identityMarker = "# IDENTITY:"
