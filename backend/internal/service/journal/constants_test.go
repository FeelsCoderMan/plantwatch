package journal_test

import "time"

// journalQueue is how many status Events the test journal queues.
const journalQueue = 8

// callDeadline is how long a call may take before the test calls it blocked,
// and how long a test waits for an Event to arrive.
const callDeadline = time.Second
