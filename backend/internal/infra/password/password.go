// Package password is the infra wrapper around bcrypt: it hashes passwords,
// checks them, and does the same work for a username that doesn't exist.
package password

import (
	"crypto/rand"
	"fmt"
	"sync"

	"golang.org/x/crypto/bcrypt"
)

// Bcrypt hashes and checks passwords with bcrypt.
type Bcrypt struct{}

// NewBcrypt returns a Bcrypt with the unknown-user hash already made, so the
// first unknown sign-in costs what every later one does.
func NewBcrypt() Bcrypt {
	unknownUserHash()
	return Bcrypt{}
}

// Hash returns password's bcrypt hash.
func (Bcrypt) Hash(password string) (string, error) {
	hash, err := bcrypt.GenerateFromPassword([]byte(password), cost)
	if err != nil {
		return "", fmt.Errorf("hash password: %w", err)
	}
	return string(hash), nil
}

// Matches reports whether password is the one hash was made from.
func (Bcrypt) Matches(hash, password string) bool {
	return bcrypt.CompareHashAndPassword([]byte(hash), []byte(password)) == nil
}

// RejectUnknown does the work of checking password against a stored hash,
// for a username that doesn't exist, so the answer takes as long as a real
// check and timing can't reveal which usernames exist. It always fails.
func (b Bcrypt) RejectUnknown(password string) {
	b.Matches(unknownUserHash(), password)
}

// unknownUserHash is a hash of a random secret, made once with cost, so a
// check against it costs exactly what a real one does.
var unknownUserHash = sync.OnceValue(func() string {
	secret := make([]byte, unknownUserSecretBytes)
	_, _ = rand.Read(secret) // crypto/rand.Read never fails on supported platforms
	hash, err := bcrypt.GenerateFromPassword(secret, cost)
	if err != nil {
		return "" // an empty hash matches nothing either
	}
	return string(hash)
})
