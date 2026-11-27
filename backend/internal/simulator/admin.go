package simulator

import (
	"encoding/json"
	"errors"
	"net/http"
	"time"

	"github.com/FeelsCoderMan/plantwatch/backend/internal/pkg/apperror"
	"github.com/FeelsCoderMan/plantwatch/backend/internal/pkg/httperror"
	"github.com/FeelsCoderMan/plantwatch/backend/internal/pkg/logger"
)

// FaultSwitch reads and sets the Fault injected for one Device.
type FaultSwitch interface {
	Fault() Fault
	SetFault(f Fault)
}

// NewAdmin returns the Simulator's admin API, a test and demo tool:
// GET/PUT /devices/{device}/fault for each Device in faults, by name.
// Responses follow the backend's rules: the payload on success, error codes
// on a 400, the status alone otherwise.
func NewAdmin(faults map[string]FaultSwitch, sensor *Sensor, log *logger.Logger) http.Handler {
	a := admin{faults: faults, sensor: sensor}
	mux := http.NewServeMux()
	mux.HandleFunc("GET /devices/sensor/temperature", a.getTemperature)
	mux.HandleFunc("PUT /devices/sensor/temperature", a.putTemperature)
	mux.HandleFunc("/devices/sensor/temperature", methodNotAllowed)
	mux.HandleFunc("GET /devices/{device}/fault", a.getFault)
	mux.HandleFunc("PUT /devices/{device}/fault", a.putFault)
	mux.HandleFunc("/devices/{device}/fault", methodNotAllowed) // any other method
	mux.HandleFunc("/", notFound)
	return logRequests(log, mux)
}

type admin struct {
	faults map[string]FaultSwitch
	sensor *Sensor
}

// getFault answers with the Device's current Fault.
func (a admin) getFault(w http.ResponseWriter, r *http.Request) {
	sw, ok := a.faults[r.PathValue("device")]
	if !ok {
		notFound(w, r)
		return
	}
	writeJSON(w, http.StatusOK, toFaultBody(sw.Fault()))
}

// putFault validates and sets the Device's Fault, answering with it.
func (a admin) putFault(w http.ResponseWriter, r *http.Request) {
	sw, ok := a.faults[r.PathValue("device")]
	if !ok {
		notFound(w, r)
		return
	}
	f, err := parseFault(r)
	if err != nil {
		writeErr(w, err)
		return
	}
	sw.SetFault(f)
	writeJSON(w, http.StatusOK, toFaultBody(f))
}

// faultBody is a Fault as the admin API shows it.
type faultBody struct {
	Mode    FaultMode `json:"mode"`
	DelayMs int64     `json:"delay_ms,omitempty"` // only in delay mode
}

func toFaultBody(f Fault) faultBody {
	return faultBody{Mode: f.Mode, DelayMs: f.Delay.Milliseconds()}
}

// faultRequest is a PUT body; DelayMs is a pointer to tell "absent" from 0.
type faultRequest struct {
	Mode    FaultMode `json:"mode"`
	DelayMs *int64    `json:"delay_ms"`
}

// parseFault reads and validates a PUT body; every problem is reported at once.
func parseFault(r *http.Request) (Fault, error) {
	var req faultRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		return Fault{}, apperror.InvalidIf(&apperror.Problem{Code: codeInvalidJSON})
	}
	if err := apperror.InvalidIf(modeProblem(req.Mode), delayProblem(req)); err != nil {
		return Fault{}, err
	}
	return Fault{Mode: req.Mode, Delay: delayOf(req)}, nil
}

// modeProblem says what is wrong with the mode, if anything.
func modeProblem(mode FaultMode) *apperror.Problem {
	switch {
	case mode == "":
		return &apperror.Problem{Field: fieldMode, Code: codeRequired}
	case !isKnownMode(mode):
		return &apperror.Problem{Field: fieldMode, Code: codeInvalidMode}
	default:
		return nil
	}
}

// delayProblem says what is wrong with delay_ms, if anything: delay mode
// needs it (there is no default), no other mode takes it, and it must be
// within [minDelay, maxDelay].
func delayProblem(req faultRequest) *apperror.Problem {
	switch {
	case isDelayMissing(req):
		return &apperror.Problem{Field: fieldDelayMs, Code: codeRequired}
	case req.DelayMs == nil:
		return nil
	case req.Mode != FaultDelay || !isValidDelay(*req.DelayMs):
		return &apperror.Problem{Field: fieldDelayMs, Code: codeInvalidDelay}
	default:
		return nil
	}
}

// isDelayMissing reports whether delay mode was asked for without its length.
func isDelayMissing(req faultRequest) bool {
	return req.Mode == FaultDelay && req.DelayMs == nil
}

// delayOf is the delay a valid request asks for: its delay_ms in delay mode,
// else none.
func delayOf(req faultRequest) time.Duration {
	if req.Mode != FaultDelay {
		return 0
	}
	return time.Duration(*req.DelayMs) * time.Millisecond
}

// isKnownMode reports whether mode is one of the Fault modes.
func isKnownMode(mode FaultMode) bool {
	switch mode {
	case FaultNone, FaultDrop, FaultDelay, FaultCorrupt:
		return true
	default:
		return false
	}
}

// isValidDelay reports whether ms lies within [minDelay, maxDelay].
func isValidDelay(ms int64) bool {
	d := time.Duration(ms) * time.Millisecond
	return d >= minDelay && d <= maxDelay
}

// writeErr answers with err's status, plus its error codes when the status
// alone is ambiguous (httperror.ProblemsBody), and hands err to the request log.
// An error that isn't an *apperror.Error is a bare 500.
func writeErr(w http.ResponseWriter, err error) {
	recordError(w, err)
	var appErr *apperror.Error
	if !errors.As(err, &appErr) {
		w.WriteHeader(http.StatusInternalServerError)
		return
	}
	status := httperror.StatusFor(appErr.Kind)
	if body := httperror.ProblemsBody(appErr); body != nil {
		writeJSON(w, status, body)
		return
	}
	w.WriteHeader(status)
}

// writeJSON answers with status and body as JSON.
func writeJSON(w http.ResponseWriter, status int, body any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(body) // the client has gone if this fails; nothing to tell it
}

func notFound(w http.ResponseWriter, _ *http.Request) {
	w.WriteHeader(http.StatusNotFound)
}

func methodNotAllowed(w http.ResponseWriter, _ *http.Request) {
	w.WriteHeader(http.StatusMethodNotAllowed)
}

// logRequests writes one http_request record per request, with any error a
// handler recorded: warn for 4xx, error for 5xx, info otherwise.
func logRequests(log *logger.Logger, next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		start := time.Now()
		rec := &statusRecorder{ResponseWriter: w, status: http.StatusOK}
		next.ServeHTTP(rec, r)
		fields := []logger.Field{
			logger.String("method", r.Method),
			logger.String("path", r.URL.Path),
			logger.Int("status", rec.status),
			logger.Duration("duration", time.Since(start)),
		}
		switch {
		case httperror.IsServerError(rec.status):
			log.Error(r.Context(), eventAdminRequest, "admin request failed", rec.err, fields...)
		case httperror.IsClientError(rec.status):
			log.Warn(r.Context(), eventAdminRequest, "admin request rejected", logger.WithErr(fields, rec.err)...)
		default:
			log.Info(r.Context(), eventAdminRequest, "admin request", fields...)
		}
	})
}

// statusRecorder remembers the status a handler wrote and the error it
// recorded, for the request's one log record.
type statusRecorder struct {
	http.ResponseWriter
	status int
	err    error
}

// recordError hands err to the request log, when w is the logging recorder.
func recordError(w http.ResponseWriter, err error) {
	if rec, ok := w.(*statusRecorder); ok {
		rec.err = err
	}
}

func (s *statusRecorder) WriteHeader(status int) {
	s.status = status
	s.ResponseWriter.WriteHeader(status)
}
