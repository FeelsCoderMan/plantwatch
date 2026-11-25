package config

import (
	"fmt"
	"strconv"

	"github.com/FeelsCoderMan/plantwatch/backend/internal/registers"
)

// parseChannel accepts a relay card Channel number, 1 to RelayChannels.
func parseChannel(s string) (int, error) {
	n, err := strconv.Atoi(s)
	if err != nil || !isChannel(n) {
		return 0, fmt.Errorf("must be a relay card Channel, 1 to %d", registers.RelayChannels)
	}
	return n, nil
}

func isChannel(n int) bool {
	return n >= 1 && n <= registers.RelayChannels
}
