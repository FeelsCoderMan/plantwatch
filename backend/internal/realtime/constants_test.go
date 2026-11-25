package realtime_test

import "time"

// publishDeadline is how long one Publish may take before the test calls it blocked.
const publishDeadline = time.Second

// shutdownWait is how long a test lets Shutdown wait for subscribers.
const shutdownWait = 200 * time.Millisecond
