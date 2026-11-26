package fancontrol

import (
	"context"
	"fmt"
	"sync"
	"time"

	"github.com/FeelsCoderMan/plantwatch/backend/internal/domain/audit"
	"github.com/FeelsCoderMan/plantwatch/backend/internal/domain/control"
	"github.com/FeelsCoderMan/plantwatch/backend/internal/domain/device"
	"github.com/FeelsCoderMan/plantwatch/backend/internal/pkg/logger"
)

// Store keeps Fan control's settings with a version per save.
type Store interface {
	Load(ctx context.Context, rule string, defaults control.Settings) (control.Saved, error)
	Save(ctx context.Context, rule string, s control.Settings, basedOn int, actor string, at time.Time) (control.Saved, error)
}

// Publisher pushes saved settings to every open console.
type Publisher interface {
	PublishFanControl(fan control.Fan, s control.Saved) error
}

// Service reads and changes Fan control's settings: a change is saved
// against the version its editor started from, recorded with its Actor,
// pushed live and applied at once.
type Service struct {
	store      Store
	controller *Controller
	events     audit.Recorder
	live       Publisher
	defaults   control.Settings
	now        func() time.Time
	log        *logger.Logger

	changing sync.Mutex // one change at a time: saves are applied in the order they were stored
}

// NewService returns Fan control's settings service.
func NewService(store Store, controller *Controller, events audit.Recorder, live Publisher, defaults control.Settings, now func() time.Time, log *logger.Logger) *Service {
	return &Service{store: store, controller: controller, events: events, live: live, defaults: defaults, now: now, log: log}
}

// Fan is the Channel Fan control drives (the API names it alongside the
// settings, so the console knows which tile is the fan).
func (s *Service) Fan() control.Fan {
	return s.controller.Fan()
}

// Current is the saved settings (the defaults, version 0, if never saved).
func (s *Service) Current(ctx context.Context) (control.Saved, error) {
	saved, err := s.store.Load(ctx, control.RuleFan1, s.defaults)
	if err != nil {
		return control.Saved{}, fmt.Errorf("current fan control: %w", err)
	}
	return saved, nil
}

// Change saves want for actor, based on version basedOn. A save based on an
// older version fails with ErrSettingsChanged (the store refuses it) and
// changes nothing; a save that changes nothing answers the current settings
// and records nothing. An
// error means nothing was saved; once saved, a failure to record or push the
// change is logged and the change stands.
func (s *Service) Change(ctx context.Context, actor string, want control.Settings, basedOn int) (control.Saved, error) {
	s.changing.Lock()
	defer s.changing.Unlock()
	current, err := s.Current(ctx)
	if err != nil {
		return control.Saved{}, err
	}
	if current.Settings == want {
		return current, nil
	}
	saved, err := s.store.Save(ctx, control.RuleFan1, want, basedOn, actor, s.now().UTC())
	if err != nil {
		return control.Saved{}, fmt.Errorf("change fan control: %w", err)
	}
	ctx, cancel := detached(ctx) // stored: it is recorded, pushed and applied even if the caller has gone
	defer cancel()
	if err := s.record(ctx, actor, current.Settings, want); err != nil {
		s.log.Error(ctx, eventRecordFailed, "fan control change not recorded", err)
	}
	if err := s.live.PublishFanControl(s.controller.Fan(), saved); err != nil {
		s.log.Error(ctx, eventPublishFailed, "fan control change not pushed", err)
	}
	s.controller.Apply(ctx, saved.Settings)
	return saved, nil
}

// record stores a fan_control_changed Event: who changed what, from → to.
func (s *Service) record(ctx context.Context, actor string, from, to control.Settings) error {
	return audit.Record(ctx, s.events, audit.Draft{
		At: s.now().UTC(), Type: audit.FanControlChanged, Actor: actor, Device: device.RelayCard,
		Details: changedDetails{Rule: control.RuleFan1, From: toSettingsJSON(from), To: toSettingsJSON(to)},
	})
}

// changedDetails is a fan_control_changed Event's details.
type changedDetails struct {
	Rule string       `json:"rule"`
	From settingsJSON `json:"from"`
	To   settingsJSON `json:"to"`
}

type settingsJSON struct {
	Mode  control.Mode `json:"mode"`
	Lower float64      `json:"lower"`
	Upper float64      `json:"upper"`
}

func toSettingsJSON(s control.Settings) settingsJSON {
	return settingsJSON{Mode: s.Mode, Lower: s.Band.Lower, Upper: s.Band.Upper}
}
