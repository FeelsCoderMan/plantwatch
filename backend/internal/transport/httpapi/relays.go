package httpapi

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"strconv"
	"time"

	"github.com/gin-gonic/gin"

	"github.com/FeelsCoderMan/plantwatch/backend/internal/domain/access"
	"github.com/FeelsCoderMan/plantwatch/backend/internal/domain/audit"
	"github.com/FeelsCoderMan/plantwatch/backend/internal/domain/device"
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

// AutoControl knows which Channel, if any, Fan control currently drives.
type AutoControl interface {
	Controls(channel int) bool
}

type relays struct {
	switcher RelaySwitcher
	auto     AutoControl
	devices  DeviceReader
	labels   []string // Channel n's label at n-1
	events   EventRecorder
	access   Access
}

// RelaysDeps is what the relay endpoints are built from (a parameter object:
// every field is required).
type RelaysDeps struct {
	Switcher RelaySwitcher // switches Channels and knows their last states
	Devices  DeviceReader  // whether the card is Online
	Labels   []string      // Channel n's label at n-1
	Events   EventRecorder // where each switch is recorded
	Auto     AutoControl   // which Channel Fan control drives, if any
	Access   Access
}

// NewRelays returns the relay endpoints: reading every Channel, and
// switching one with read-back, each switch recorded as an Event. A Channel
// Fan control drives can't be switched by hand.
func NewRelays(d RelaysDeps) HandlerGroup {
	return relays{switcher: d.Switcher, auto: d.Auto, devices: d.Devices, labels: d.Labels, events: d.Events, access: d.Access}
}

// RegisterHandler mounts GET /api/relays (read:relay) and
// POST /api/relays/{channel} (write:relay).
func (r relays) RegisterHandler(router gin.IRouter) {
	g := router.Group("/api/relays")
	g.GET("", r.access.Require(access.ReadRelay), r.list)
	g.POST("/:channel", r.access.Require(access.WriteRelay), r.switchChannel)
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
	if !known || !isOnline(r.devices, device.RelayCard) {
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
	actor := audit.User(identityOf(c).Username)
	if r.auto.Controls(channel) {
		recordErr := r.record(auditCtx, audit.RelaySwitchFailed(time.Now().UTC(), actor, channel, label, wanted, string(codeAutoControlActive)))
		respondErr(c, apperror.Conflict(apperror.Problem{Code: codeAutoControlActive}, recordErr))
		return
	}
	on, err := r.switcher.Switch(ctx, channel, wanted)
	if errors.Is(err, device.ErrNoSuchChannel) {
		respond(c, http.StatusNotFound, nil, err)
		return
	}
	if err != nil {
		code := apperror.Code(device.SwitchErrorCode(err))
		recordErr := r.record(auditCtx, audit.RelaySwitchFailed(time.Now().UTC(), actor, channel, label, wanted, string(code)))
		respondErr(c, apperror.DeviceFailed(apperror.Problem{Code: code}, errors.Join(err, recordErr)))
		return
	}
	// The relay has switched whatever happens to its audit record: answer the
	// confirmed state, and let the request's log record carry a storing failure.
	confirmed := channelResponse{Channel: channel, Label: label, On: &on}
	recordErr := r.record(auditCtx, audit.RelaySwitched(time.Now().UTC(), actor, channel, label, on))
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

// record stores one relay Event; the request's log record carries a failure.
func (r relays) record(ctx context.Context, e audit.Event) error {
	_, err := r.events.Record(ctx, e)
	return err
}

// channelResponse is one Channel as the API shows it; On is null when unknown.
type channelResponse struct {
	Channel int    `json:"channel"`
	Label   string `json:"label"`
	On      *bool  `json:"on"`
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

// isOnline reports whether d is currently Online.
func isOnline(devices DeviceReader, d device.Device) bool {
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
