package testutil

import "time"

const (
	listenDeadline = 2 * time.Second       // how long WaitUntilListening waits overall
	dialTimeout    = 50 * time.Millisecond // each connection attempt
	dialRetry      = 10 * time.Millisecond // pause between attempts
)

// Throwaway Postgres for tests; the password is not a secret, the container lives for one test.
const (
	postgresImage          = "postgres:18-alpine" // same image as docker-compose.yml
	postgresDB             = "plantwatch_test"
	postgresUser           = "test"
	postgresPassword       = "test"
	postgresConnectTimeout = 30 * time.Second // container start-up can be slow on a cold Docker
	postgresSSLMode        = "disable"        // the container serves plain connections
)
