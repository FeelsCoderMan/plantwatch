package tokens

import "time"

// The claims the identity service writes into every token (identity/config
// and identity/access constants), checked here.
const (
	// Issuer is who signs session tokens: the identity service.
	Issuer = "plantwatch-identity"
	// Audience is who a session token is for: this backend.
	Audience = "plantwatch-backend"
	// TokenTypeAccess marks an access token; a refresh token is never a session.
	TokenTypeAccess = "access"
)

// leeway tolerates a little clock difference between the identity service
// and this backend when checking a token's times.
const leeway = 30 * time.Second
