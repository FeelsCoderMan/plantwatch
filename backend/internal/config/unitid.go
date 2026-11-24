package config

import (
	"errors"
	"fmt"
	"strconv"
)

// ParseUnitID accepts a Modbus unit ID that can address one Device: 1–247.
// 0 is broadcast and 248–255 are reserved.
func ParseUnitID(s string) (uint8, error) {
	n, err := strconv.Atoi(s)
	if err != nil {
		return 0, errors.New("must be a number")
	}
	if !isDeviceUnitID(n) {
		return 0, fmt.Errorf("must be a device unit ID between %d and %d", minUnitID, maxUnitID)
	}
	return uint8(n), nil //nolint:gosec // range-checked to 1-247 just above
}

// isDeviceUnitID reports whether n addresses a single Device.
func isDeviceUnitID(n int) bool {
	return n >= minUnitID && n <= maxUnitID
}
