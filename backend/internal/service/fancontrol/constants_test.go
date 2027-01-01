package fancontrol_test

import "github.com/FeelsCoderMan/plantwatch/backend/internal/domain/control"

// defaultBand: on above 30 °C, off below 27 °C, strict. A literal, not
// control.DefaultSettings, so the tests can disagree with the code.
var defaultBand = control.Band{Lower: 27, Upper: 30}
