package api_test

import "time"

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
