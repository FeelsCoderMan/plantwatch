package api

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"time"

	"github.com/gin-gonic/gin"

	"github.com/FeelsCoderMan/plantwatch/backend/internal/auth"
	"github.com/FeelsCoderMan/plantwatch/backend/internal/pkg/apperror"
)

// UserFinder finds a User by username; found is false when there is none.
type UserFinder interface {
	Find(ctx context.Context, username string) (user auth.User, found bool, err error)
}

// SessionIssuer signs a session token for a User holding caps.
type SessionIssuer interface {
	Issue(username string, caps []auth.Capability) (string, auth.Identity, error)
}

// CookieSettings are the session cookie's per-environment attributes.
type CookieSettings struct {
	Secure bool // only over HTTPS
}

type authHandlers struct {
	users   UserFinder
	issuer  SessionIssuer
	cookies CookieSettings
	access  Access
}

// NewAuth returns sign-in, sign-out and "who am I" (ADR 0009: the session
// lives in an HttpOnly cookie).
func NewAuth(users UserFinder, issuer SessionIssuer, cookies CookieSettings, access Access) HandlerGroup {
	auth.PrepareUnknownUserCheck() // so the first unknown sign-in isn't slower than the rest
	return authHandlers{users: users, issuer: issuer, cookies: cookies, access: access}
}

// RegisterHandler mounts /api/auth/login and /logout (public) and /me (any
// valid session).
func (a authHandlers) RegisterHandler(r gin.IRouter) {
	g := r.Group("/api/auth")
	g.POST("/login", a.login)
	g.POST("/logout", a.logout)
	g.GET("/me", a.access.Require(), a.me)
}

// login checks the password and starts a session. A wrong password and an
// unknown username get the same bare 401, after the same bcrypt work, so the
// answer never says whether a username exists.
func (a authHandlers) login(c *gin.Context) {
	creds, err := parseCredentials(c)
	if err != nil {
		respondErr(c, err)
		return
	}
	user, found, err := a.users.Find(c.Request.Context(), creds.Username)
	if err != nil {
		respondErr(c, err)
		return
	}
	if !passwordAccepted(user, found, creds.Password) {
		respond(c, http.StatusUnauthorized, nil, errors.New("sign-in refused"))
		return
	}
	token, id, err := a.issuer.Issue(user.Username, user.Role.Capabilities())
	if err != nil {
		respondErr(c, err)
		return
	}
	a.setSession(c, token, time.Until(id.ExpiresAt))
	respond(c, http.StatusOK, toSessionResponse(id), nil)
}

// logout ends the session by clearing its cookie. The token itself stays
// valid until it expires (no revocation yet).
func (a authHandlers) logout(c *gin.Context) {
	a.setSession(c, "", -time.Second)
	respond(c, http.StatusNoContent, nil, nil)
}

// me says who is signed in, with what Capabilities, until when.
func (a authHandlers) me(c *gin.Context) {
	respond(c, http.StatusOK, toSessionResponse(identityOf(c)), nil)
}

// setSession sets (or, with maxAge < 0, clears) the session cookie.
func (a authHandlers) setSession(c *gin.Context, token string, maxAge time.Duration) {
	c.SetSameSite(http.SameSiteStrictMode)
	c.SetCookie(SessionCookie, token, int(maxAge.Round(time.Second).Seconds()), sessionCookiePath, "", a.cookies.Secure, true)
}

// credentials is a sign-in request body.
type credentials struct {
	Username string `json:"username"`
	Password string `json:"password"`
}

// parseCredentials reads the body; a missing field, a body that isn't JSON,
// or one larger than maxCredentialsBytes is invalid input.
func parseCredentials(c *gin.Context) (credentials, error) {
	var creds credentials
	body := http.MaxBytesReader(c.Writer, c.Request.Body, maxCredentialsBytes) // a larger body isn't read
	if err := json.NewDecoder(body).Decode(&creds); err != nil {
		return credentials{}, apperror.InvalidIf(&apperror.Problem{Code: codeInvalidJSON})
	}
	if err := apperror.InvalidIf(requiredField("username", creds.Username), requiredField("password", creds.Password)); err != nil {
		return credentials{}, err
	}
	return creds, nil
}

// requiredField is a problem when value is empty.
func requiredField(field, value string) *apperror.Problem {
	if value == "" {
		return &apperror.Problem{Field: field, Code: codeRequired}
	}
	return nil
}

// passwordAccepted reports whether password signs user in. For an unknown
// user it still does the same bcrypt work, so timing can't tell them apart.
func passwordAccepted(user auth.User, found bool, password string) bool {
	if !found {
		auth.RejectUnknownUser(password)
		return false
	}
	return auth.PasswordMatches(user.PasswordHash, password)
}

// sessionResponse is a session as the API shows it.
type sessionResponse struct {
	Username     string            `json:"username"`
	Capabilities []auth.Capability `json:"perms"` // "perms": the name Django issues too
	ExpiresAt    time.Time         `json:"expires_at"`
}

func toSessionResponse(id auth.Identity) sessionResponse {
	caps := id.Capabilities
	if caps == nil {
		caps = []auth.Capability{} // "none" is [], not null
	}
	return sessionResponse{Username: id.Username, Capabilities: caps, ExpiresAt: id.ExpiresAt.UTC()}
}
