// Package fancontrol is the service that runs Fan control: it keeps the
// latest temperature and every rule's Settings, decides with domain/control's
// rules Channel by Channel, switches the fan Channels through the relay card,
// records each switch and change as an Event, and saves and publishes the
// Settings.
package fancontrol

import (
	"context"
	"slices"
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

// Controllers is Fan control at work: one controller per fan Channel, each
// holding every rule that drives that Channel (the composite: callers see
// one Fan control, whatever the number of rules and Channels). Each takes
// every reading and every Settings change meant for one of its rules.
type Controllers struct {
	fans []*fanController // in order of first appearance in the rules
}

// ControllersDeps is what Controllers are built from (a parameter object:
// every field is required).
type ControllersDeps struct {
	Rules  []control.Applied // every rule, in configured order, with its Settings
	Card   Card              // the relay card they switch
	Status CardStatus        // whether the card is Online
	Events Recorder          // where switches are recorded
	Now    func() time.Time  // the clock
	Log    *logger.Logger
}

// NewControllers returns Fan control for d.Rules: one controller per fan
// Channel they drive.
func NewControllers(d ControllersDeps) *Controllers {
	cs := &Controllers{}
	deps := fanDeps{card: d.Card, status: d.Status, events: d.Events, now: d.Now, log: d.Log}
	for _, rule := range d.Rules {
		for _, fan := range rule.Rule.Fans {
			f := cs.forFan(deps, fan)
			f.rules = append(f.rules, rule)
		}
	}
	return cs
}

// Observe takes one Sensor Poll's outcome (a fresh temperature, or not fresh
// when the Poll failed) and acts on it, Channel by Channel.
func (cs *Controllers) Observe(ctx context.Context, r control.Reading) {
	for _, f := range cs.fans {
		f.observe(ctx, r)
	}
}

// Apply takes rule's new Settings and acts on them at once with the latest
// temperature (turning Auto off leaves its Channels as they are). A rule
// that isn't configured changes nothing.
func (cs *Controllers) Apply(ctx context.Context, rule string, s control.Settings) {
	for _, f := range cs.fans {
		f.apply(ctx, rule, s)
	}
}

// Controls reports whether Fan control currently drives channel: some rule
// in Auto drives it. People can't switch it by hand then.
func (cs *Controllers) Controls(channel int) bool {
	return slices.ContainsFunc(cs.fans, func(f *fanController) bool { return f.controls(channel) })
}

// forFan returns fan's controller, adding one built from deps if it is new.
func (cs *Controllers) forFan(deps fanDeps, fan control.Fan) *fanController {
	if f, ok := cs.find(fan.Channel); ok {
		return f
	}
	f := &fanController{fanDeps: deps, fan: fan}
	cs.fans = append(cs.fans, f)
	return f
}

// find returns channel's controller, if there is one.
func (cs *Controllers) find(channel int) (*fanController, bool) {
	for _, f := range cs.fans {
		if f.fan.Channel == channel {
			return f, true
		}
	}
	return nil, false
}

// fanDeps is what every fan's controller works with.
type fanDeps struct {
	card   Card
	status CardStatus
	events Recorder
	now    func() time.Time
	log    *logger.Logger
}

// fanController is Fan control for one fan Channel: it keeps the latest
// temperature and the Settings of every rule driving the Channel, and on
// every fresh reading or Settings change decides and switches the fan.
// Calls are serialised: one lock is held through a switch (bounded by the
// relay card's request timeouts), so controls, and with it a manual switch
// of any Channel, may wait that long. The relay card carries out one
// command at a time anyway, so nothing is lost.
type fanController struct {
	fanDeps
	fan control.Fan

	mu       sync.Mutex
	rules    []control.Applied // every rule driving fan, in configured order
	latest   control.Reading
	failedAt time.Time // the last failed switch; zero when none
}

func (f *fanController) observe(ctx context.Context, r control.Reading) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.latest = r
	ctx, cancel := detached(ctx)
	defer cancel()
	f.decide(ctx)
}

// apply changes rule's Settings, if it drives this fan, and decides.
func (f *fanController) apply(ctx context.Context, rule string, s control.Settings) {
	f.mu.Lock()
	defer f.mu.Unlock()
	applied, ok := f.ruleNamed(rule)
	if !ok {
		return
	}
	applied.Settings = s
	ctx, cancel := detached(ctx)
	defer cancel()
	f.decide(ctx)
}

// ruleNamed returns the rule driving this fan with that id, to change in
// place, if there is one. The caller holds the lock.
func (f *fanController) ruleNamed(id string) (*control.Applied, bool) {
	for i := range f.rules {
		if f.rules[i].Rule.ID == id {
			return &f.rules[i], true
		}
	}
	return nil, false
}

func (f *fanController) controls(channel int) bool {
	f.mu.Lock()
	defer f.mu.Unlock()
	return channel == f.fan.Channel && slices.ContainsFunc(f.rules, isAuto)
}

// decide switches the fan when its rules, the latest fresh temperature and
// the fan's confirmed state call for it, and the card is answering.
func (f *fanController) decide(ctx context.Context) {
	d := control.DecideFan(f.rules, f.latest)
	if d.Action == control.Leave {
		return
	}
	want := d.Action == control.TurnOn
	if !f.mayTry() || !f.needsSwitching(want) {
		return
	}
	if _, err := f.card.Switch(ctx, f.fan.Channel, want); err != nil {
		f.failedAt = f.now()
		f.record(ctx, audit.RelaySwitchFailed(f.now().UTC(), audit.ActorSystem, f.fan.Channel, f.fan.Label, want, string(device.SwitchErrorCode(err))))
		return
	}
	f.failedAt = time.Time{}
	f.record(ctx, audit.FanAutoSwitched(f.now().UTC(), d.Rule, f.fan, want, f.latest.Temperature, d.Threshold))
}

func isAuto(a control.Applied) bool {
	return a.Settings.Mode == control.ModeAuto
}

// needsSwitching reports whether the card is Online, with its states known,
// and the fan's confirmed state differs from want.
func (f *fanController) needsSwitching(want bool) bool {
	states, known := f.card.States()
	if !known || !f.status.IsOnline() {
		return false
	}
	on, ok := device.ByChannel(states, f.fan.Channel)
	return ok && on != want
}

// mayTry reports whether enough time has passed since a failed switch.
func (f *fanController) mayTry() bool {
	return f.failedAt.IsZero() || !f.now().Before(f.failedAt.Add(retryAfter))
}

// record stores one of Fan control's Events; a failure is logged, never
// stops Fan control.
func (f *fanController) record(ctx context.Context, e audit.Event) {
	if _, err := f.events.Record(ctx, e); err != nil {
		f.log.Error(ctx, eventRecordFailed, "fan control event not recorded", err)
	}
}

// detached is ctx's values without its cancellation, bounded by actTimeout:
// what Fan control does must not depend on its caller staying.
func detached(ctx context.Context) (context.Context, context.CancelFunc) {
	return context.WithTimeout(context.WithoutCancel(ctx), actTimeout)
}
