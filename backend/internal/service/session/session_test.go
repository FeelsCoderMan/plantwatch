package session_test

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/google/go-cmp/cmp"

	"github.com/FeelsCoderMan/plantwatch/backend/internal/domain/access"
	"github.com/FeelsCoderMan/plantwatch/backend/internal/service/session"
)

func TestSignIn(t *testing.T) {
	tests := map[string]struct {
		username, password string
		storeFails         bool
		wantToken          string
		wantCaps           []access.Capability
		wantErr            error
		wantRejected       []string // passwords checked against the unknown-user hash
	}{
		"a viewer with the right password gets a token for the viewer Role": {
			username: "viewer", password: "viewer-pass",
			wantToken: "token for viewer",
			wantCaps:  []access.Capability{"read:sensor", "read:relay", "read:thermocouple", "read:fan_speed", "read:events", "read:device_status"},
		},
		"an operator with the right password gets a token for the operator Role": {
			username: "operator", password: "operator-pass",
			wantToken: "token for operator",
			wantCaps: []access.Capability{
				"read:sensor", "read:relay", "read:thermocouple", "read:fan_speed", "read:events", "read:device_status",
				"write:relay", "write:fan_speed", "write:thresholds", "write:reset",
			},
		},
		"a wrong password is refused": {
			username: "viewer", password: "operator-pass",
			wantErr: session.ErrRefused,
		},
		"an unknown user gets the same refusal, after the same password work": {
			username: "nobody", password: "viewer-pass",
			wantErr: session.ErrRefused, wantRejected: []string{"viewer-pass"},
		},
		"a store that can't answer is not a refusal": {
			username: "viewer", password: "viewer-pass", storeFails: true,
			wantErr: errStore,
		},
	}
	for name, tc := range tests {
		t.Run(name, func(t *testing.T) {
			users := seededUsers(t)
			users.fail = tc.storeFails
			passwords := &fakePasswords{}
			sessions := session.New(users, passwords, fakeTokens{})

			token, id, err := sessions.SignIn(t.Context(), tc.username, tc.password)

			if !errors.Is(err, tc.wantErr) {
				t.Fatalf("error = %v, want %v", err, tc.wantErr)
			}
			if errors.Is(err, errStore) && errors.Is(err, session.ErrRefused) {
				t.Fatalf("a store failure was reported as a refusal: %v", err)
			}
			if diff := cmp.Diff(tc.wantToken, token); diff != "" {
				t.Fatalf("token mismatch (-want +got):\n%s", diff)
			}
			if diff := cmp.Diff(tc.wantCaps, id.Capabilities); diff != "" {
				t.Fatalf("capabilities mismatch (-want +got):\n%s", diff)
			}
			if diff := cmp.Diff(tc.wantRejected, passwords.rejected); diff != "" {
				t.Fatalf("unknown-user checks mismatch (-want +got):\n%s", diff)
			}
		})
	}
}

// Seeding at every start applies the configured passwords and never adds a
// User twice.
func TestSeedIsIdempotent(t *testing.T) {
	users := &fakeUsers{byName: map[string]access.User{}}
	sessions := session.New(users, &fakePasswords{}, fakeTokens{})
	starts := [][]access.DemoUser{
		{{Username: "viewer", Password: "first", Role: access.RoleViewer}, {Username: "operator", Password: "op", Role: access.RoleOperator}},
		{{Username: "viewer", Password: "second", Role: access.RoleViewer}, {Username: "operator", Password: "op", Role: access.RoleOperator}},
	}
	for _, demo := range starts {
		if err := sessions.Seed(t.Context(), demo); err != nil {
			t.Fatalf("seed: %v", err)
		}
	}
	want := map[string]access.User{
		"viewer":   {Username: "viewer", PasswordHash: fakeHash("second"), Role: access.RoleViewer},
		"operator": {Username: "operator", PasswordHash: fakeHash("op"), Role: access.RoleOperator},
	}
	if diff := cmp.Diff(want, users.byName); diff != "" {
		t.Fatalf("stored users mismatch (-want +got):\n%s", diff)
	}
}

var errStore = errors.New("store unavailable")

// seededUsers holds a viewer and an operator with known passwords.
func seededUsers(t *testing.T) *fakeUsers {
	t.Helper()
	return &fakeUsers{byName: map[string]access.User{
		"viewer":   {Username: "viewer", PasswordHash: fakeHash("viewer-pass"), Role: access.RoleViewer},
		"operator": {Username: "operator", PasswordHash: fakeHash("operator-pass"), Role: access.RoleOperator},
	}}
}

// fakeUsers is a user store keyed by username; Save adds or replaces.
type fakeUsers struct {
	byName map[string]access.User
	fail   bool
}

func (f *fakeUsers) Find(_ context.Context, username string) (access.User, bool, error) {
	if f.fail {
		return access.User{}, false, errStore
	}
	u, ok := f.byName[username]
	return u, ok, nil
}

func (f *fakeUsers) Save(_ context.Context, users []access.User) error {
	for _, u := range users {
		f.byName[u.Username] = u
	}
	return nil
}

// fakeHash is the fake "hash" of password: readable, and never a real hash.
func fakeHash(password string) string { return "hash of " + password }

// fakePasswords "hashes" by prefixing, and records unknown-user checks.
type fakePasswords struct {
	rejected []string
}

func (*fakePasswords) Hash(password string) (string, error) { return fakeHash(password), nil }

func (*fakePasswords) Matches(hash, password string) bool { return hash == fakeHash(password) }

func (f *fakePasswords) RejectUnknown(password string) { f.rejected = append(f.rejected, password) }

// fakeTokens issues a readable token for whoever signs in.
type fakeTokens struct{}

func (fakeTokens) Issue(username string, caps []access.Capability) (string, access.Identity, error) {
	return "token for " + username, access.Identity{Username: username, Capabilities: caps, ExpiresAt: time.Time{}}, nil
}
