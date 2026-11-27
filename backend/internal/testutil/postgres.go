package testutil

import (
	"context"
	"testing"

	"github.com/testcontainers/testcontainers-go"
	tcpostgres "github.com/testcontainers/testcontainers-go/modules/postgres"
	"github.com/testcontainers/testcontainers-go/wait"

	"github.com/FeelsCoderMan/plantwatch/backend/internal/infrastructure/postgres"
)

// StartPostgres runs a throwaway Postgres for the test and returns settings to
// reach it. It skips under 'go test -short', so the quick loop needs no Docker.
func StartPostgres(t *testing.T) postgres.Options {
	t.Helper()
	if testing.Short() {
		t.Skip("needs Docker for Postgres; skipped with -short")
	}
	image, err := StageImage(BackendDockerfile(), postgresStage)
	if err != nil {
		t.Fatalf("postgres image: %v", err)
	}
	ctx := context.Background()
	ctr, err := tcpostgres.Run(ctx, image,
		tcpostgres.WithDatabase(postgresDB),
		tcpostgres.WithUsername(postgresUser),
		tcpostgres.WithPassword(postgresPassword),
		testcontainers.WithWaitStrategy(wait.ForListeningPort("5432/tcp")),
	)
	testcontainers.CleanupContainer(t, ctr)
	if err != nil {
		t.Fatalf("start postgres: %v", err)
	}
	host, err := ctr.Host(ctx)
	if err != nil {
		t.Fatalf("postgres host: %v", err)
	}
	port, err := ctr.MappedPort(ctx, "5432/tcp")
	if err != nil {
		t.Fatalf("postgres port: %v", err)
	}
	return postgres.Options{
		Host: host, Port: int(port.Num()), User: postgresUser, Password: postgresPassword,
		DB: postgresDB, SSLMode: postgresSSLMode, ConnectTimeout: postgresConnectTimeout,
	}
}
