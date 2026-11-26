package postgres_test

import (
	"context"
	"strings"
	"testing"

	"github.com/google/go-cmp/cmp"

	"github.com/FeelsCoderMan/plantwatch/backend/internal/domain/access"
	"github.com/FeelsCoderMan/plantwatch/backend/internal/infra/password"
	"github.com/FeelsCoderMan/plantwatch/backend/internal/infra/postgres"
	"github.com/FeelsCoderMan/plantwatch/backend/internal/service/session"
)

// Seeding demo Users stores only bcrypt hashes, and every start applies the
// configured passwords, so changing one in the environment takes effect.
func TestSeedingUsers(t *testing.T) {
	tests := map[string]struct {
		seeds        [][]access.DemoUser // one seeding per backend start, in order
		lookUp       string
		wantFound    bool
		wantRole     access.Role
		wantPassword string // matches the stored hash
		wantNotMatch string // no longer matches
	}{
		"a seeded User signs in with their password": {
			seeds:        [][]access.DemoUser{{{Username: "operator", Password: "op-demo-pass", Role: access.RoleOperator}}},
			lookUp:       "operator",
			wantFound:    true,
			wantRole:     access.RoleOperator,
			wantPassword: "op-demo-pass",
		},
		"a changed password replaces the old one on the next start": {
			seeds: [][]access.DemoUser{
				{{Username: "viewer", Password: "first-pass", Role: access.RoleViewer}},
				{{Username: "viewer", Password: "second-pass", Role: access.RoleViewer}},
			},
			lookUp:       "viewer",
			wantFound:    true,
			wantRole:     access.RoleViewer,
			wantPassword: "second-pass",
			wantNotMatch: "first-pass",
		},
		"an empty username is never found, even with Users stored": {
			seeds:  [][]access.DemoUser{{{Username: "viewer", Password: "pass", Role: access.RoleViewer}}},
			lookUp: "",
		},
		"an unknown username is not found": {
			seeds:  [][]access.DemoUser{{{Username: "viewer", Password: "pass", Role: access.RoleViewer}}},
			lookUp: "nobody",
		},
	}

	db := connect(t)
	for name, tc := range tests {
		t.Run(name, func(t *testing.T) {
			ctx := context.Background()
			emptyDatabase(t, db)
			users := postgres.NewUsers(db)
			for _, seed := range tc.seeds {
				if err := session.New(users, password.NewBcrypt(), nil).Seed(ctx, seed); err != nil {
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
			if !password.NewBcrypt().Matches(got.PasswordHash, tc.wantPassword) {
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
	return password.NewBcrypt().Matches(hash, old)
}
