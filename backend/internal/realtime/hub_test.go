package realtime_test

import (
	"context"
	"testing"
	"time"

	"github.com/google/go-cmp/cmp"
	"github.com/google/go-cmp/cmp/cmpopts"

	"github.com/FeelsCoderMan/plantwatch/backend/internal/realtime"
)

func TestHub(t *testing.T) {
	tests := map[string]struct {
		queueSize   int
		readers     []string // subscribers that drain their queue after every publish
		idlers      []string // subscribers that never read until the end
		publishes   []string
		closeHub    bool
		wantGot     map[string][]string
		wantDropped map[string]bool
		wantErr     map[string]error // why each subscription ended; nil while it hasn't
	}{
		"every subscriber receives each publish": {
			queueSize: 4,
			readers:   []string{"tab 1", "tab 2", "tab 3"},
			publishes: []string{"m1", "m2"},
			wantGot: map[string][]string{
				"tab 1": {"m1", "m2"},
				"tab 2": {"m1", "m2"},
				"tab 3": {"m1", "m2"},
			},
			wantDropped: map[string]bool{"tab 1": false, "tab 2": false, "tab 3": false},
			wantErr:     map[string]error{"tab 1": nil, "tab 2": nil, "tab 3": nil},
		},
		// The dropped subscriber's queue is discarded, so it learns at once
		// instead of first working through messages it is too slow for.
		"a subscriber whose queue is full is dropped at once; others keep receiving": {
			queueSize:   2,
			readers:     []string{"fast"},
			idlers:      []string{"slow"},
			publishes:   []string{"m1", "m2", "m3", "m4"},
			wantGot:     map[string][]string{"fast": {"m1", "m2", "m3", "m4"}},
			wantDropped: map[string]bool{"fast": false, "slow": true},
			wantErr:     map[string]error{"fast": nil, "slow": realtime.ErrQueueFull},
		},
		"a full queue is not yet a dropped subscriber": {
			queueSize:   2,
			idlers:      []string{"slow"},
			publishes:   []string{"m1", "m2"},
			wantGot:     map[string][]string{"slow": {"m1", "m2"}},
			wantDropped: map[string]bool{"slow": false},
			wantErr:     map[string]error{"slow": nil},
		},
		"closing the hub ends every subscription": {
			queueSize:   4,
			readers:     []string{"tab 1"},
			idlers:      []string{"tab 2"},
			publishes:   []string{"m1"},
			closeHub:    true,
			wantGot:     map[string][]string{"tab 1": {"m1"}},
			wantDropped: map[string]bool{"tab 1": true, "tab 2": true},
			wantErr:     map[string]error{"tab 1": realtime.ErrHubClosed, "tab 2": realtime.ErrHubClosed},
		},
	}

	for name, tc := range tests {
		t.Run(name, func(t *testing.T) {
			hub := realtime.NewHub(tc.queueSize)
			readers := subscribeAll(hub, tc.readers)
			idlers := subscribeAll(hub, tc.idlers)

			got := map[string][]string{}
			dropped := map[string]bool{}
			for _, msg := range tc.publishes {
				publishWithin(t, hub, msg)
				drainInto(readers, got, dropped)
			}
			if tc.closeHub {
				hub.Close()
			}
			drainInto(readers, got, dropped)
			drainInto(idlers, got, dropped)

			if diff := cmp.Diff(tc.wantGot, got); diff != "" {
				t.Fatalf("received messages mismatch (-want +got):\n%s", diff)
			}
			if diff := cmp.Diff(tc.wantDropped, dropped); diff != "" {
				t.Fatalf("dropped subscribers mismatch (-want +got):\n%s", diff)
			}
			if diff := cmp.Diff(tc.wantErr, endReasons(readers, idlers), cmpopts.EquateErrors()); diff != "" {
				t.Fatalf("end reasons mismatch (-want +got):\n%s", diff)
			}
		})
	}
}

func TestHubUnsubscribe(t *testing.T) {
	hub := realtime.NewHub(4)
	gone := hub.Subscribe()
	stays := hub.Subscribe()

	hub.Unsubscribe(gone)
	hub.Unsubscribe(gone) // a second call is harmless
	publishWithin(t, hub, "m1")

	got := map[string][]string{}
	dropped := map[string]bool{}
	drainInto(map[string]*realtime.Subscription{"gone": gone, "stays": stays}, got, dropped)

	if diff := cmp.Diff(map[string][]string{"stays": {"m1"}}, got); diff != "" {
		t.Fatalf("received messages mismatch (-want +got):\n%s", diff)
	}
	if diff := cmp.Diff(map[string]bool{"gone": true, "stays": false}, dropped); diff != "" {
		t.Fatalf("ended subscriptions mismatch (-want +got):\n%s", diff)
	}
}

// endReasons collects Err() of every subscription.
func endReasons(groups ...map[string]*realtime.Subscription) map[string]error {
	reasons := map[string]error{}
	for _, subs := range groups {
		for name, sub := range subs {
			reasons[name] = sub.Err()
		}
	}
	return reasons
}

// subscribeAll subscribes one Subscription per name.
func subscribeAll(hub *realtime.Hub, names []string) map[string]*realtime.Subscription {
	subs := make(map[string]*realtime.Subscription, len(names))
	for _, n := range names {
		subs[n] = hub.Subscribe()
	}
	return subs
}

// publishWithin fails the test if Publish blocks: a stuck subscriber must
// never hold up the publisher.
func publishWithin(t *testing.T, hub *realtime.Hub, msg string) {
	t.Helper()
	done := make(chan struct{})
	go func() { hub.Publish([]byte(msg)); close(done) }()
	select {
	case <-done:
	case <-time.After(publishDeadline):
		t.Fatalf("Publish(%q) blocked", msg)
	}
}

// drainInto reads every message already queued for each subscription, and
// notes the ones whose channel has been closed.
func drainInto(subs map[string]*realtime.Subscription, got map[string][]string, dropped map[string]bool) {
	for name, sub := range subs {
		msgs, closed := drain(sub)
		if hasMessages(msgs) { // so a subscriber that got nothing has no entry
			got[name] = append(got[name], msgs...)
		}
		dropped[name] = closed
	}
}

// drain returns what is queued for sub without waiting, and whether its
// channel is closed.
func drain(sub *realtime.Subscription) (msgs []string, closed bool) {
	for {
		select {
		case msg, open := <-sub.Messages():
			if !open {
				return msgs, true
			}
			msgs = append(msgs, string(msg))
		default:
			return msgs, false
		}
	}
}

// hasMessages reports whether anything was received.
func hasMessages(msgs []string) bool {
	return len(msgs) > 0
}

func TestHubShutdown(t *testing.T) {
	tests := map[string]struct {
		holders int // subscribers that let go once their subscription ends
		stuck   int // subscribers that never let go
		wantErr error
	}{
		"returns once every subscriber has let go": {holders: 2, wantErr: nil},
		"nobody subscribed returns at once":        {wantErr: nil},
		"gives up when the deadline passes first":  {holders: 1, stuck: 1, wantErr: context.DeadlineExceeded},
	}

	for name, tc := range tests {
		t.Run(name, func(t *testing.T) {
			hub := realtime.NewHub(4)
			for range tc.holders {
				sub := hub.Subscribe()
				go func() {
					for range sub.Messages() { // until the subscription ends
					}
					hub.Unsubscribe(sub)
				}()
			}
			for range tc.stuck {
				hub.Subscribe()
			}
			ctx, cancel := context.WithTimeout(t.Context(), shutdownWait)
			defer cancel()

			err := hub.Shutdown(ctx)

			if diff := cmp.Diff(tc.wantErr, err, cmpopts.EquateErrors()); diff != "" {
				t.Fatalf("Shutdown error mismatch (-want +got):\n%s", diff)
			}
		})
	}
}
