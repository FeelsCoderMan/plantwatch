package main

import (
	"context"

	"github.com/FeelsCoderMan/plantwatch/backend/internal/api"
	"github.com/FeelsCoderMan/plantwatch/backend/internal/auth"
	"github.com/FeelsCoderMan/plantwatch/backend/internal/config"
	"github.com/FeelsCoderMan/plantwatch/backend/internal/store"
)

// seedDemoUsers adds the demo viewer and operator, or updates their
// passwords, so the configured demo passwords always work (demo only).
func seedDemoUsers(ctx context.Context, db *store.DB, a config.Auth) error {
	return auth.Seed(ctx, store.NewUsers(db), []auth.DemoUser{
		{Username: demoViewer, Password: a.ViewerPassword, Role: auth.RoleViewer},
		{Username: demoOperator, Password: a.OperatorPassword, Role: auth.RoleOperator},
	})
}

// newSessions builds the session signer and cookie settings from a.
func newSessions(a config.Auth) sessions {
	return sessions{
		tokens:  auth.NewTokens(a.SigningKey, a.TokenTTL),
		cookies: api.CookieSettings{Secure: a.CookieSecure},
	}
}
