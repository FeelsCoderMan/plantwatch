package simulator

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net"
	"sync"
	"time"
)

// FaultMode names how the proxy misbehaves.
type FaultMode string

// Fault is the misbehaviour currently injected for one Device. Delay is used
// only in FaultDelay mode.
type Fault struct {
	Mode  FaultMode
	Delay time.Duration
}

// FaultProxy is a proxy in front of one Device's Modbus server: it passes
// traffic through, or injects the current Fault into it: real bytes on the wire
// (ADR 0008). Requests are relayed as they are; responses frame by frame, so
// each can be dropped, held back or corrupted.
type FaultProxy struct {
	listenAddr   string
	upstreamAddr string

	mu    sync.Mutex
	fault Fault
	conns map[net.Conn]struct{} // open client connections, closed at shutdown
}

// NewFaultProxy returns a proxy listening on listenAddr for the Modbus server
// at upstreamAddr, with no Fault; call Run.
func NewFaultProxy(listenAddr, upstreamAddr string) *FaultProxy {
	return &FaultProxy{
		listenAddr:   listenAddr,
		upstreamAddr: upstreamAddr,
		fault:        Fault{Mode: FaultNone},
		conns:        map[net.Conn]struct{}{},
	}
}

// Fault returns the Fault currently injected.
func (p *FaultProxy) Fault() Fault {
	p.mu.Lock()
	defer p.mu.Unlock()
	return p.fault
}

// SetFault injects f from the next response on.
func (p *FaultProxy) SetFault(f Fault) {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.fault = f
}

// Run serves until ctx is cancelled, then closes every connection and waits
// for them to finish.
func (p *FaultProxy) Run(ctx context.Context) error {
	ln, err := (&net.ListenConfig{}).Listen(ctx, "tcp", p.listenAddr)
	if err != nil {
		return fmt.Errorf("fault proxy listen: %w", err)
	}
	stop := context.AfterFunc(ctx, func() {
		_ = ln.Close()
		p.mu.Lock()
		defer p.mu.Unlock()
		p.closeAll()
	})
	defer stop()

	var conns sync.WaitGroup
	defer conns.Wait()
	for {
		client, err := ln.Accept()
		if err != nil {
			if ctx.Err() != nil {
				return nil
			}
			return fmt.Errorf("fault proxy accept: %w", err)
		}
		conns.Go(func() { p.serve(ctx, client) })
	}
}

// serve relays one client connection. While the Fault is drop, the
// connection is closed at its first response, so a client never gets an answer.
func (p *FaultProxy) serve(ctx context.Context, client net.Conn) {
	defer func() { _ = client.Close() }()
	p.track(client)
	defer p.untrack(client)

	upstream, err := (&net.Dialer{}).DialContext(ctx, "tcp", p.upstreamAddr)
	if err != nil {
		return // the client sees its connection close
	}
	defer func() { _ = upstream.Close() }()

	var requests sync.WaitGroup
	requests.Go(func() {
		_, _ = io.Copy(upstream, client) // ends when either side closes
		_ = upstream.Close()
	})
	p.relayResponses(ctx, upstream, client)
	_ = client.Close()
	requests.Wait()
}

// relayResponses copies Modbus TCP frames from upstream to client one at a
// time, applying the Fault current when each frame arrives.
func (p *FaultProxy) relayResponses(ctx context.Context, upstream, client net.Conn) {
	for {
		frame, err := readFrame(upstream)
		if err != nil {
			return
		}
		f := p.Fault()
		switch f.Mode {
		case FaultDrop:
			return
		case FaultDelay:
			if !waitFor(ctx, f.Delay) {
				return
			}
		case FaultCorrupt:
			frame[functionCodeOffset] = corruptFunctionCode
		}
		if _, err := client.Write(frame); err != nil {
			return
		}
	}
}

// track registers an open client connection, to close at shutdown.
func (p *FaultProxy) track(c net.Conn) {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.conns[c] = struct{}{}
}

func (p *FaultProxy) untrack(c net.Conn) {
	p.mu.Lock()
	defer p.mu.Unlock()
	delete(p.conns, c)
}

// closeAll closes every open client connection. Callers hold p.mu.
func (p *FaultProxy) closeAll() {
	for c := range p.conns {
		_ = c.Close()
	}
}

// readFrame reads one Modbus TCP frame: the 7-byte MBAP header, whose length
// field counts the unit ID plus the PDU, then the PDU.
func readFrame(r io.Reader) ([]byte, error) {
	header := make([]byte, mbapHeaderLength)
	if _, err := io.ReadFull(r, header); err != nil {
		return nil, fmt.Errorf("read frame header: %w", err)
	}
	pduLength := int(header[mbapLengthOffset])<<8 | int(header[mbapLengthOffset+1]) - 1 // minus the unit ID
	if pduLength < 1 {
		return nil, errMalformedUpstream
	}
	frame := make([]byte, mbapHeaderLength+pduLength)
	copy(frame, header)
	if _, err := io.ReadFull(r, frame[mbapHeaderLength:]); err != nil {
		return nil, fmt.Errorf("read frame PDU: %w", err)
	}
	return frame, nil
}

// errMalformedUpstream means the Modbus server itself sent a bad frame.
var errMalformedUpstream = errors.New("malformed frame from the Modbus server")

// waitFor waits for d, or until ctx is done; false means ctx ended first.
func waitFor(ctx context.Context, d time.Duration) bool {
	t := time.NewTimer(d)
	defer t.Stop()
	select {
	case <-t.C:
		return true
	case <-ctx.Done():
		return false
	}
}
