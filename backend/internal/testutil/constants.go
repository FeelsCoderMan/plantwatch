package testutil

import (
	"regexp"
	"time"
)

const (
	listenDeadline = 2 * time.Second       // how long WaitUntilListening waits overall
	dialTimeout    = 50 * time.Millisecond // each connection attempt
	dialRetry      = 10 * time.Millisecond // pause between attempts
)

// Throwaway Postgres for tests; the password is not a secret, the container lives for one test.
const (
	postgresDB             = "plantwatch_test"
	postgresUser           = "test"
	postgresPassword       = "test"
	postgresConnectTimeout = 30 * time.Second // container start-up can be slow on a cold Docker
	postgresSSLMode        = "disable"        // the container serves plain connections
)

// GoStage is backend/Dockerfile's build stage, whose image is the Go the
// toolchain (go.mod) must match.
const GoStage = "build"

// Where the images tests start are named (ADR 0013).
const (
	dockerfileFromHere = "../../Dockerfile" // backend/Dockerfile, from internal/testutil
	postgresStage      = "postgres"         // the stage Compose builds the postgres service from
)

// fromLine is a FROM instruction: optional --flags, the image, and its stage
// name (any letter case). The same pattern as identity/testsupport/constants.py's FROM_LINE.
var fromLine = regexp.MustCompile(`(?i)^\s*FROM\s+(?:--\S+\s+)*(\S+)\s+AS\s+(\S+)`)
