package polling_test

import (
	"context"
	"io"
	"net"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/FeelsCoderMan/plantwatch/backend/internal/adapter/modbusclient"
	"github.com/FeelsCoderMan/plantwatch/backend/internal/domain/measurement"
	"github.com/FeelsCoderMan/plantwatch/backend/internal/pkg/logger"
	"github.com/FeelsCoderMan/plantwatch/backend/internal/service/polling"
	"github.com/FeelsCoderMan/plantwatch/backend/internal/testutil"
)

func TestSensor_StopsAndClosesItsConnectionOnCancel(t *testing.T) {
	simAddr := testutil.StartSensorSimulator(t, simUnitID)
	proxyAddr, openConns := startCountingProxy(t, simAddr)
	out := make(chan []measurement.Measurement, 1)
	ctx, cancel := context.WithCancel(context.Background())
	poller := polling.NewSensor(polling.SensorDeps{Client: modbusclient.NewSensor(modbusclient.Endpoint{Host: "127.0.0.1", Port: testutil.SplitPort(t, proxyAddr), UnitID: simUnitID, Timeout: requestTimeout}), Interval: pollInterval, Out: out, Temperatures: polling.DiscardTemperatures, Board: sensorBoard(), Log: logger.Discard()})
	done := make(chan struct{})
	go func() { poller.Run(ctx); close(done) }()
	t.Cleanup(func() { cancel(); <-done }) // even if the test fails early; before the proxy's cleanup

	if _, ok := receive(out, 3*pollInterval); !ok {
		t.Fatal("poller never delivered a batch")
	}
	// The reachability probe's own short connection may still be closing.
	waitFor(t, shutdownDeadline, func() bool { return openConns() == 1 }, "while polling: want exactly 1 open connection")

	cancel()
	select {
	case <-done:
	case <-time.After(shutdownDeadline):
		t.Fatalf("Run did not return within %s of cancel", shutdownDeadline)
	}
	waitFor(t, shutdownDeadline, func() bool { return openConns() == 0 }, "connection still open after Run returned")
}

// startCountingProxy forwards TCP connections to target and reports how many
// client connections are currently open, so a test can see the poller close.
func startCountingProxy(t *testing.T, target string) (addr string, openConns func() int) {
	t.Helper()
	ln, err := (&net.ListenConfig{}).Listen(t.Context(), "tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("proxy listen: %v", err)
	}
	var open atomic.Int32
	var wg sync.WaitGroup
	wg.Go(func() {
		for {
			client, err := ln.Accept()
			if err != nil {
				return
			}
			open.Add(1)
			wg.Go(func() {
				defer open.Add(-1)
				pipe(t, client, target)
			})
		}
	})
	t.Cleanup(func() { _ = ln.Close(); wg.Wait() })
	return ln.Addr().String(), func() int { return int(open.Load()) }
}

// pipe copies bytes both ways between client and a new connection to target
// until the client hangs up.
func pipe(t *testing.T, client net.Conn, target string) {
	defer func() { _ = client.Close() }()
	server, err := (&net.Dialer{}).DialContext(t.Context(), "tcp", target)
	if err != nil {
		return
	}
	defer func() { _ = server.Close() }()
	go func() { _, _ = io.Copy(server, client); _ = server.Close() }()
	_, _ = io.Copy(client, server)
}

// waitFor polls cond until it holds or wait elapses.
func waitFor(t *testing.T, wait time.Duration, cond func() bool, failure string) {
	t.Helper()
	deadline := time.Now().Add(wait)
	for time.Now().Before(deadline) {
		if cond() {
			return
		}
		time.Sleep(10 * time.Millisecond)
	}
	t.Fatal(failure)
}
