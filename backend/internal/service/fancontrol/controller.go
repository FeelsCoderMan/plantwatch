// Package fancontrol is the service that runs Fan control: it keeps the
// latest temperature and the Settings, decides with domain/control's rule,
// switches the fan Channel through the relay card in Auto, records each
// switch and change as an Event, and saves and publishes the Settings.
package fancontrol

import (
	"context"
	"sync"
	"time"

	"github.com/FeelsCoderMan/plantwatch/backend/internal/domain/audit"
	"github.com/FeelsCoderMan/plantwatch/backend/internal/domain/control"
	"github.com/FeelsCoderMan/plantwatch/backend/internal/domain/device"
	"github.com/FeelsCoderMan/plantwatch/backend/internal/pkg/logger"
)

// Card is the relay card as Fan control sees it: the confirmed states (not
// known while the card isn't answering) and a switch confirmed by read-back.
type Card interface {
	States() (states []bool, known bool)
	Switch(ctx context.Context, channel int, on bool) (bool, error)
}

// Recorder stores an Event in the Event log now.
type Recorder interface {
	Record(ctx context.Context, e audit.Event) (audit.Event, error)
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
	fan    control.Fan
	card   Card
	status CardStatus
	events Recorder
	now    func() time.Time
	log    *logger.Logger

	mu       sync.Mutex
	settings control.Settings
	latest   control.Reading
	failedAt time.Time // the last failed switch; zero when none
}

// ControllerDeps is what a Controller is built from (a parameter object:
// every field is required).
type ControllerDeps struct {
	Fan      control.Fan      // the Channel it drives
	Card     Card             // the relay card it switches
	Status   CardStatus       // whether the card is Online
	Events   Recorder         // where its switches are recorded
	Settings control.Settings // the Settings it starts with
	Now      func() time.Time // the clock
	Log      *logger.Logger
}

// NewController returns Fan control for d.Fan, starting with d.Settings.
func NewController(d ControllerDeps) *Controller {
	return &Controller{fan: d.Fan, card: d.Card, status: d.Status, events: d.Events, settings: d.Settings, now: d.Now, log: d.Log}
}

// Observe takes one Sensor Poll's outcome (a fresh temperature, or not fresh
// when the Poll failed) and acts on it.
func (c *Controller) Observe(ctx context.Context, r control.Reading) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.latest = r
	ctx, cancel := detached(ctx)
	defer cancel()
	c.decide(ctx)
}

// Apply takes new Settings and acts on them at once with the latest
// temperature (turning Auto off leaves the fan as it is).
func (c *Controller) Apply(ctx context.Context, s control.Settings) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.settings = s
	ctx, cancel := detached(ctx)
	defer cancel()
	c.decide(ctx)
}

// Fan is the Channel Fan control drives.
func (c *Controller) Fan() control.Fan {
	return c.fan
}

// Controls reports whether Fan control currently drives channel: the fan
// Channel, while in Auto. People can't switch it by hand then.
func (c *Controller) Controls(channel int) bool {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.settings.Mode == control.ModeAuto && channel == c.fan.Channel
}

// decide switches the fan when Auto, the latest fresh temperature and the
// fan's confirmed state call for it, and the card is answering.
func (c *Controller) decide(ctx context.Context) {
	if c.settings.Mode != control.ModeAuto {
		return
	}
	action := control.Decide(c.settings.Band, c.latest)
	if action == control.Leave {
		return
	}
	want := action == control.TurnOn
	if !c.mayTry() || !c.needsSwitching(want) {
		return
	}
	if _, err := c.card.Switch(ctx, c.fan.Channel, want); err != nil {
		c.failedAt = c.now()
		c.record(ctx, audit.RelaySwitchFailed(c.now().UTC(), audit.ActorSystem, c.fan.Channel, c.fan.Label, want, string(device.SwitchErrorCode(err))))
		return
	}
	c.failedAt = time.Time{}
	c.record(ctx, audit.FanAutoSwitched(c.now().UTC(), c.fan, want, c.latest.Temperature, c.settings.Band.Crossed(want)))
}

// needsSwitching reports whether the card is Online, with its states known,
// and the fan's confirmed state differs from want.
func (c *Controller) needsSwitching(want bool) bool {
	states, known := c.card.States()
	if !known || !c.status.IsOnline() {
		return false
	}
	on, ok := device.ByChannel(states, c.fan.Channel)
	return ok && on != want
}

// mayTry reports whether enough time has passed since a failed switch.
func (c *Controller) mayTry() bool {
	return c.failedAt.IsZero() || !c.now().Before(c.failedAt.Add(retryAfter))
}

// record stores one of Fan control's Events; a failure is logged, never
// stops Fan control.
func (c *Controller) record(ctx context.Context, e audit.Event) {
	if _, err := c.events.Record(ctx, e); err != nil {
		c.log.Error(ctx, eventRecordFailed, "fan control event not recorded", err)
	}
}

// detached is ctx's values without its cancellation, bounded by actTimeout:
// what Fan control does must not depend on its caller staying.
func detached(ctx context.Context) (context.Context, context.CancelFunc) {
	return context.WithTimeout(context.WithoutCancel(ctx), actTimeout)
}
