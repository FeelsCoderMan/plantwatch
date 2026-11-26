package device

// ByChannel is the value for relay card channel (1-based) in values, which
// hold one per Channel, Channel 1 first; ok is false when there is none.
func ByChannel[T any](values []T, channel int) (v T, ok bool) {
	i := channel - 1
	if i < 0 || i >= len(values) {
		return v, false
	}
	return values[i], true
}

// IsChannel reports whether channel is one of the relay card's Channels.
func IsChannel(channel int) bool {
	return channel >= 1 && channel <= RelayChannels
}
