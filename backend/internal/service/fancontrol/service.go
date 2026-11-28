package fancontrol

import (
	"context"
	"fmt"
	"slices"
	"sync"
	"time"

	"github.com/FeelsCoderMan/plantwatch/backend/internal/domain/audit"
	"github.com/FeelsCoderMan/plantwatch/backend/internal/domain/control"
	"github.com/FeelsCoderMan/plantwatch/backend/internal/pkg/logger"
)

// Store keeps each Fan control rule's settings with a version per save.
type Store interface {
	Load(ctx context.Context, rule string, defaults control.Settings) (control.Saved, error)
	Save(ctx context.Context, rule string, s control.Settings, basedOn int, actor string, at time.Time) (control.Saved, error)
}

// Publisher pushes a rule's saved settings to every open console.
type Publisher interface {
	PublishFanControl(r control.SavedRule) error
}

// Service reads and changes Fan control rules' settings: a change is saved
// against the version its editor started from, refused if it would conflict
// with another rule sharing a fan Channel, recorded with its Actor, pushed
// live and applied at once.
type Service struct {
	store      Store
	rules      []control.Rule
	controller *Controllers
	events     Recorder
	live       Publisher
	defaults   control.Settings
	now        func() time.Time
	log        *logger.Logger

	changing sync.Mutex // one change at a time, across rules: the conflict check sees every save, and saves are applied in the order they were stored
}

// ServiceDeps is what a Service is built from (a parameter object: every
// field is required).
type ServiceDeps struct {
	Store      Store            // where the Settings are saved
	Rules      []control.Rule   // every configured rule, in order
	Controller *Controllers     // what applies them
	Events     Recorder         // where changes are recorded
	Live       Publisher        // where changes are pushed
	Defaults   control.Settings // each rule's Settings until first saved
	Now        func() time.Time // the clock
	Log        *logger.Logger
}

// NewService returns Fan control's settings service.
func NewService(d ServiceDeps) *Service {
	return &Service{store: d.Store, rules: d.Rules, controller: d.Controller, events: d.Events, live: d.Live, defaults: d.Defaults, now: d.Now, log: d.Log}
}

// All is every rule with its saved settings (the defaults, version 0, if
// never saved), in configured order.
func (s *Service) All(ctx context.Context) ([]control.SavedRule, error) {
	all := make([]control.SavedRule, 0, len(s.rules))
	for _, rule := range s.rules {
		saved, err := s.store.Load(ctx, rule.ID, s.defaults)
		if err != nil {
			return nil, fmt.Errorf("current fan control rule %s: %w", rule.ID, err)
		}
		all = append(all, control.SavedRule{Rule: rule, Saved: saved})
	}
	return all, nil
}

// Change saves want as rule's settings for actor, based on version basedOn.
// It fails with ErrNoSuchRule for a rule not configured, ErrRulesConflict if
// want would conflict with another rule on a shared fan Channel (whatever
// the Modes), and ErrSettingsChanged for a save based on an older version
// (the store refuses it); a save that changes nothing answers the current
// settings and records nothing. An error means nothing was saved; once
// saved, a failure to record or push the change is logged and the change
// stands.
func (s *Service) Change(ctx context.Context, actor audit.Actor, rule string, want control.Settings, basedOn int) (control.SavedRule, error) {
	s.changing.Lock()
	defer s.changing.Unlock()
	all, err := s.All(ctx)
	if err != nil {
		return control.SavedRule{}, err
	}
	current, ok := findRule(all, rule)
	if !ok {
		return control.SavedRule{}, control.ErrNoSuchRule
	}
	if current.Saved.Settings == want {
		return current, nil
	}
	if wouldConflict(all, rule, want) {
		return control.SavedRule{}, control.ErrRulesConflict
	}
	saved, err := s.store.Save(ctx, rule, want, basedOn, string(actor), s.now().UTC())
	if err != nil {
		return control.SavedRule{}, fmt.Errorf("change fan control rule %s: %w", rule, err)
	}
	changed := control.SavedRule{Rule: current.Rule, Saved: saved}
	ctx, cancel := detached(ctx) // stored: it is recorded, pushed and applied even if the caller has gone
	defer cancel()
	if err := s.record(ctx, actor, rule, current.Saved.Settings, want); err != nil {
		s.log.Error(ctx, eventRecordFailed, "fan control change not recorded", err)
	}
	if err := s.live.PublishFanControl(changed); err != nil {
		s.log.Error(ctx, eventPublishFailed, "fan control change not pushed", err)
	}
	s.controller.Apply(ctx, rule, saved.Settings)
	return changed, nil
}

// record stores a fan_control_changed Event: who changed which rule, from → to.
func (s *Service) record(ctx context.Context, actor audit.Actor, rule string, from, to control.Settings) error {
	_, err := s.events.Record(ctx, audit.FanControlChanged(s.now().UTC(), actor, rule, from, to))
	return err
}

// findRule returns rule's entry in all, if it is configured.
func findRule(all []control.SavedRule, rule string) (control.SavedRule, bool) {
	i := slices.IndexFunc(all, func(r control.SavedRule) bool { return r.Rule.ID == rule })
	if i < 0 {
		return control.SavedRule{}, false
	}
	return all[i], true
}

// wouldConflict reports whether rule with want would conflict with another
// rule sharing one of its fan Channels (any conflict found is one: start-up
// refuses to run with one already there).
func wouldConflict(all []control.SavedRule, rule string, want control.Settings) bool {
	applied := make([]control.Applied, 0, len(all))
	for _, r := range all {
		settings := r.Saved.Settings
		if r.Rule.ID == rule {
			settings = want
		}
		applied = append(applied, control.Applied{Rule: r.Rule, Settings: settings})
	}
	return control.HasConflicts(control.Conflicts(applied))
}
