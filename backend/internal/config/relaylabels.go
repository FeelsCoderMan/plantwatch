package config

import (
	"errors"
	"fmt"
	"strings"

	"github.com/FeelsCoderMan/plantwatch/backend/internal/registers"
)

// parseRelayLabels accepts one label per relay card Channel, separated by
// commas, Channel 1 first; each is trimmed and must not be empty.
func parseRelayLabels(s string) ([]string, error) {
	labels := strings.Split(s, ",")
	if !isOnePerChannel(labels) {
		return nil, fmt.Errorf("must name exactly %d Channels, separated by commas", registers.RelayChannels)
	}
	for i, l := range labels {
		labels[i] = strings.TrimSpace(l)
		if labels[i] == "" {
			return nil, errors.New("every Channel needs a label")
		}
	}
	return labels, nil
}

// isOnePerChannel reports whether there is one label per Channel.
func isOnePerChannel(labels []string) bool {
	return len(labels) == registers.RelayChannels
}
