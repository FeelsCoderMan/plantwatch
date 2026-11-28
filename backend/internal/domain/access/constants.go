package access

// The Capability catalog (no fan-speed Capabilities: fans are on/off
// relay Channels). Part of the token and API contract: the identity service
// (identity/access/constants.py) holds the same list, plus read:users and
// write:users, which are its own.
const (
	ReadSensor       Capability = "read:sensor"        // Sensor Measurements and their history
	ReadRelay        Capability = "read:relay"         // relay states
	ReadThermocouple Capability = "read:thermocouple"  // thermocouple Measurements
	ReadEvents       Capability = "read:events"        // the event log
	ReadDeviceStatus Capability = "read:device_status" // each Device's status

	WriteRelay      Capability = "write:relay"      // switch relays
	WriteThresholds Capability = "write:thresholds" // change control thresholds
	WriteReset      Capability = "write:reset"      // reset a remote controller
)
