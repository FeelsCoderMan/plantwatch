package store_test

import (
	"context"
	"strings"
	"testing"

	"github.com/google/go-cmp/cmp"

	"github.com/FeelsCoderMan/plantwatch/backend/internal/auth"
	"github.com/FeelsCoderMan/plantwatch/backend/internal/store"
)

// Seeding demo Users stores only bcrypt hashes, and every start applies the
// configured passwords, so changing one in the environment takes effect.
func TestSeedingUsers(t *testing.T) {
	tests := map[string]struct {
		seeds        [][]auth.DemoUser // one seeding per backend start, in order
		lookUp       string
		wantFound    bool
		wantRole     auth.Role
		wantPassword string // matches the stored hash
		wantNotMatch string // no longer matches
	}{
		"a seeded User signs in with their password": {
			seeds:        [][]auth.DemoUser{{{Username: "operator", Password: "op-demo-pass", Role: auth.RoleOperator}}},
			lookUp:       "operator",
			wantFound:    true,
			wantRole:     auth.RoleOperator,
			wantPassword: "op-demo-pass",
		},
		"a changed password replaces the old one on the next start": {
			seeds: [][]auth.DemoUser{
				{{Username: "viewer", Password: "first-pass", Role: auth.RoleViewer}},
				{{Username: "viewer", Password: "second-pass", Role: auth.RoleViewer}},
			},
			lookUp:       "viewer",
			wantFound:    true,
			wantRole:     auth.RoleViewer,
			wantPassword: "second-pass",
			wantNotMatch: "first-pass",
		},
		"an empty username is never found, even with Users stored": {
			seeds:  [][]auth.DemoUser{{{Username: "viewer", Password: "pass", Role: auth.RoleViewer}}},
			lookUp: "",
		},
		"an unknown username is not found": {
			seeds:  [][]auth.DemoUser{{{Username: "viewer", Password: "pass", Role: auth.RoleViewer}}},
			lookUp: "nobody",
		},
	}

	db := connect(t)
	for name, tc := range tests {
		t.Run(name, func(t *testing.T) {
			ctx := context.Background()
			emptyDatabase(t, db)
			users := store.NewUsers(db)
			for _, seed := range tc.seeds {
				if err := auth.Seed(ctx, users, seed); err != nil {
					t.Fatalf("seed: %v", err)
				}
			}

			got, found, err := users.Find(ctx, tc.lookUp)
			if err != nil {
				t.Fatalf("find: %v", err)
			}
			if diff := cmp.Diff(tc.wantFound, found); diff != "" {
				t.Fatalf("found mismatch (-want +got):\n%s", diff)
			}
			if !found {
				return
			}
			if diff := cmp.Diff(tc.wantRole, got.Role); diff != "" {
				t.Fatalf("role mismatch (-want +got):\n%s", diff)
			}
			if strings.Contains(got.PasswordHash, tc.wantPassword) {
				t.Fatalf("the stored hash contains the password in plain text: %q", got.PasswordHash)
			}
			if !auth.PasswordMatches(got.PasswordHash, tc.wantPassword) {
				t.Fatalf("the stored hash doesn't match %q", tc.wantPassword)
			}
			if stillMatches(got.PasswordHash, tc.wantNotMatch) {
				t.Fatalf("the old password %q still matches", tc.wantNotMatch)
			}
		})
	}
}

// stillMatches reports whether an old password, if the case has one, still
// matches the stored hash.
func stillMatches(hash, old string) bool {
	if old == "" {
		return false
	}
	return auth.PasswordMatches(hash, old)
}
