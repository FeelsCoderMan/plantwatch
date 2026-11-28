package httpapi

import (
	"context"
	"encoding/json"
	"errors"
	"math"
	"net/http"
	"time"

	"github.com/gin-gonic/gin"

	"github.com/FeelsCoderMan/plantwatch/backend/internal/domain/access"
	"github.com/FeelsCoderMan/plantwatch/backend/internal/domain/audit"
	"github.com/FeelsCoderMan/plantwatch/backend/internal/domain/control"
	"github.com/FeelsCoderMan/plantwatch/backend/internal/pkg/apperror"
)

// FanControlService reads and changes Fan control rules' settings.
type FanControlService interface {
	All(ctx context.Context) ([]control.SavedRule, error)
	Change(ctx context.Context, actor audit.Actor, rule string, want control.Settings, basedOn int) (control.SavedRule, error)
}

type fanControl struct {
	service FanControlService
	access  Access
}

// NewFanControl returns the Fan control endpoints.
func NewFanControl(service FanControlService, access Access) HandlerGroup {
	return fanControl{service: service, access: access}
}

// RegisterHandler mounts GET /api/fan-control (every rule; read:relay: they
// are about relay Channels) and PUT /api/fan-control/:rule (one rule's
// settings; write:thresholds, Mode included).
func (f fanControl) RegisterHandler(router gin.IRouter) {
	g := router.Group("/api/fan-control")
	g.GET("", f.access.Require(access.ReadRelay), f.read)
	g.PUT("/:"+paramRule, f.access.Require(access.WriteThresholds), f.change)
}

func (f fanControl) read(c *gin.Context) {
	all, err := f.service.All(c.Request.Context())
	if err != nil {
		respondErr(c, apperror.Internal(err))
		return
	}
	out := make([]fanControlResponse, 0, len(all))
	for _, r := range all {
		out = append(out, toFanControlResponse(r))
	}
	respond(c, http.StatusOK, out, nil)
}

// change saves the settings sent for the rule named, based on the version
// sent: 404 for a rule not configured; 409 settings_changed when someone
// saved meanwhile, rules_conflict when it would conflict with another rule.
func (f fanControl) change(c *gin.Context) {
	req, err := parseFanControl(c)
	if err != nil {
		respondErr(c, err)
		return
	}
	saved, err := f.service.Change(c.Request.Context(), audit.User(identityOf(c).Username), c.Param(paramRule), req.settings(), *req.Version)
	switch {
	case errors.Is(err, control.ErrNoSuchRule):
		respondErr(c, apperror.NotFound(err))
	case errors.Is(err, control.ErrSettingsChanged):
		respondErr(c, apperror.Conflict(apperror.Problem{Code: codeSettingsChanged}, err))
	case errors.Is(err, control.ErrRulesConflict):
		respondErr(c, apperror.Conflict(apperror.Problem{Code: codeRulesConflict}, err))
	case err != nil:
		respondErr(c, apperror.Internal(err))
	default:
		respond(c, http.StatusOK, toFanControlResponse(saved), nil)
	}
}

// fanControlRequest is a PUT body; pointers tell "absent" from zero.
type fanControlRequest struct {
	Mode    *string  `json:"mode"`
	Lower   *float64 `json:"lower"`
	Upper   *float64 `json:"upper"`
	Version *int     `json:"version"`
}

func (r fanControlRequest) settings() control.Settings {
	return control.Settings{Mode: control.Mode(*r.Mode), Band: control.Band{Lower: *r.Lower, Upper: *r.Upper}}
}

// parseFanControl reads and checks a PUT body (every problem at once).
func parseFanControl(c *gin.Context) (fanControlRequest, error) {
	var req fanControlRequest
	body := http.MaxBytesReader(c.Writer, c.Request.Body, maxCommandBytes)
	if err := json.NewDecoder(body).Decode(&req); err != nil {
		return req, apperror.InvalidIf(&apperror.Problem{Code: codeInvalidJSON})
	}
	if err := apperror.InvalidIf(
		required(fieldMode, req.Mode == nil), required(fieldLower, req.Lower == nil),
		required(fieldUpper, req.Upper == nil), required(fieldVersion, req.Version == nil),
	); err != nil {
		return req, err
	}
	return req, apperror.InvalidIf(
		modeProblem(*req.Mode),
		thresholdProblem(fieldLower, *req.Lower),
		thresholdProblem(fieldUpper, *req.Upper),
		bandProblem(*req.Lower, *req.Upper),
	)
}

func required(field string, missing bool) *apperror.Problem {
	if !missing {
		return nil
	}
	return &apperror.Problem{Field: field, Code: codeRequired}
}

func modeProblem(mode string) *apperror.Problem {
	if isMode(mode) {
		return nil
	}
	return &apperror.Problem{Field: fieldMode, Code: codeInvalidMode}
}

func isMode(m string) bool {
	return control.Mode(m) == control.ModeAuto || control.Mode(m) == control.ModeManual
}

// thresholdProblem checks one threshold: within the Sensor's specified
// range, and at most one decimal place.
func thresholdProblem(field string, t float64) *apperror.Problem {
	switch {
	case !isInSensorRange(t):
		return &apperror.Problem{Field: field, Code: codeOutOfRange}
	case !hasOneDecimalAtMost(t):
		return &apperror.Problem{Field: field, Code: codeTooPrecise}
	default:
		return nil
	}
}

// isInSensorRange reports whether t lies in the Sensor's specified range.
func isInSensorRange(t float64) bool {
	return t >= minThreshold && t <= maxThreshold
}

func hasOneDecimalAtMost(t float64) bool {
	tenths := t * 10
	return math.Abs(tenths-math.Round(tenths)) < decimalTolerance
}

// bandProblem refuses a Band narrower than minBandWidth (which also refuses
// a lower threshold at or above the upper one).
func bandProblem(lower, upper float64) *apperror.Problem {
	if upper-lower >= minBandWidth-decimalTolerance {
		return nil
	}
	return &apperror.Problem{Field: fieldUpper, Code: codeBandTooNarrow}
}

// fanControlResponse is one rule in GET /api/fan-control, and a PUT's
// answer: the rule, the fan Channels it drives and its settings; who saved
// them and when are null until the first save.
type fanControlResponse struct {
	Rule      string               `json:"rule"`
	Channels  []fanChannelResponse `json:"channels"`
	Mode      control.Mode         `json:"mode"`
	Lower     float64              `json:"lower"`
	Upper     float64              `json:"upper"`
	Version   int                  `json:"version"`
	UpdatedBy *string              `json:"updated_by"`
	UpdatedAt *time.Time           `json:"updated_at"`
}

// fanChannelResponse is one fan Channel a rule drives.
type fanChannelResponse struct {
	Channel int    `json:"channel"`
	Label   string `json:"label"`
}

func toFanControlResponse(r control.SavedRule) fanControlResponse {
	s := r.Saved
	channels := make([]fanChannelResponse, 0, len(r.Rule.Fans))
	for _, fan := range r.Rule.Fans {
		channels = append(channels, fanChannelResponse{Channel: fan.Channel, Label: fan.Label})
	}
	out := fanControlResponse{Rule: r.Rule.ID, Channels: channels, Mode: s.Mode, Lower: s.Band.Lower, Upper: s.Band.Upper, Version: s.Version}
	if s.Version > 0 {
		out.UpdatedBy, out.UpdatedAt = &s.UpdatedBy, &s.UpdatedAt
	}
	return out
}
