// Package access is the domain model of who may do what: the Capability
// catalog and the Identity a session carries. Who holds which Capabilities is
// the identity service's (ADR 0011); this backend only checks them. It knows
// nothing of tokens or HTTP.
package access

// Capability is permission to see or do one specific thing.
type Capability string
