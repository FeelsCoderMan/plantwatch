package polling_test

import (
	"testing"
	"time"

	"github.com/FeelsCoderMan/plantwatch/backend/internal/adapter/modbusclient"
	"github.com/FeelsCoderMan/plantwatch/backend/internal/domain/measurement"
	"github.com/FeelsCoderMan/plantwatch/backend/internal/testutil"
)

func TestSensor_FullChannelDropsInsteadOfBlocking(t *testing.T) {
	addr := testutil.StartSensorSimulator(t, simUnitID)
	out := make(chan []measurement.Measurement, 1)
	out <- []measurement.Measurement{} // placeholder: the channel starts full

	runPoller(t, modbusclient.Endpoint{Host: "127.0.0.1", Port: testutil.SplitPort(t, addr), UnitID: simUnitID, Timeout: requestTimeout}, out, sensorBoard())
	time.Sleep(fullFor) // several Polls happen while nobody reads

	<-out // make room
	freedAt := time.Now().UTC()
	got, ok := receive(out, 3*pollInterval)
	if !ok {
		t.Fatal("no batch after the channel had room again: the poller stopped")
	}
	// A blocked poller would now deliver the batch it was stuck on, measured
	// before freedAt. A dropping poller delivers a fresh one.
	if staleBy := freedAt.Sub(got[0].MeasuredAt); staleBy > pollInterval {
		t.Fatalf("batch measured %s before the channel freed up: the poller was blocked, not dropping", staleBy)
	}
}
