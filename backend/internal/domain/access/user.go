package access

import (
	"errors"
	"slices"
	"time"
)

// User is a person who signs in, as stored: never the password itself.
type User struct {
	Username     string
	PasswordHash string // a one-way hash (infra/password)
	Role         Role
}

// DemoUser is a seeded User as configured: the plain password comes from the
// environment and is hashed before it is stored.
type DemoUser struct {
	Username string
	Password string
	Role     Role
}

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
