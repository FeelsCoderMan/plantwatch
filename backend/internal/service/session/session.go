// Package session is the service that signs people in: it checks a password
// against the stored User, issues a session token for the User's Role, and
// seeds the demo Users at start. Passwords and tokens are reached through the
// interfaces below (infra/password, infra/tokens).
package session

import (
	"context"
	"errors"
	"fmt"

	"github.com/FeelsCoderMan/plantwatch/backend/internal/domain/access"
)

// ErrRefused means the username and password don't sign anyone in. It never
// says which of the two was wrong.
var ErrRefused = errors.New("sign-in refused")

// Users finds Users by username and adds or updates them.
type Users interface {
	Find(ctx context.Context, username string) (user access.User, found bool, err error)
	Save(ctx context.Context, users []access.User) error
}

// Passwords hashes and checks passwords. RejectUnknown does the work of a
// check for a username that doesn't exist, so timing can't reveal it.
type Passwords interface {
	Hash(password string) (string, error)
	Matches(hash, password string) bool
	RejectUnknown(password string)
}

// Tokens signs a session token for a User holding caps.
type Tokens interface {
	Issue(username string, caps []access.Capability) (string, access.Identity, error)
}

// Service signs people in and seeds the demo Users.
type Service struct {
	users     Users
	passwords Passwords
	tokens    Tokens
}

// New returns a Service over users, passwords and tokens.
func New(users Users, passwords Passwords, tokens Tokens) *Service {
	return &Service{users: users, passwords: passwords, tokens: tokens}
}

// SignIn checks password for username and, when it matches, issues a token
// carrying the User's Role's Capabilities. A wrong password and an unknown
// username are both ErrRefused, after the same password work.
func (s *Service) SignIn(ctx context.Context, username, password string) (string, access.Identity, error) {
	user, found, err := s.users.Find(ctx, username)
	if err != nil {
		return "", access.Identity{}, fmt.Errorf("sign in: %w", err)
	}
	if !s.accepted(user, found, password) {
		return "", access.Identity{}, ErrRefused
	}
	return s.tokens.Issue(user.Username, user.Role.Capabilities())
}

// Seed hashes each demo User's password and saves them all, so every start
// applies the configured passwords.
func (s *Service) Seed(ctx context.Context, demo []access.DemoUser) error {
	users := make([]access.User, len(demo))
	for i, d := range demo {
		hash, err := s.passwords.Hash(d.Password)
		if err != nil {
			return fmt.Errorf("seed %s: %w", d.Username, err)
		}
		users[i] = access.User{Username: d.Username, PasswordHash: hash, Role: d.Role}
	}
	if err := s.users.Save(ctx, users); err != nil {
		return fmt.Errorf("seed users: %w", err)
	}
	return nil
}

// accepted reports whether password signs user in. For an unknown user it
// still does the same password work, so timing can't tell them apart.
func (s *Service) accepted(user access.User, found bool, password string) bool {
	if !found {
		s.passwords.RejectUnknown(password)
		return false
	}
	return s.passwords.Matches(user.PasswordHash, password)
}
