package config_test

import (
	"errors"
	"maps"
	"testing"
	"time"

	"github.com/google/go-cmp/cmp"
	"github.com/google/go-cmp/cmp/cmpopts"

	"github.com/FeelsCoderMan/plantwatch/backend/internal/config"
	"github.com/FeelsCoderMan/plantwatch/backend/internal/pkg/env"
	"github.com/FeelsCoderMan/plantwatch/backend/internal/pkg/logger"
)

func TestLoadServer(t *testing.T) {
	tests := map[string]struct {
		change       map[string]string // overrides applied to validVars; "" empties a value
		remove       []string          // variables deleted from validVars
		want         config.Server
		wantProblems []string // variables reported as missing or invalid
	}{
		"valid environment": {
			want: config.Server{
				Log:  config.Log{Level: logger.LevelInfo, Format: logger.FormatJSON},
				HTTP: config.HTTP{Port: 8080, ShutdownTimeout: 10 * time.Second},
				Postgres: config.Postgres{
					Host: "postgres", Port: 5432, User: "plantwatch", Password: "s3cret",
					DB: "plantwatch", SSLMode: config.SSLModeDisable, ConnectTimeout: 30 * time.Second,
				},
			},
		},
		"missing variable": {
			remove:       []string{"POSTGRES_HOST"},
			wantProblems: []string{"POSTGRES_HOST"},
		},
		"empty value counts as missing": {
			change:       map[string]string{"POSTGRES_PASSWORD": ""},
			wantProblems: []string{"POSTGRES_PASSWORD"},
		},
		"unknown log format": {
			change:       map[string]string{"LOG_FORMAT": "yaml"},
			wantProblems: []string{"LOG_FORMAT"},
		},
		"unknown log level": {
			change:       map[string]string{"LOG_LEVEL": "loud"},
			wantProblems: []string{"LOG_LEVEL"},
		},
		"port not a number": {
			change:       map[string]string{"POSTGRES_PORT": "abc"},
			wantProblems: []string{"POSTGRES_PORT"},
		},
		"port out of range": {
			change:       map[string]string{"POSTGRES_PORT": "70000"},
			wantProblems: []string{"POSTGRES_PORT"},
		},
		"duration not positive": {
			change:       map[string]string{"BACKEND_SHUTDOWN_TIMEOUT": "-5s"},
			wantProblems: []string{"BACKEND_SHUTDOWN_TIMEOUT"},
		},
		"duration unparsable": {
			change:       map[string]string{"DB_CONNECT_TIMEOUT": "soon"},
			wantProblems: []string{"DB_CONNECT_TIMEOUT"},
		},
		"sslmode allow accepted": {
			change: map[string]string{"POSTGRES_SSLMODE": "allow"},
			want: config.Server{
				Log:  config.Log{Level: logger.LevelInfo, Format: logger.FormatJSON},
				HTTP: config.HTTP{Port: 8080, ShutdownTimeout: 10 * time.Second},
				Postgres: config.Postgres{
					Host: "postgres", Port: 5432, User: "plantwatch", Password: "s3cret",
					DB: "plantwatch", SSLMode: config.SSLModeAllow, ConnectTimeout: 30 * time.Second,
				},
			},
		},
		"sslmode not supported": {
			change:       map[string]string{"POSTGRES_SSLMODE": "verify-full"},
			wantProblems: []string{"POSTGRES_SSLMODE"},
		},
		"every problem reported at once": {
			remove:       []string{"POSTGRES_HOST"},
			change:       map[string]string{"LOG_FORMAT": "yaml", "POSTGRES_PORT": "abc"},
			wantProblems: []string{"POSTGRES_HOST", "LOG_FORMAT", "POSTGRES_PORT"},
		},
	}

	for name, tc := range tests {
		t.Run(name, func(t *testing.T) {
			vars := validVars()
			maps.Copy(vars, tc.change)
			for _, k := range tc.remove {
				delete(vars, k)
			}

			got, err := config.LoadServer(lookupFrom(vars))

			if diff := cmp.Diff(tc.wantProblems, problemVariables(t, err), cmpopts.SortSlices(func(a, b string) bool { return a < b })); diff != "" {
				t.Fatalf("problem variables mismatch (-want +got):\n%s", diff)
			}
			if diff := cmp.Diff(tc.want, got); diff != "" {
				t.Fatalf("config mismatch (-want +got):\n%s", diff)
			}
		})
	}
}

func TestLoadMigrate(t *testing.T) {
	tests := map[string]struct {
		remove       []string
		want         config.Migrate
		wantProblems []string
	}{
		"does not need HTTP variables": {
			remove: []string{"BACKEND_HTTP_PORT", "BACKEND_SHUTDOWN_TIMEOUT"},
			want: config.Migrate{
				Log: config.Log{Level: logger.LevelInfo, Format: logger.FormatJSON},
				Postgres: config.Postgres{
					Host: "postgres", Port: 5432, User: "plantwatch", Password: "s3cret",
					DB: "plantwatch", SSLMode: config.SSLModeDisable, ConnectTimeout: 30 * time.Second,
				},
			},
		},
		"still needs database variables": {
			remove:       []string{"POSTGRES_HOST"},
			wantProblems: []string{"POSTGRES_HOST"},
		},
	}

	for name, tc := range tests {
		t.Run(name, func(t *testing.T) {
			vars := validVars()
			for _, k := range tc.remove {
				delete(vars, k)
			}

			got, err := config.LoadMigrate(lookupFrom(vars))

			if diff := cmp.Diff(tc.wantProblems, problemVariables(t, err)); diff != "" {
				t.Fatalf("problem variables mismatch (-want +got):\n%s", diff)
			}
			if diff := cmp.Diff(tc.want, got); diff != "" {
				t.Fatalf("config mismatch (-want +got):\n%s", diff)
			}
		})
	}
}

func validVars() map[string]string {
	return map[string]string{
		"LOG_LEVEL":                "info",
		"LOG_FORMAT":               "json",
		"BACKEND_HTTP_PORT":        "8080",
		"BACKEND_SHUTDOWN_TIMEOUT": "10s",
		"POSTGRES_HOST":            "postgres",
		"POSTGRES_PORT":            "5432",
		"POSTGRES_USER":            "plantwatch",
		"POSTGRES_PASSWORD":        "s3cret",
		"POSTGRES_DB":              "plantwatch",
		"POSTGRES_SSLMODE":         "disable",
		"DB_CONNECT_TIMEOUT":       "30s",
	}
}

func lookupFrom(vars map[string]string) func(string) (string, bool) {
	return func(key string) (string, bool) {
		v, ok := vars[key]
		return v, ok
	}
}

// problemVariables returns the variables named in err, or nil if err is nil.
func problemVariables(t *testing.T, err error) []string {
	t.Helper()
	if err == nil {
		return nil
	}
	var envErr *env.Error
	if !errors.As(err, &envErr) {
		t.Fatalf("want *env.Error, got %T: %v", err, err)
	}
	vars := make([]string, len(envErr.Problems))
	for i, p := range envErr.Problems {
		vars[i] = p.Variable
	}
	return vars
}
