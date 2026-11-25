// Package wait pauses for a while unless the caller is told to stop first.
package wait

import (
	"context"
	"time"
)

// For waits for d, or until ctx is done; false means ctx ended first.
func For(ctx context.Context, d time.Duration) bool {
	t := time.NewTimer(d)
	defer t.Stop()
	select {
	case <-t.C:
		return true
	case <-ctx.Done():
		return false
	}
}
