package auth

import (
	"context"
	"crypto/rand"
	"fmt"
	"sync"

	"golang.org/x/crypto/bcrypt"
)

// User is a person who signs in, as stored: never the password itself.
type User struct {
	Username     string
	PasswordHash string // bcrypt
	Role         Role
}

// DemoUser is a seeded User as configured: the plain password comes from the
// environment and is hashed before it is stored.
type DemoUser struct {
	Username string
	Password string
	Role     Role
}

// UserSaver adds Users, or updates those that exist, by username.
type UserSaver interface {
	Save(ctx context.Context, users []User) error
}

// Seed hashes each demo User's password and saves them all, so every start
// applies the configured passwords.
func Seed(ctx context.Context, saver UserSaver, demo []DemoUser) error {
	users := make([]User, len(demo))
	for i, d := range demo {
		hash, err := HashPassword(d.Password)
		if err != nil {
			return fmt.Errorf("seed %s: %w", d.Username, err)
		}
		users[i] = User{Username: d.Username, PasswordHash: hash, Role: d.Role}
	}
	if err := saver.Save(ctx, users); err != nil {
		return fmt.Errorf("seed users: %w", err)
	}
	return nil
}

// HashPassword returns password's bcrypt hash.
func HashPassword(password string) (string, error) {
	hash, err := bcrypt.GenerateFromPassword([]byte(password), bcryptCost)
	if err != nil {
		return "", fmt.Errorf("hash password: %w", err)
	}
	return string(hash), nil
}

// RejectUnknownUser does the work of checking password against a stored
// hash, for a username that doesn't exist, so the answer takes as long as a
// real check and timing can't reveal which usernames exist. It always fails.
func RejectUnknownUser(password string) {
	PasswordMatches(unknownUserHash(), password)
}

// PrepareUnknownUserCheck makes the hash RejectUnknownUser checks against
// now, at startup, so the first unknown sign-in costs what every later one does.
func PrepareUnknownUserCheck() {
	unknownUserHash()
}

// unknownUserHash is a hash of a random secret, made once with bcryptCost,
// so a check against it costs exactly what a real one does.
var unknownUserHash = sync.OnceValue(func() string {
	secret := make([]byte, unknownUserSecretBytes)
	_, _ = rand.Read(secret) // crypto/rand.Read never fails on supported platforms
	hash, err := bcrypt.GenerateFromPassword(secret, bcryptCost)
	if err != nil {
		return "" // an empty hash matches nothing either
	}
	return string(hash)
})

// PasswordMatches reports whether password is the one hash was made from.
func PasswordMatches(hash, password string) bool {
	return bcrypt.CompareHashAndPassword([]byte(hash), []byte(password)) == nil
}
