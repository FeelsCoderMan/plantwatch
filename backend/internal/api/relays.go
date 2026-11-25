package api

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"strconv"
	"time"

	"github.com/gin-gonic/gin"

	"github.com/FeelsCoderMan/plantwatch/backend/internal/audit"
	"github.com/FeelsCoderMan/plantwatch/backend/internal/auth"
	"github.com/FeelsCoderMan/plantwatch/backend/internal/device"
	"github.com/FeelsCoderMan/plantwatch/backend/internal/measurement"
	"github.com/FeelsCoderMan/plantwatch/backend/internal/pkg/apperror"
)

// RelaySwitcher switches the relay card's Channels and knows their last
// read states (Channel 1 first).
type RelaySwitcher interface {
	Switch(ctx context.Context, channel int, on bool) (bool, error)
	States() (states []bool, known bool)
}

// EventRecorder stores an Event now (an operator action's audit record).
type EventRecorder interface {
	Record(ctx context.Context, e audit.Event) (audit.Event, error)
}

type relays struct {
	switcher RelaySwitcher
	devices  DeviceReader
	labels   []string // Channel n's label at n-1
	events   EventRecorder
	access   Access
}

// NewRelays returns the relay endpoints: reading every Channel, and
// switching one with read-back, each switch recorded as an Event.
func NewRelays(switcher RelaySwitcher, devices DeviceReader, labels []string, journal EventRecorder, access Access) HandlerGroup {
	return relays{switcher: switcher, devices: devices, labels: labels, events: journal, access: access}
}

// RegisterHandler mounts GET /api/relays (read:relay) and
// POST /api/relays/{channel} (write:relay).
func (r relays) RegisterHandler(router gin.IRouter) {
	g := router.Group("/api/relays")
	g.GET("", r.access.Require(auth.ReadRelay), r.list)
	g.POST("/:channel", r.access.Require(auth.WriteRelay), r.switchChannel)
}

// list answers every Channel's last read state; unknown (null) while the
// card isn't Online, never a stale guess.
func (r relays) list(c *gin.Context) {
	respond(c, http.StatusOK, toChannels(r.labels, r.trustedStates()), nil)
}

// trustedStates are the last read states while the card is Online, else nil
// (unknown): a card that isn't answering can't vouch for them.
func (r relays) trustedStates() []bool {
	states, known := r.switcher.States()
	if !known || !isOnline(r.devices, measurement.DeviceRelayCard) {
		return nil
	}
	return states
}

// switchChannel switches one Channel and answers only the confirmed state.
// Either way the attempt is recorded as an Event naming the Actor.
func (r relays) switchChannel(c *gin.Context) {
	channel, label, ok := r.channel(c.Param("channel"))
	if !ok {
		respond(c, http.StatusNotFound, nil, nil)
		return
	}
	wanted, err := parseSwitch(c)
	if err != nil {
		respondErr(c, err)
		return
	}
	ctx := c.Request.Context()
	auditCtx, cancel := auditContext(ctx) // the Event is stored even if the caller gives up
	defer cancel()
	actor := identityOf(c).Username
	on, err := r.switcher.Switch(ctx, channel, wanted)
	if errors.Is(err, device.ErrNoSuchChannel) {
		respond(c, http.StatusNotFound, nil, err)
		return
	}
	if err != nil {
		code := relayErrorCode(err)
		recordErr := r.record(auditCtx, actor, audit.RelaySwitchFailed, switchFailedDetails{Channel: channel, Label: label, Wanted: wanted, ErrorCode: code})
		respondErr(c, apperror.DeviceFailed(apperror.Problem{Code: code}, errors.Join(err, recordErr)))
		return
	}
	// The relay has switched whatever happens to its audit record: answer the
	// confirmed state, and let the request's log record carry a storing failure.
	confirmed := channelResponse{Channel: channel, Label: label, On: &on}
	recordErr := r.record(auditCtx, actor, audit.RelaySwitched, confirmed)
	respond(c, http.StatusOK, confirmed, recordErr)
}

// auditContext is ctx without its cancellation, bounded by auditTimeout: an
// action that happened is recorded whether or not its caller still waits.
func auditContext(ctx context.Context) (context.Context, context.CancelFunc) {
	return context.WithTimeout(context.WithoutCancel(ctx), auditTimeout)
}

// channel parses a Channel number and finds its label; ok is false for
// anything the card doesn't have.
func (r relays) channel(param string) (int, string, bool) {
	n, err := strconv.Atoi(param)
	if err != nil || !r.hasChannel(n) {
		return 0, "", false
	}
	return n, r.labels[n-1], true
}

// hasChannel reports whether the card has Channel n (1..labels).
func (r relays) hasChannel(n int) bool {
	return n >= 1 && n <= len(r.labels)
}

// record stores one relay Event by actor.
func (r relays) record(ctx context.Context, actor string, typ audit.Type, details any) error {
	body, err := json.Marshal(details)
	if err != nil {
		return fmt.Errorf("encode %s details: %w", typ, err)
	}
	_, err = r.events.Record(ctx, audit.Event{
		At: time.Now().UTC(), Type: typ, Actor: actor, Device: measurement.DeviceRelayCard, Details: body,
	})
	return err
}

// channelResponse is one Channel as the API shows it; On is null when unknown.
type channelResponse struct {
	Channel int    `json:"channel"`
	Label   string `json:"label"`
	On      *bool  `json:"on"`
}

// switchFailedDetails is a relay_switch_failed Event's details.
type switchFailedDetails struct {
	Channel   int           `json:"channel"`
	Label     string        `json:"label"`
	Wanted    bool          `json:"wanted"`
	ErrorCode apperror.Code `json:"error_code"`
}

// switchRequest is a POST body; On is a pointer to tell "absent" from false.
type switchRequest struct {
	On *bool `json:"on"`
}

// parseSwitch reads the wanted state.
func parseSwitch(c *gin.Context) (bool, error) {
	var req switchRequest
	body := http.MaxBytesReader(c.Writer, c.Request.Body, maxCommandBytes)
	if err := json.NewDecoder(body).Decode(&req); err != nil {
		return false, apperror.InvalidIf(&apperror.Problem{Code: codeInvalidJSON})
	}
	if req.On == nil {
		return false, apperror.InvalidIf(&apperror.Problem{Field: fieldOn, Code: codeRequired})
	}
	return *req.On, nil
}

// relayErrorCode names why a switch failed, for the client.
func relayErrorCode(err error) apperror.Code {
	switch {
	case errors.Is(err, device.ErrRelayRejected):
		return codeRelayRejected
	case errors.Is(err, device.ErrReadbackMismatch):
		return codeReadbackMismatch
	default:
		return codeRelayUnreachable
	}
}

// isOnline reports whether d is currently Online.
func isOnline(devices DeviceReader, d measurement.Device) bool {
	for _, h := range devices.All() {
		if h.Device == d {
			return h.Status == device.StatusOnline
		}
	}
	return false
}

// toChannels pairs each label with its Channel's state; with no states
// (nil: unknown) every state is null.
func toChannels(labels []string, states []bool) []channelResponse {
	out := make([]channelResponse, len(labels))
	for i, label := range labels {
		out[i] = channelResponse{Channel: i + 1, Label: label, On: stateAt(states, i)}
	}
	return out
}

// stateAt is the state at index i, or nil when it isn't known.
func stateAt(states []bool, i int) *bool {
	if i >= len(states) {
		return nil
	}
	on := states[i]
	return &on
}
