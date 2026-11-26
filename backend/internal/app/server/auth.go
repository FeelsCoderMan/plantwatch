package server

import (
	"context"

	"github.com/FeelsCoderMan/plantwatch/backend/internal/config"
	"github.com/FeelsCoderMan/plantwatch/backend/internal/domain/access"
	"github.com/FeelsCoderMan/plantwatch/backend/internal/infra/password"
	"github.com/FeelsCoderMan/plantwatch/backend/internal/infra/postgres"
	"github.com/FeelsCoderMan/plantwatch/backend/internal/infra/tokens"
	"github.com/FeelsCoderMan/plantwatch/backend/internal/service/session"
	"github.com/FeelsCoderMan/plantwatch/backend/internal/transport/httpapi"
)

// newSessions builds sign-in, the session signer and the cookie settings from a.
func newSessions(db *postgres.DB, a config.Auth) sessions {
	signer := tokens.NewHS256(a.SigningKey, a.TokenTTL)
	return sessions{
		tokens:  signer,
		signIn:  session.New(postgres.NewUsers(db), password.NewBcrypt(), signer),
		cookies: httpapi.CookieSettings{Secure: a.CookieSecure},
	}
}

// seedDemoUsers adds the demo viewer and operator, or updates their
// passwords, so the configured demo passwords always work (demo only).
func seedDemoUsers(ctx context.Context, s sessions, a config.Auth) error {
	return s.signIn.Seed(ctx, []access.DemoUser{
		{Username: demoViewer, Password: a.ViewerPassword, Role: access.RoleViewer},
		{Username: demoOperator, Password: a.OperatorPassword, Role: access.RoleOperator},
	})
}
