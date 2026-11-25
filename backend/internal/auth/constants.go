package auth

// The Capability catalog (one flat string each). Part of the token and API contract:
// Django's identity service mirrors this list exactly.
const (
	ReadSensor       Capability = "read:sensor"        // Sensor Measurements and their history
	ReadRelay        Capability = "read:relay"         // relay states
	ReadThermocouple Capability = "read:thermocouple"  // thermocouple Measurements
	ReadFanSpeed     Capability = "read:fan_speed"     // fan speed
	ReadEvents       Capability = "read:events"        // the event log
	ReadDeviceStatus Capability = "read:device_status" // each Device's status

	WriteRelay      Capability = "write:relay"      // switch relays
	WriteFanSpeed   Capability = "write:fan_speed"  // set the fan speed
	WriteThresholds Capability = "write:thresholds" // change control thresholds
	WriteReset      Capability = "write:reset"      // reset a remote controller
)

// The Core Roles.
const (
	RoleViewer   Role = "viewer"   // every read:* Capability
	RoleOperator Role = "operator" // every read:* and write:* Capability
)

// readCapabilities and writeCapabilities are the catalog, in order.
var (
	readCapabilities  = []Capability{ReadSensor, ReadRelay, ReadThermocouple, ReadFanSpeed, ReadEvents, ReadDeviceStatus}
	writeCapabilities = []Capability{WriteRelay, WriteFanSpeed, WriteThresholds, WriteReset}
)

// bcryptCost is the work factor for password hashes (bcrypt's default).
const bcryptCost = 10

// unknownUserSecretBytes is the length of the random secret behind the hash
// unknown users are checked against.
const unknownUserSecretBytes = 32
