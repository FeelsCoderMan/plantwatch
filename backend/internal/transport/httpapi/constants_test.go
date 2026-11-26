package httpapi_test

import (
	"time"

	"github.com/coder/websocket"
)

// Live endpoint tests.
const (
	liveQueueSize   = 4                // messages queued per client in tests
	liveWait        = 2 * time.Second  // longest a dial, subscribe or read may take
	disconnectWait  = 10 * time.Second // longest a dropped client may take to see its connection end
	overflowFrames  = 200              // published at once: far more than liveQueueSize
	stuckFrameBytes = 16 << 20         // one frame far larger than loopback socket buffers
	stuckFrames     = 3                // fewer than liveQueueSize, so the queue never overflows
	stuckPause      = 3 * time.Second  // read nothing for longer than the server's 2 s write time limit
)

// testSigningKey signs session tokens in tests.
var testSigningKey = []byte("test signing key, 32 bytes long.")

// Session timings in tests.
const (
	sessionTTL = time.Hour       // how long a test session lasts
	clockSlack = 5 * time.Second // how far a computed expiry may be from the expected one
)

// shortSession expires during a test, well before disconnectWait. Token
// expiry has whole-second precision, so it can't be much shorter.
const shortSession = 2 * time.Second

// sessionExpiredClose is the close code the live endpoint sends when the
// session expires; the console treats it like any ended session.
const sessionExpiredClose websocket.StatusCode = 4401

// pollSuccessQuery is the one question the backend ever asks Prometheus
// (decision 07 R2-Q3), written out here independently of the code.
const pollSuccessQuery = `sum by (device) (rate(plantwatch_polls_total{outcome="ok"}[5m])) / sum by (device) (rate(plantwatch_polls_total[5m]))`

// promTimeout is the test client's time limit for Prometheus: short, so a
// slow fake Prometheus is given up on quickly.
const promTimeout = 100 * time.Millisecond
