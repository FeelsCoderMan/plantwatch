package testutil

import (
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strings"
)

// BackendDockerfile is backend/Dockerfile's path, however deep the test that
// asks runs: it is found from this file's own location.
func BackendDockerfile() string {
	_, here, _, _ := runtime.Caller(0)
	return filepath.Join(filepath.Dir(here), dockerfileFromHere)
}

// StageImage returns the image the Dockerfile's named stage is built from, so
// a version is written only there (ADR 0013). identity/testsupport/dockerfiles.py
// reads its Dockerfile the same way; a fix to one belongs in both.
func StageImage(dockerfile, stage string) (string, error) {
	data, err := os.ReadFile(filepath.Clean(dockerfile))
	if err != nil {
		return "", fmt.Errorf("read Dockerfile: %w", err)
	}
	for line := range strings.Lines(string(data)) {
		image, name, ok := fromParts(line)
		if ok && strings.EqualFold(name, stage) {
			return image, nil
		}
	}
	return "", fmt.Errorf("%s: no stage named %s", dockerfile, stage)
}

// ImageVersion returns an image tag's version without its variant:
// golang:1.27-alpine → 1.27.
func ImageVersion(image string) string {
	_, tag, _ := strings.Cut(image, ":")
	version, _, _ := strings.Cut(tag, "-")
	return version
}

// fromParts returns a FROM line's image and stage name; ok is false for any
// other line.
func fromParts(line string) (image, stage string, ok bool) {
	m := fromLine.FindStringSubmatch(line)
	if m == nil {
		return "", "", false
	}
	return m[1], m[2], true
}
