package testutil

import "time"

const (
	listenDeadline = 2 * time.Second       // how long WaitUntilListening waits overall
	dialTimeout    = 50 * time.Millisecond // each connection attempt
	dialRetry      = 10 * time.Millisecond // pause between attempts
)
