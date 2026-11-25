// Package auth is who may do what: the Capability catalog, the Roles that
// bundle Capabilities, password hashing, and session tokens. It knows nothing
// of HTTP; the API turns its answers into statuses and cookies.
package auth

import "slices"

// Capability is permission to see or do one specific thing.
type Capability string

// Role is a named set of Capabilities given together.
type Role string

// Capabilities returns everything r may do, in catalog order; nil for an
// unknown Role.
func (r Role) Capabilities() []Capability {
	return slices.Clone(roleCapabilities[r])
}

// roleCapabilities defines each Role once: a viewer reads everything; an
// operator reads and controls everything.
var roleCapabilities = map[Role][]Capability{
	RoleViewer:   readCapabilities,
	RoleOperator: slices.Concat(readCapabilities, writeCapabilities),
}
