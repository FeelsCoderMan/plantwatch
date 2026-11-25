package fancontrol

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
