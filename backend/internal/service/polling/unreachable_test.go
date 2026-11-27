package polling_test

import (
	"context"
	"testing"
	"time"

	"github.com/google/go-cmp/cmp"

	"github.com/FeelsCoderMan/plantwatch/backend/internal/adapter/modbusclient"
	"github.com/FeelsCoderMan/plantwatch/backend/internal/domain/device"
	"github.com/FeelsCoderMan/plantwatch/backend/internal/domain/measurement"
	"github.com/FeelsCoderMan/plantwatch/backend/internal/pkg/logger"
	"github.com/FeelsCoderMan/plantwatch/backend/internal/service/polling"
)

func TestSensor_UnreachableDeviceIsBoundedByTheRequestTimeout(t *testing.T) {
	out := make(chan []measurement.Measurement, 1)
	ctx, cancel := context.WithCancel(context.Background())
	poller := polling.NewSensor(polling.SensorDeps{Client: modbusclient.NewSensor(modbusclient.Endpoint{Host: unreachableHost, Port: 502, UnitID: simUnitID, Timeout: requestTimeout}), Interval: pollInterval, Out: out, Temperatures: polling.DiscardTemperatures, Board: sensorBoard(), Log: logger.Discard()})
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

// A Poll cut short by shutdown says nothing about the Device: it is not
// recorded, so stopping the backend never reports a Device as Degraded.
func TestSensor_ShutdownMidPollIsNotAFailure(t *testing.T) {
	transitions := &recordingPublisher{}
	board := polling.NewStatusBoard([]device.Device{device.Sensor}, transitions, nopJournal{}, logger.Discard())
	out := make(chan []measurement.Measurement, 1)
	ctx, cancel := context.WithCancel(context.Background())
	poller := polling.NewSensor(polling.SensorDeps{Client: modbusclient.NewSensor(modbusclient.Endpoint{Host: unreachableHost, Port: 502, UnitID: simUnitID, Timeout: requestTimeout}), Interval: pollInterval, Out: out, Temperatures: polling.DiscardTemperatures, Board: board, Log: logger.Discard()})
	done := make(chan struct{})
	go func() { poller.Run(ctx); close(done) }()

	time.Sleep(requestTimeout / 4) // mid-connect: the first Poll hasn't failed on its own yet
	cancel()
	<-done

	if diff := cmp.Diff([]device.Status(nil), transitions.statuses()); diff != "" {
		t.Fatalf("shutdown reported status changes (-want +got):\n%s", diff)
	}
	if diff := cmp.Diff(device.StatusUnknown, sensorHealth(t, board).Status); diff != "" {
		t.Fatalf("status mismatch (-want +got):\n%s", diff)
	}
}
