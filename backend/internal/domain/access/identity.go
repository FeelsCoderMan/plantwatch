package access

import (
	"errors"
	"slices"
	"time"
)

// Identity is who a session belongs to and what they may do, until ExpiresAt.
type Identity struct {
	Username     string
	Capabilities []Capability
	ExpiresAt    time.Time
}

// Can reports whether the Identity holds c.
func (i Identity) Can(c Capability) bool {
	return slices.Contains(i.Capabilities, c)
}

// ErrInvalidToken means a session token is missing, malformed, wrongly signed or expired.
var ErrInvalidToken = errors.New("invalid session token")
