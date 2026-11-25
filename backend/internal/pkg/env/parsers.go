package env

import (
	"errors"
	"fmt"
	"strconv"
	"time"
)

// Port parses a TCP port number.
func Port(s string) (int, error) {
	n, err := strconv.Atoi(s)
	if err != nil {
		return 0, errors.New("must be a number")
	}
	if !inPortRange(n) {
		return 0, fmt.Errorf("must be a port number between %d and %d", minPort, maxPort)
	}
	return n, nil
}

// PositiveDuration parses a duration greater than zero, such as 10s.
func PositiveDuration(s string) (time.Duration, error) {
	d, err := time.ParseDuration(s)
	if err != nil {
		return 0, errors.New("must be a duration such as 10s")
	}
	if !isPositive(d) {
		return 0, errors.New("must be greater than zero")
	}
	return d, nil
}

// Bool parses "true" or "false".
func Bool(s string) (bool, error) {
	switch s {
	case "true":
		return true, nil
	case "false":
		return false, nil
	default:
		return false, errors.New("must be true or false")
	}
}

// inPortRange reports whether n is a valid TCP port.
func inPortRange(n int) bool {
	return n >= minPort && n <= maxPort
}

// isPositive reports whether d is greater than zero.
func isPositive(d time.Duration) bool {
	return d > 0
}
