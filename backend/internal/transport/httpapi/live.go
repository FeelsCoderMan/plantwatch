package httpapi

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"slices"
	"time"

	"github.com/coder/websocket"
	"github.com/gin-gonic/gin"

	"github.com/FeelsCoderMan/plantwatch/backend/internal/domain/access"
	"github.com/FeelsCoderMan/plantwatch/backend/internal/domain/audit"
	"github.com/FeelsCoderMan/plantwatch/backend/internal/domain/control"
	"github.com/FeelsCoderMan/plantwatch/backend/internal/domain/device"
	"github.com/FeelsCoderMan/plantwatch/backend/internal/domain/measurement"
	"github.com/FeelsCoderMan/plantwatch/backend/internal/transport/livehub"
)

// LiveSource hands each live connection its own stream of messages.
type LiveSource interface {
	Subscribe() *livehub.Subscription
	Unsubscribe(sub *livehub.Subscription)
}

// BytePublisher sends one encoded message to every live connection.
type BytePublisher interface {
	Publish(msg []byte)
}

type live struct {
	source LiveSource
	access Access
}

// NewLive returns the live endpoint, GET /api/ws: a WebSocket that forwards
// each message from source that its session may read.
func NewLive(source LiveSource, access Access) HandlerGroup {
	return live{source: source, access: access}
}

// RegisterHandler mounts the WebSocket at /api/ws, needing any one read
// Capability whose messages it carries (liveNeeds). The session is checked
// before the upgrade.
func (l live) RegisterHandler(r gin.IRouter) {
	r.GET("/api/ws", l.access.RequireAny(liveCapabilities()...), l.stream)
}

// LivePublisher encodes each live message once and hands the bytes to every
// live connection. Each message's data is shaped like the matching REST answer.
type LivePublisher struct {
	out         BytePublisher
	relayLabels []string // Channel n's label at n-1, for relay_states
}

// NewLivePublisher returns a LivePublisher sending to out; relayLabels name
// the relay card's Channels in relay_states messages.
func NewLivePublisher(out BytePublisher, relayLabels []string) *LivePublisher {
	return &LivePublisher{out: out, relayLabels: relayLabels}
}

// Publish sends batch as {"type":"measurements","data":[…]}.
func (p *LivePublisher) Publish(batch []measurement.Measurement) error {
	return p.send(liveTypeMeasurements, toMeasurementResponses(batch))
}

// PublishStatus sends a Device's new health as {"type":"device_status","data":{…}}.
func (p *LivePublisher) PublishStatus(h device.Health) error {
	return p.send(liveTypeDeviceStatus, toDeviceResponse(h))
}

// PublishEvent sends a newly stored Event as {"type":"event","data":{…}}.
func (p *LivePublisher) PublishEvent(e audit.Event) error {
	return p.send(liveTypeEvent, toEventResponse(e))
}

// PublishRelayStates sends the relay card's Channel states as
// {"type":"relay_states","data":[…]}, shaped like GET /api/relays; nil
// states (the card isn't answering) send every state as null.
func (p *LivePublisher) PublishRelayStates(states []bool) error {
	return p.send(liveTypeRelayStates, toChannels(p.relayLabels, states))
}

// PublishFanControl sends one rule's saved settings as
// {"type":"fan_control","data":{…}}, shaped like one item of GET /api/fan-control.
func (p *LivePublisher) PublishFanControl(r control.SavedRule) error {
	return p.send(liveTypeFanControl, toFanControlResponse(r))
}

// send encodes one message and publishes it.
func (p *LivePublisher) send(typ string, data any) error {
	msg, err := json.Marshal(liveMessage{Type: typ, Data: data})
	if err != nil {
		return fmt.Errorf("encode live %s: %w", typ, err)
	}
	p.out.Publish(msg)
	return nil
}

// stream upgrades the request and forwards messages until the client leaves
// or its subscription ends. The request's one http_request record (status
// 101) covers the connection; a client dropped for being too slow makes it a
// warning carrying the reason.
func (l live) stream(c *gin.Context) {
	conn, err := websocket.Accept(c.Writer, c.Request, nil)
	if err != nil {
		recordError(c, err) // Accept has already answered the failed handshake
		return
	}
	sub := l.source.Subscribe()
	defer l.source.Unsubscribe(sub) // after the connection is closed: Shutdown waits for this
	recordError(c, forward(c.Request.Context(), conn, sub, identityOf(c)))
}

// forward writes each message from sub that id may read to conn until one
// side ends it. A client that fell behind or can't take a write in time is
// cut off at once (it reconnects and back-fills) and the reason returned; at
// shutdown the connection is closed politely as "going away"; when the
// session expires, with closeSessionExpired, so the console asks the
// operator to sign in.
func forward(ctx context.Context, conn *websocket.Conn, sub *livehub.Subscription, id access.Identity) error {
	ctx = conn.CloseRead(ctx) // we never read data; this answers pings and notices the client closing
	expiry := time.NewTimer(time.Until(id.ExpiresAt))
	defer expiry.Stop()
	for {
		select {
		case <-ctx.Done():
			_ = conn.CloseNow() // the client has gone; nothing to say
			return nil
		case <-expiry.C:
			_ = conn.Close(closeSessionExpired, "") // the code says why (rule 8: no prose)
			return nil
		case msg, open := <-sub.Messages():
			if !open {
				return closeEnded(conn, sub.Err())
			}
			if !mayRead(id, msg) {
				continue
			}
			if err := writeWithin(ctx, conn, msg); err != nil {
				_ = conn.CloseNow()
				return writeFailure(ctx, err)
			}
		}
	}
}

// mayRead reports whether id holds the Capability msg's type needs. A
// message whose type can't be read, or isn't in liveNeeds, goes to no one.
func mayRead(id access.Identity, msg []byte) bool {
	var head struct {
		Type string `json:"type"`
	}
	if err := json.Unmarshal(msg, &head); err != nil {
		return false
	}
	need, known := liveNeeds[head.Type]
	return known && id.Can(need)
}

// liveCapabilities lists each Capability in liveNeeds once, sorted.
func liveCapabilities() []access.Capability {
	return slices.Compact(slices.Sorted(maps.Values(liveNeeds)))
}

// closeEnded closes conn once its subscription has ended, for reason.
func closeEnded(conn *websocket.Conn, reason error) error {
	if errors.Is(reason, livehub.ErrQueueFull) {
		_ = conn.CloseNow() // it can't keep up, so it won't read a close frame either
		return fmt.Errorf("live client dropped: %w", reason)
	}
	_ = conn.Close(websocket.StatusGoingAway, "") // shutdown: an error here only means the client is gone
	return nil
}

// writeFailure is the error to log for a failed write: why the client was
// cut off when the write ran out of time, none when the client simply left.
// (A timed-out write also closes the connection, cancelling ctx, so the
// deadline is checked first.)
func writeFailure(ctx context.Context, err error) error {
	if isCutOff(ctx, err) {
		return fmt.Errorf("live client dropped: write: %w", err)
	}
	return nil
}

// isCutOff reports whether a failed write was the server giving up on the
// client, rather than the client having left.
func isCutOff(ctx context.Context, err error) bool {
	return errors.Is(err, context.DeadlineExceeded) || ctx.Err() == nil
}

// writeWithin writes one text message, giving up after liveWriteTimeout.
func writeWithin(ctx context.Context, conn *websocket.Conn, msg []byte) error {
	ctx, cancel := context.WithTimeout(ctx, liveWriteTimeout)
	defer cancel()
	return conn.Write(ctx, websocket.MessageText, msg)
}

// liveMessage is one message on the live stream; Type says what Data holds.
type liveMessage struct {
	Type string `json:"type"`
	Data any    `json:"data"`
}
