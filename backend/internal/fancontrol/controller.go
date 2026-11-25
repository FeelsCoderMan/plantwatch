package fancontrol

import (
	"context"
	"sync"
	"time"

	"github.com/FeelsCoderMan/plantwatch/backend/internal/audit"
	"github.com/FeelsCoderMan/plantwatch/backend/internal/device"
	"github.com/FeelsCoderMan/plantwatch/backend/internal/measurement"
	"github.com/FeelsCoderMan/plantwatch/backend/internal/pkg/logger"
	"github.com/FeelsCoderMan/plantwatch/backend/internal/registers"
)

// Mode is whether Fan control drives the fan (Auto) or only people do (Manual).
type Mode string

// Settings is Fan control's Mode and Band.
type Settings struct {
	Mode Mode
	Band Band
}

// Fan is the relay card Channel Fan control drives.
type Fan struct {
	Channel int // 1-based
	Label   string
}

// Card is the relay card as Fan control sees it: the confirmed states (not
// known while the card isn't answering) and a switch confirmed by read-back.
type Card interface {
	States() (states []bool, known bool)
	Switch(ctx context.Context, channel int, on bool) (bool, error)
}

// CardStatus says whether the relay card is Online (its Device status).
type CardStatus interface {
	IsOnline() bool
}

// Controller is Fan control at work: it keeps the latest temperature and the
// Settings, and on every fresh reading or Settings change decides and, in
// Auto, switches the fan. Calls are serialised: one lock is held through a
// switch (bounded by the relay card's request timeouts), so Controls, and
// with it a manual switch of any Channel, may wait that long. The relay
// card carries out one command at a time anyway, so nothing is lost.
type Controller struct {
	fan    Fan
	card   Card
	status CardStatus
	events audit.Recorder
	now    func() time.Time
	log    *logger.Logger

	mu       sync.Mutex
	settings Settings
	latest   Reading
	failedAt time.Time // the last failed switch; zero when none
}

// NewController returns Fan control for fan, starting with settings.
func NewController(fan Fan, card Card, status CardStatus, events audit.Recorder, settings Settings, now func() time.Time, log *logger.Logger) *Controller {
	return &Controller{fan: fan, card: card, status: status, events: events, settings: settings, now: now, log: log}
}

// Observe takes one Sensor Poll's outcome (a fresh temperature, or not fresh
// when the Poll failed) and acts on it.
func (c *Controller) Observe(ctx context.Context, r Reading) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.latest = r
	ctx, cancel := detached(ctx)
	defer cancel()
	c.decide(ctx)
}

// Apply takes new Settings and acts on them at once with the latest
// temperature (turning Auto off leaves the fan as it is).
func (c *Controller) Apply(ctx context.Context, s Settings) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.settings = s
	ctx, cancel := detached(ctx)
	defer cancel()
	c.decide(ctx)
}

// Fan is the Channel Fan control drives.
func (c *Controller) Fan() Fan {
	return c.fan
}

// Controls reports whether Fan control currently drives channel: the fan
// Channel, while in Auto. People can't switch it by hand then.
func (c *Controller) Controls(channel int) bool {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.settings.Mode == ModeAuto && channel == c.fan.Channel
}

// decide switches the fan when Auto, the latest fresh temperature and the
// fan's confirmed state call for it, and the card is answering.
func (c *Controller) decide(ctx context.Context) {
	if c.settings.Mode != ModeAuto {
		return
	}
	action := Decide(c.settings.Band, c.latest)
	if action == Leave {
		return
	}
	want := action == TurnOn
	if !c.mayTry() || !c.needsSwitching(want) {
		return
	}
	if _, err := c.card.Switch(ctx, c.fan.Channel, want); err != nil {
		c.failedAt = c.now()
		c.record(ctx, audit.RelaySwitchFailed, audit.SwitchFailedDetails{
			Channel: c.fan.Channel, Label: c.fan.Label, Wanted: want, ErrorCode: string(device.SwitchErrorCode(err)),
		})
		return
	}
	c.failedAt = time.Time{}
	c.record(ctx, audit.FanAutoSwitched, audit.FanAutoSwitchedDetails{
		Channel: c.fan.Channel, Label: c.fan.Label, On: want,
		Temperature: c.latest.Temperature, Threshold: c.settings.Band.crossed(want),
	})
}

// needsSwitching reports whether the card is Online, with its states known,
// and the fan's confirmed state differs from want.
func (c *Controller) needsSwitching(want bool) bool {
	states, known := c.card.States()
	if !known || !c.status.IsOnline() {
		return false
	}
	on, ok := registers.ByChannel(states, c.fan.Channel)
	return ok && on != want
}

// mayTry reports whether enough time has passed since a failed switch.
func (c *Controller) mayTry() bool {
	return c.failedAt.IsZero() || !c.now().Before(c.failedAt.Add(retryAfter))
}

// record stores one of Fan control's Events; a failure is logged, never
// stops Fan control.
func (c *Controller) record(ctx context.Context, typ audit.Type, details any) {
	if err := c.store(ctx, typ, details); err != nil {
		c.log.Error(ctx, eventRecordFailed, "fan control event not recorded", err)
	}
}

func (c *Controller) store(ctx context.Context, typ audit.Type, details any) error {
	return audit.Record(ctx, c.events, audit.Draft{
		At: c.now().UTC(), Type: typ, Actor: audit.ActorSystem, Device: measurement.DeviceRelayCard, Details: details,
	})
}

// crossed is the threshold a switch to on (Upper) or off (Lower) crossed.
func (b Band) crossed(on bool) float64 {
	if on {
		return b.Upper
	}
	return b.Lower
}

// detached is ctx's values without its cancellation, bounded by actTimeout:
// what Fan control does must not depend on its caller staying.
func detached(ctx context.Context) (context.Context, context.CancelFunc) {
	return context.WithTimeout(context.WithoutCancel(ctx), actTimeout)
}
