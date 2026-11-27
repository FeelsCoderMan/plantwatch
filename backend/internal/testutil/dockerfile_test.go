package testutil_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/google/go-cmp/cmp"

	"github.com/FeelsCoderMan/plantwatch/backend/internal/testutil"
)

// multiStage is a Dockerfile with every shape a FROM line takes here.
const multiStage = `# syntax=docker/dockerfile:1
# FROM inside a comment is not a stage
FROM golang:1.27-alpine AS build
FROM alpine:3.24 AS runtime
FROM runtime AS server
from --platform=linux/amd64 postgres:18-alpine as Postgres
`

func TestStageImage(t *testing.T) {
	tests := map[string]struct {
		stage   string
		want    string
		wantErr bool
	}{
		"a stage from an image":        {stage: "build", want: "golang:1.27-alpine"},
		"a stage from another stage":   {stage: "server", want: "runtime"},
		"any letter case, with a flag": {stage: "postgres", want: "postgres:18-alpine"},
		"a stage the Dockerfile lacks": {stage: "grafana", wantErr: true},
		"a name only inside a comment": {stage: "stage", wantErr: true},
	}
	path := filepath.Join(t.TempDir(), "Dockerfile")
	if err := os.WriteFile(path, []byte(multiStage), 0o600); err != nil {
		t.Fatalf("write Dockerfile: %v", err)
	}
	for name, tc := range tests {
		t.Run(name, func(t *testing.T) {
			got, err := testutil.StageImage(path, tc.stage)
			if (err != nil) != tc.wantErr {
				t.Fatalf("StageImage(%q) error = %v, want error: %v", tc.stage, err, tc.wantErr)
			}
			if diff := cmp.Diff(tc.want, got); diff != "" {
				t.Fatalf("StageImage(%q) mismatch (-want +got):\n%s", tc.stage, diff)
			}
		})
	}
}

// The Dockerfile states the Go version (ADR 0013); go.mod must say the same
// major.minor, since the toolchain reads only go.mod.
func TestBackendDockerfile_GoVersionMatchesGoMod(t *testing.T) {
	image, err := testutil.StageImage(testutil.BackendDockerfile(), testutil.GoStage)
	if err != nil {
		t.Fatalf("read the build stage: %v", err)
	}
	imageGo := testutil.ImageVersion(image)

	mod, err := os.ReadFile(filepath.Join(filepath.Dir(testutil.BackendDockerfile()), "go.mod"))
	if err != nil {
		t.Fatalf("read go.mod: %v", err)
	}
	modGo := majorMinor(goDirective(t, string(mod)))

	if modGo != imageGo {
		t.Fatalf("go.mod says go %s but backend/Dockerfile builds with Go %s (%s)", modGo, imageGo, image)
	}
}

// goDirective returns go.mod's "go" version.
func goDirective(t *testing.T, mod string) string {
	t.Helper()
	for line := range strings.Lines(mod) {
		if version, ok := strings.CutPrefix(strings.TrimSpace(line), "go "); ok {
			return version
		}
	}
	t.Fatal("go.mod has no go directive")
	return ""
}

// majorMinor returns a Go version's major.minor: 1.27.3 → 1.27.
func majorMinor(version string) string {
	major, rest, _ := strings.Cut(version, ".")
	minor, _, _ := strings.Cut(rest, ".")
	return major + "." + minor
}

func TestImageVersion(t *testing.T) {
	tests := map[string]struct {
		image string
		want  string
	}{
		"a variant after the version": {image: "golang:1.27-alpine", want: "1.27"},
		"a bare version":              {image: "postgres:18", want: "18"},
	}
	for name, tc := range tests {
		t.Run(name, func(t *testing.T) {
			if diff := cmp.Diff(tc.want, testutil.ImageVersion(tc.image)); diff != "" {
				t.Fatalf("ImageVersion(%q) mismatch (-want +got):\n%s", tc.image, diff)
			}
		})
	}
}
