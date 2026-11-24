package device_test

import (
	"context"
	"testing"
	"time"

	"github.com/FeelsCoderMan/plantwatch/backend/internal/device"
	"github.com/FeelsCoderMan/plantwatch/backend/internal/measurement"
	"github.com/FeelsCoderMan/plantwatch/backend/internal/pkg/logger"
)

func TestSensorPoller_UnreachableDeviceIsBoundedByTheRequestTimeout(t *testing.T) {
	out := make(chan []measurement.Measurement, 1)
	ctx, cancel := context.WithCancel(context.Background())
	poller := device.NewSensorPoller(device.Endpoint{Host: unreachableHost, Port: 502, UnitID: simUnitID},
		device.PollTiming{Interval: pollInterval, Timeout: requestTimeout}, out, logger.Discard())
	done := make(chan struct{})
	go func() { poller.Run(ctx); close(done) }()

	time.Sleep(pollInterval) // the poller is now trying to connect
	cancelledAt := time.Now()
	cancel()

	select {
	case <-done:
	case <-time.After(unreachableDeadline):
		t.Fatalf("Run still blocked %s after cancel: connecting is not bounded by the request timeout", unreachableDeadline)
	}
	if took := time.Since(cancelledAt); took > unreachableDeadline {
		t.Fatalf("Run took %s to stop", took)
	}
}
