package testtokens

import "github.com/FeelsCoderMan/plantwatch/backend/internal/domain/access"

// keyBits is the RSA key size the identity service uses.
const keyBits = 2048

// Reads is every read Capability (a viewer's), and Catalog the whole catalog
// (an operator's), in catalog order.
var (
	Reads = []access.Capability{
		access.ReadSensor, access.ReadRelay, access.ReadThermocouple,
		access.ReadFanSpeed, access.ReadEvents, access.ReadDeviceStatus,
	}
	Catalog = append(append([]access.Capability{}, Reads...),
		access.WriteRelay, access.WriteFanSpeed, access.WriteThresholds, access.WriteReset)
)
