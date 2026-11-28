package fancontrol

import (
	"context"

	"github.com/FeelsCoderMan/plantwatch/backend/internal/domain/control"
)

// Feed carries Sensor temperatures to Fan control without ever making the
// Sensor's poller wait: it holds only the newest, replacing any Fan control
// hasn't taken yet.
type Feed struct {
	latest chan control.Reading
}

// NewFeed returns an empty Feed; call Run to deliver to Fan control.
func NewFeed() *Feed {
	return &Feed{latest: make(chan control.Reading, 1)}
}

// ObserveTemperature is a Sensor Poll's temperature (fresh after a
// successful Poll). It never blocks: an older undelivered reading is dropped.
func (f *Feed) ObserveTemperature(celsius float64, fresh bool) {
	r := control.Reading{Temperature: celsius, Fresh: fresh}
	for {
		select {
		case f.latest <- r:
			return
		default:
			f.dropOlder()
		}
	}
}

// dropOlder discards the undelivered reading, if it is still there.
func (f *Feed) dropOlder() {
	select {
	case <-f.latest:
	default:
	}
}

// Run delivers each reading to every controller in c until ctx is cancelled.
func (f *Feed) Run(ctx context.Context, c *Controllers) {
	for {
		select {
		case <-ctx.Done():
			return
		case r := <-f.latest:
			c.Observe(ctx, r)
		}
	}
}
