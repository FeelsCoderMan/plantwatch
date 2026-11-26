// Package livehub is the transport that fans live messages out to every
// connected console. It moves opaque bytes and knows nothing of HTTP,
// WebSockets or Measurements.
package livehub

import (
	"context"
	"errors"
	"fmt"
	"sync"
)

// Why a Subscription ended (Subscription.Err).
var (
	ErrQueueFull = errors.New("subscriber fell behind: its queue was full") // dropped by Publish
	ErrHubClosed = errors.New("hub closed")                                 // ended by Close
)

// Hub delivers every published message to every current Subscription.
// Publish never waits for a subscriber: a Subscription whose queue is full
// is dropped instead. An ended Subscription's queue is discarded and its
// channel closed, so its reader learns at once.
type Hub struct {
	queueSize int

	mu      sync.Mutex
	subs    map[*Subscription]struct{} // current: receiving messages
	held    int                        // subscribed and not yet unsubscribed by their holder
	closed  bool
	drained chan struct{} // closed once the Hub is closed and nothing is held
}

// Subscription is one subscriber's queue of messages.
type Subscription struct {
	hub      *Hub
	messages chan []byte
	err      error // guarded by hub.mu
	released bool  // guarded by hub.mu: the holder has unsubscribed
}

// NewHub returns a Hub giving each Subscription a queue of queueSize messages.
func NewHub(queueSize int) *Hub {
	return &Hub{queueSize: queueSize, subs: map[*Subscription]struct{}{}, drained: make(chan struct{})}
}

// Messages yields the subscriber's messages in publish order. It is closed
// when the subscriber is dropped, unsubscribed, or the Hub is closed.
func (s *Subscription) Messages() <-chan []byte {
	return s.messages
}

// Err says why the Subscription ended: ErrQueueFull or ErrHubClosed. It is
// nil while the Subscription is current, and after the subscriber's own
// Unsubscribe.
func (s *Subscription) Err() error {
	s.hub.mu.Lock()
	defer s.hub.mu.Unlock()
	return s.err
}

// Subscribe adds a subscriber. On a closed Hub the Subscription is already ended.
func (h *Hub) Subscribe() *Subscription {
	sub := &Subscription{hub: h, messages: make(chan []byte, h.queueSize)}
	h.mu.Lock()
	defer h.mu.Unlock()
	if h.closed {
		sub.err = ErrHubClosed
		sub.released = true // nothing for Shutdown to wait for
		close(sub.messages)
		return sub
	}
	h.subs[sub] = struct{}{}
	h.held++
	return sub
}

// Unsubscribe removes sub and closes its channel; calling it again is
// harmless. The holder must call it once done with sub, even after sub has
// ended, so Shutdown knows the holder has finished.
func (h *Hub) Unsubscribe(sub *Subscription) {
	h.mu.Lock()
	defer h.mu.Unlock()
	h.end(sub, nil)
	if !sub.released {
		sub.released = true
		h.held--
		h.signalIfDrained()
	}
}

// Publish queues msg for every subscriber, dropping any whose queue is full.
// msg is shared, not copied: nobody may modify it afterwards.
func (h *Hub) Publish(msg []byte) {
	h.mu.Lock()
	defer h.mu.Unlock()
	for sub := range h.subs {
		if !offer(sub, msg) {
			h.end(sub, ErrQueueFull)
		}
	}
}

// Subscribers reports how many Subscriptions are current: lets a caller
// know a subscriber is in place (tests wait on it), and suits a
// connected-consoles gauge.
func (h *Hub) Subscribers() int {
	h.mu.Lock()
	defer h.mu.Unlock()
	return len(h.subs)
}

// Close ends every Subscription, and any made later, without waiting.
func (h *Hub) Close() {
	h.mu.Lock()
	defer h.mu.Unlock()
	h.closed = true
	for sub := range h.subs {
		h.end(sub, ErrHubClosed)
	}
	h.signalIfDrained()
}

// Shutdown closes the Hub, then waits until every holder has unsubscribed
// (for a WebSocket: has closed its connection), or until ctx is done.
func (h *Hub) Shutdown(ctx context.Context) error {
	h.Close()
	select {
	case <-h.drained:
		return nil
	case <-ctx.Done():
		return fmt.Errorf("hub shutdown: %w", ctx.Err())
	}
}

// signalIfDrained closes drained once the Hub is closed and nothing is held,
// once. Callers hold h.mu.
func (h *Hub) signalIfDrained() {
	if h.isDrained() && !isClosed(h.drained) {
		close(h.drained)
	}
}

// isDrained reports whether the Hub is closed and no holder is left. Callers hold h.mu.
func (h *Hub) isDrained() bool {
	return h.closed && h.held == 0
}

// isClosed reports whether ch has been closed, without waiting.
func isClosed(ch chan struct{}) bool {
	select {
	case <-ch:
		return true
	default:
		return false
	}
}

// end removes sub, discards what is still queued for it, records why, and
// closes its channel, once. Callers hold h.mu; the Hub is the only sender, so
// nothing can be queued after the discard.
func (h *Hub) end(sub *Subscription, reason error) {
	if _, ok := h.subs[sub]; !ok {
		return
	}
	delete(h.subs, sub)
	discardQueued(sub)
	sub.err = reason
	close(sub.messages)
}

// discardQueued empties sub's queue without waiting.
func discardQueued(sub *Subscription) {
	for {
		select {
		case <-sub.messages:
		default:
			return
		}
	}
}

// offer queues msg for sub without waiting; false means the queue is full.
func offer(sub *Subscription, msg []byte) bool {
	select {
	case sub.messages <- msg:
		return true
	default:
		return false
	}
}
