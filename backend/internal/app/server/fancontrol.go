package server

import (
	"context"
	"fmt"
	"slices"
	"time"

	"github.com/FeelsCoderMan/plantwatch/backend/internal/config"
	"github.com/FeelsCoderMan/plantwatch/backend/internal/domain/control"
	"github.com/FeelsCoderMan/plantwatch/backend/internal/domain/device"
	"github.com/FeelsCoderMan/plantwatch/backend/internal/infrastructure/postgres"
	"github.com/FeelsCoderMan/plantwatch/backend/internal/pkg/logger"
	"github.com/FeelsCoderMan/plantwatch/backend/internal/repository"
	"github.com/FeelsCoderMan/plantwatch/backend/internal/service/fancontrol"
	"github.com/FeelsCoderMan/plantwatch/backend/internal/service/journal"
	"github.com/FeelsCoderMan/plantwatch/backend/internal/service/polling"
	"github.com/FeelsCoderMan/plantwatch/backend/internal/transport/httpapi"
)

// startFanControl loads every rule's saved settings (the defaults if never
// saved) and returns Fan control, driving the rules' fan Channels, and the
// settings service the API changes them through.
func startFanControl(ctx context.Context, db *postgres.DB, rules []control.Rule, relayCard *polling.RelayCard, board *polling.StatusBoard,
	journal *journal.Journal, live *httpapi.LivePublisher, log *logger.Logger,
) (*fancontrol.Controllers, *fancontrol.Service, error) {
	settings := repository.NewFanControl(db)
	applied, err := loadRules(ctx, settings, rules)
	if err != nil {
		return nil, nil, err
	}
	controllers := fancontrol.NewControllers(fancontrol.ControllersDeps{
		Rules:  applied,
		Card:   relayCard,
		Status: relayCardStatus{board},
		Events: journal,
		Now:    time.Now,
		Log:    log,
	})
	service := fancontrol.NewService(fancontrol.ServiceDeps{
		Store:      settings,
		Rules:      rules,
		Controller: controllers,
		Events:     journal,
		Live:       live,
		Defaults:   control.DefaultSettings,
		Now:        time.Now,
		Log:        log,
	})
	return controllers, service, nil
}

// ruleSettings is where each rule's settings are saved.
type ruleSettings interface {
	Load(ctx context.Context, rule string, defaults control.Settings) (control.Saved, error)
}

// loadRules returns each rule with its saved settings (the defaults if never
// saved). Rules whose saved Bands conflict on a shared Channel (a config
// change can bring them together) fail with a *rulesConflictError.
func loadRules(ctx context.Context, store ruleSettings, rules []control.Rule) ([]control.Applied, error) {
	applied := make([]control.Applied, 0, len(rules))
	for _, rule := range rules {
		saved, err := store.Load(ctx, rule.ID, control.DefaultSettings)
		if err != nil {
			return nil, fmt.Errorf("load fan control rule %s: %w", rule.ID, err)
		}
		applied = append(applied, control.Applied{Rule: rule, Settings: saved.Settings})
	}
	if conflicts := control.Conflicts(applied); control.HasConflicts(conflicts) {
		return nil, newRulesConflictError(conflicts)
	}
	return applied, nil
}

// rulesConflictError is Fan control's rules conflicting at start-up: every
// conflict, as the stderr record shows it.
type rulesConflictError struct {
	Conflicts []conflictRecord
}

// conflictRecord is one conflict as logged: the shared Channel and both rules' Bands.
type conflictRecord struct {
	Channel int              `json:"channel"`
	Label   string           `json:"label"`
	Rules   []ruleBandRecord `json:"rules"`
}

// ruleBandRecord is one rule's Band in a conflictRecord.
type ruleBandRecord struct {
	Rule  string  `json:"rule"`
	Lower float64 `json:"lower"`
	Upper float64 `json:"upper"`
}

func newRulesConflictError(conflicts []control.Conflict) *rulesConflictError {
	records := make([]conflictRecord, 0, len(conflicts))
	for _, c := range conflicts {
		rules := make([]ruleBandRecord, 0, len(c.Between))
		for _, rb := range c.Between {
			rules = append(rules, ruleBandRecord{Rule: rb.Rule, Lower: rb.Band.Lower, Upper: rb.Band.Upper})
		}
		records = append(records, conflictRecord{Channel: c.Fan.Channel, Label: c.Fan.Label, Rules: rules})
	}
	return &rulesConflictError{Conflicts: records}
}

func (e *rulesConflictError) Error() string {
	return fmt.Sprintf("fan control rules conflict on %d Channel(s)", len(e.Conflicts))
}

// relayCardStatus is the relay card's Device status, for Fan control.
type relayCardStatus struct {
	board *polling.StatusBoard
}

func (r relayCardStatus) IsOnline() bool {
	return r.board.IsOnline(device.RelayCard)
}

// rulesOf is cfg's Fan control rules: entries with the same id make one
// rule driving each of their Channels, in configured order, labelled.
func rulesOf(cfg config.Server) []control.Rule {
	var rules []control.Rule
	for _, entry := range cfg.FanControlRules {
		if !slices.ContainsFunc(rules, func(r control.Rule) bool { return r.ID == entry.ID }) {
			rules = append(rules, control.Rule{ID: entry.ID, Fans: fansOf(cfg, entry.ID)})
		}
	}
	return rules
}

// fansOf is the labelled fan Channels cfg's entries give rule, in order.
func fansOf(cfg config.Server, rule string) []control.Fan {
	var fans []control.Fan
	for _, entry := range cfg.FanControlRules {
		if entry.ID == rule {
			label, _ := device.ByChannel(cfg.RelayLabels, entry.Channel) // config guarantees both
			fans = append(fans, control.Fan{Channel: entry.Channel, Label: label})
		}
	}
	return fans
}

// ruleIDs returns each rule's id, in order.
func ruleIDs(rules []control.Rule) []string {
	ids := make([]string, 0, len(rules))
	for _, r := range rules {
		ids = append(ids, r.ID)
	}
	return ids
}
