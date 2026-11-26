package control

import (
	"errors"
	"time"
)

// ErrSettingsChanged means a save was based on Settings someone has since
// changed; nothing was saved.
var ErrSettingsChanged = errors.New("fan control settings changed since they were read")

// Saved is the Settings as stored: Version counts saves (0 = never saved,
// the defaults), and who saved them last and when.
type Saved struct {
	Settings
	Version   int
	UpdatedBy string
	UpdatedAt time.Time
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
