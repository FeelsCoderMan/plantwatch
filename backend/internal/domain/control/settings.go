package control

import (
	"errors"
	"time"
)

// Fan control's refusals.
var (
	// ErrSettingsChanged means a save was based on Settings someone has since
	// changed; nothing was saved.
	ErrSettingsChanged = errors.New("fan control settings changed since they were read")
	// ErrNoSuchRule means no Fan control rule has that id in configuration.
	ErrNoSuchRule = errors.New("no such fan control rule")
	// ErrRulesConflict means the Settings would conflict with another rule
	// sharing a fan Channel; nothing was saved.
	ErrRulesConflict = errors.New("fan control rules would conflict")
)

// Saved is the Settings as stored: Version counts saves (0 = never saved,
// the defaults), and who saved them last and when.
type Saved struct {
	Settings
	Version   int
	UpdatedBy string
	UpdatedAt time.Time
}

// SavedRule is a rule with its Settings as stored.
type SavedRule struct {
	Rule  Rule
	Saved Saved
}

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
