package httpapi

import (
	"errors"
	"fmt"
	"net/http"

	"github.com/gin-gonic/gin"

	"github.com/FeelsCoderMan/plantwatch/backend/internal/domain/access"
)

// SessionVerifier turns a session token into the Identity it carries.
type SessionVerifier interface {
	Verify(token string) (access.Identity, error)
}

// Access guards routes by Capability, reading the session cookie.
type Access struct {
	verifier SessionVerifier
}

// NewAccess returns an Access verifying sessions with verifier.
func NewAccess(verifier SessionVerifier) Access {
	return Access{verifier: verifier}
}

// Require lets a request through only with a valid session holding every
// one of caps: no valid session is a bare 401, a missing Capability a bare
// 403. The Identity is attached for the handler (identityOf).
func (a Access) Require(caps ...access.Capability) gin.HandlerFunc {
	return func(c *gin.Context) {
		id, err := a.identify(c)
		if err != nil {
			abort(c, http.StatusUnauthorized, err)
			return
		}
		if missing, ok := firstMissing(id, caps); ok {
			abort(c, http.StatusForbidden, errors.New("missing capability "+string(missing)))
			return
		}
		c.Set(identityKey, id)
		c.Next()
	}
}

// identify verifies the request's session cookie.
func (a Access) identify(c *gin.Context) (access.Identity, error) {
	token, err := c.Cookie(SessionCookie)
	if err != nil {
		return access.Identity{}, fmt.Errorf("%w: %w", access.ErrInvalidToken, err) // e.g. http.ErrNoCookie, for the log
	}
	return a.verifier.Verify(token)
}

// identityOf is the Identity Require attached to the request.
func identityOf(c *gin.Context) access.Identity {
	id, _ := c.Get(identityKey)
	identity, _ := id.(access.Identity)
	return identity
}

// firstMissing returns the first of caps id doesn't hold, if any.
func firstMissing(id access.Identity, caps []access.Capability) (access.Capability, bool) {
	for _, c := range caps {
		if !id.Can(c) {
			return c, true
		}
	}
	return "", false
}
