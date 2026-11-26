package config_test

import (
	"bufio"
	"bytes"
	"os"
	"slices"
	"strings"
	"testing"

	"github.com/FeelsCoderMan/plantwatch/backend/internal/config"
)

// envExampleKeys returns the variable names the repo-root .env.example (the
// one file every service reads) declares for Go code, leaving out the
// Compose-only ones.
func envExampleKeys(t *testing.T) []string {
	t.Helper()
	data, err := os.ReadFile("../../../.env.example")
	if err != nil {
		t.Fatalf("read .env.example: %v", err)
	}

	var keys []string
	composeOnly := false // the variable below a "# COMPOSE:" line is read by Compose, not Go
	sc := bufio.NewScanner(bytes.NewReader(data))
	for sc.Scan() {
		line := strings.TrimSpace(sc.Text())
		switch {
		case isComposeMarker(line):
			composeOnly = true
			continue
		case isBlankOrComment(line):
			continue
		}
		key, _, ok := strings.Cut(line, "=")
		if !ok {
			t.Fatalf(".env.example: malformed line %q", line)
		}
		if !composeOnly {
			keys = append(keys, strings.TrimSpace(key))
		}
		composeOnly = false
	}
	if err := sc.Err(); err != nil {
		t.Fatalf("read .env.example: %v", err)
	}
	return keys
}

func TestEnvExample_DeclaresExactlyTheVariablesTheBackendReads(t *testing.T) {
	documented := envExampleKeys(t)
	read := config.Variables()

	for _, v := range read {
		if !slices.Contains(documented, v) {
			t.Errorf("%s is read by the backend but missing from .env.example", v)
		}
	}
	for _, v := range documented {
		if !slices.Contains(read, v) {
			t.Errorf("%s is in .env.example but the backend never reads it", v)
		}
	}
}

// isBlankOrComment reports whether an .env line declares nothing.
func isBlankOrComment(line string) bool {
	return line == "" || strings.HasPrefix(line, "#")
}

// isComposeMarker reports whether line marks the next variable as Compose-only.
func isComposeMarker(line string) bool {
	return strings.HasPrefix(line, composeMarker)
}
