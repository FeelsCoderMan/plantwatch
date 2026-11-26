package simulator

import (
	"encoding/json"
	"net/http"

	"github.com/FeelsCoderMan/plantwatch/backend/internal/pkg/apperror"
)

// getTemperature answers how the Sensor's temperature is driven, and where
// it is now.
func (a admin) getTemperature(w http.ResponseWriter, _ *http.Request) {
	writeJSON(w, http.StatusOK, toDriveBody(a.sensor.Drive(), a.sensor.State().Temperature))
}

// putTemperature validates and sets the drive, answering with it.
func (a admin) putTemperature(w http.ResponseWriter, r *http.Request) {
	d, err := parseDrive(r)
	if err != nil {
		writeErr(w, err)
		return
	}
	a.sensor.SetDrive(d)
	writeJSON(w, http.StatusOK, toDriveBody(d, a.sensor.State().Temperature))
}

// driveBody is a drive as the admin API shows it: only the fields its mode
// uses, and the current temperature while walking or ramping.
type driveBody struct {
	Mode        DriveMode `json:"mode"`
	Value       *float64  `json:"value,omitempty"`
	To          *float64  `json:"to,omitempty"`
	PerSecond   *float64  `json:"per_second,omitempty"`
	Temperature *float64  `json:"temperature,omitempty"`
}

func toDriveBody(d Drive, now float64) driveBody {
	switch d.Mode {
	case DriveHold:
		return driveBody{Mode: d.Mode, Value: &d.Value}
	case DriveRamp:
		return driveBody{Mode: d.Mode, To: &d.To, PerSecond: &d.PerSecond, Temperature: &now}
	default:
		return driveBody{Mode: d.Mode, Temperature: &now}
	}
}

// driveRequest is a PUT body; pointers tell "absent" from 0.
type driveRequest struct {
	Mode      DriveMode `json:"mode"`
	Value     *float64  `json:"value"`
	To        *float64  `json:"to"`
	PerSecond *float64  `json:"per_second"`
}

// parseDrive reads and validates a PUT body; every problem is reported at once.
func parseDrive(r *http.Request) (Drive, error) {
	var req driveRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		return Drive{}, apperror.InvalidIf(&apperror.Problem{Code: codeInvalidJSON})
	}
	switch req.Mode {
	case DriveWalk:
		return Drive{Mode: DriveWalk}, nil
	case DriveHold:
		if err := apperror.InvalidIf(temperatureProblem(fieldValue, req.Value)); err != nil {
			return Drive{}, err
		}
		return Drive{Mode: DriveHold, Value: *req.Value}, nil
	case DriveRamp:
		if err := apperror.InvalidIf(temperatureProblem(fieldTo, req.To), rateProblem(req.PerSecond)); err != nil {
			return Drive{}, err
		}
		return Drive{Mode: DriveRamp, To: *req.To, PerSecond: *req.PerSecond}, nil
	default:
		return Drive{}, apperror.InvalidIf(&apperror.Problem{Field: fieldMode, Code: codeInvalidMode})
	}
}

// temperatureProblem: a temperature must be given and lie in the Sensor's
// specified range.
func temperatureProblem(field string, v *float64) *apperror.Problem {
	switch {
	case v == nil:
		return &apperror.Problem{Field: field, Code: codeRequired}
	case !isInSensorRange(*v):
		return &apperror.Problem{Field: field, Code: codeOutOfRange}
	default:
		return nil
	}
}

// isInSensorRange reports whether t lies in the Sensor's specified range.
func isInSensorRange(t float64) bool {
	return t >= minTemperature && t <= maxTemperature
}

// rateProblem: a ramp's rate must be given, positive, and no faster than
// maxRampRate.
func rateProblem(v *float64) *apperror.Problem {
	switch {
	case v == nil:
		return &apperror.Problem{Field: fieldPerSecond, Code: codeRequired}
	case !isValidRate(*v):
		return &apperror.Problem{Field: fieldPerSecond, Code: codeInvalidRate}
	default:
		return nil
	}
}

// isValidRate reports whether a ramp rate is positive and no faster than maxRampRate.
func isValidRate(perSecond float64) bool {
	return perSecond > 0 && perSecond <= maxRampRate
}
