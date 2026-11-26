package httpserver_test

import "time"

const (
	shutdownTimeout = time.Second            // grace period handed to Run
	slowRequest     = 300 * time.Millisecond // how long the in-flight handler works
	returnMargin    = 500 * time.Millisecond // scheduling slack on top of the shutdown timeout
)
