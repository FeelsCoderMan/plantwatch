package server_test

import (
	"context"
	"net"
	"net/http"
	"testing"
	"time"

	"github.com/google/go-cmp/cmp"

	"github.com/FeelsCoderMan/plantwatch/backend/internal/server"
)

func TestRun(t *testing.T) {
	tests := map[string]struct {
		addr           string // "" = a free local port
		inFlight       bool   // cancel while a slow request is being served
		cancel         bool   // cancel the context after the server starts
		wantErr        bool
		wantSlowStatus int // status the in-flight request must still receive
	}{
		"returns cleanly after context cancel": {
			cancel: true,
		},
		"drains in-flight request before returning": {
			cancel: true, inFlight: true, wantSlowStatus: http.StatusOK,
		},
		"returns listen error immediately": {
			addr: "not-an-address", wantErr: true,
		},
	}

	for name, tc := range tests {
		t.Run(name, func(t *testing.T) {
			addr := tc.addr
			if addr == "" {
				addr = freeAddr(t)
			}
			ctx, cancel := context.WithCancel(t.Context())
			defer cancel()
			srv := &http.Server{Addr: addr, Handler: slowHandler(), ReadHeaderTimeout: time.Second}

			done := make(chan error, 1)
			go func() { done <- server.Run(ctx, srv, shutdownTimeout) }()

			slowStatus := make(chan int, 1)
			if tc.cancel {
				waitUntilListening(t, addr)
			}
			if tc.inFlight {
				go func() { slowStatus <- get(addr) }()
				time.Sleep(slowRequest / 3) // the request is now being handled
			}
			cancelledAt := time.Now()
			if tc.cancel {
				cancel()
			}

			err := waitForReturn(t, done)

			if diff := cmp.Diff(tc.wantErr, err != nil); diff != "" {
				t.Fatalf("error mismatch (-want +got):\n%s\nerr: %v", diff, err)
			}
			if took := time.Since(cancelledAt); took > shutdownTimeout+returnMargin {
				t.Fatalf("Run took %s after cancel; want at most %s", took, shutdownTimeout+returnMargin)
			}
			if tc.inFlight {
				if diff := cmp.Diff(tc.wantSlowStatus, <-slowStatus); diff != "" {
					t.Fatalf("in-flight request status mismatch (-want +got):\n%s", diff)
				}
			}
		})
	}
}

// slowHandler answers every request with 200 after slowRequest.
func slowHandler() http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		time.Sleep(slowRequest)
		w.WriteHeader(http.StatusOK)
	})
}

// freeAddr returns a local address with a currently unused port.
func freeAddr(t *testing.T) string {
	t.Helper()
	ln, err := (&net.ListenConfig{}).Listen(t.Context(), "tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("find free port: %v", err)
	}
	addr := ln.Addr().String()
	if err := ln.Close(); err != nil {
		t.Fatalf("release free port: %v", err)
	}
	return addr
}

// waitUntilListening blocks until addr accepts TCP connections.
func waitUntilListening(t *testing.T, addr string) {
	t.Helper()
	deadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) {
		conn, err := (&net.Dialer{Timeout: 50 * time.Millisecond}).DialContext(t.Context(), "tcp", addr)
		if err == nil {
			_ = conn.Close()
			return
		}
		time.Sleep(10 * time.Millisecond)
	}
	t.Fatalf("server never listened on %s", addr)
}

// get issues GET / and returns the status, or 0 if the request failed.
func get(addr string) int {
	req, err := http.NewRequestWithContext(context.Background(), http.MethodGet, "http://"+addr+"/", nil)
	if err != nil {
		return 0
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return 0
	}
	_ = resp.Body.Close()
	return resp.StatusCode
}

// waitForReturn waits for Run's result, failing the test if it never returns.
func waitForReturn(t *testing.T, done <-chan error) error {
	t.Helper()
	select {
	case err := <-done:
		return err
	case <-time.After(shutdownTimeout + 2*returnMargin):
		t.Fatal("Run did not return")
		return nil
	}
}
