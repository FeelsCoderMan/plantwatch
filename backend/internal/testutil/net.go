// Package testutil is test-only support shared across packages (a throwaway
// Postgres, an in-process Simulator, free ports). Only test files import it.
package testutil

import (
	"net"
	"strconv"
	"testing"
	"time"
)

// FreeAddr returns a local address with a currently unused port.
func FreeAddr(t *testing.T) string {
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

// WaitUntilListening blocks until addr accepts TCP connections, failing the
// test if it never does.
func WaitUntilListening(t *testing.T, addr string) {
	t.Helper()
	deadline := time.Now().Add(listenDeadline)
	for time.Now().Before(deadline) {
		conn, err := (&net.Dialer{Timeout: dialTimeout}).DialContext(t.Context(), "tcp", addr)
		if err == nil {
			_ = conn.Close()
			return
		}
		time.Sleep(dialRetry)
	}
	t.Fatalf("nothing listened on %s within %s", addr, listenDeadline)
}

// SplitPort returns addr's port as a number.
func SplitPort(t *testing.T, addr string) int {
	t.Helper()
	_, port, err := net.SplitHostPort(addr)
	if err != nil {
		t.Fatalf("split %q: %v", addr, err)
	}
	n, err := strconv.Atoi(port)
	if err != nil {
		t.Fatalf("port %q: %v", port, err)
	}
	return n
}
