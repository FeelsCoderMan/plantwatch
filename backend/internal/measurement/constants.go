package measurement

// Devices.
const (
	DeviceSensor    Device = "sensor"     // the temperature/humidity Sensor
	DeviceRelayCard Device = "relay_card" // the 8-Channel Relay card
)

// Quantities.
const (
	QuantityTemperature Quantity = "temperature" // °C
	QuantityHumidity    Quantity = "humidity"    // % RH
)
