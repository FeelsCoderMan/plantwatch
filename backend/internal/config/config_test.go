package config_test

import (
	"errors"
	"maps"
	"testing"
	"time"

	"github.com/google/go-cmp/cmp"
	"github.com/google/go-cmp/cmp/cmpopts"

	"github.com/FeelsCoderMan/plantwatch/backend/internal/config"
	"github.com/FeelsCoderMan/plantwatch/backend/internal/pkg/env"
	"github.com/FeelsCoderMan/plantwatch/backend/internal/pkg/logger"
)

func TestLoadServer(t *testing.T) {
	tests := map[string]struct {
		change       map[string]string // overrides applied to validVars; "" empties a value
		remove       []string          // variables deleted from validVars
		want         config.Server
		wantProblems []string // variables reported as missing or invalid
	}{
		"valid environment": {
			want: config.Server{
				Log:  config.Log{Level: logger.LevelInfo, Format: logger.FormatJSON},
				HTTP: config.HTTP{Port: 8080, ShutdownTimeout: 10 * time.Second},
				Postgres: config.Postgres{
					Host: "postgres", Port: 5432, User: "plantwatch", Password: "s3cret",
					DB: "plantwatch", SSLMode: config.SSLModeDisable, ConnectTimeout: 30 * time.Second,
				},
				Modbus:         wantModbus,
				Auth:           wantAuth,
				RelayLabels:    []string{"Fan 1", "Heater", "Lighting", "Aux Power", "Pump", "Alarm", "Spare 7", "Spare 8"},
				AutoFanChannel: 1,
				PrometheusURL:  "http://prometheus:9090",
			},
		},
		"missing variable": {
			remove:       []string{"POSTGRES_HOST"},
			wantProblems: []string{"POSTGRES_HOST"},
		},
		"empty value counts as missing": {
			change:       map[string]string{"POSTGRES_PASSWORD": ""},
			wantProblems: []string{"POSTGRES_PASSWORD"},
		},
		"unknown log format": {
			change:       map[string]string{"LOG_FORMAT": "yaml"},
			wantProblems: []string{"LOG_FORMAT"},
		},
		"unknown log level": {
			change:       map[string]string{"LOG_LEVEL": "loud"},
			wantProblems: []string{"LOG_LEVEL"},
		},
		"port not a number": {
			change:       map[string]string{"POSTGRES_PORT": "abc"},
			wantProblems: []string{"POSTGRES_PORT"},
		},
		"port out of range": {
			change:       map[string]string{"POSTGRES_PORT": "70000"},
			wantProblems: []string{"POSTGRES_PORT"},
		},
		"duration not positive": {
			change:       map[string]string{"BACKEND_SHUTDOWN_TIMEOUT": "-5s"},
			wantProblems: []string{"BACKEND_SHUTDOWN_TIMEOUT"},
		},
		"duration unparsable": {
			change:       map[string]string{"DB_CONNECT_TIMEOUT": "soon"},
			wantProblems: []string{"DB_CONNECT_TIMEOUT"},
		},
		"sslmode allow accepted": {
			change: map[string]string{"POSTGRES_SSLMODE": "allow"},
			want: config.Server{
				Log:  config.Log{Level: logger.LevelInfo, Format: logger.FormatJSON},
				HTTP: config.HTTP{Port: 8080, ShutdownTimeout: 10 * time.Second},
				Postgres: config.Postgres{
					Host: "postgres", Port: 5432, User: "plantwatch", Password: "s3cret",
					DB: "plantwatch", SSLMode: config.SSLModeAllow, ConnectTimeout: 30 * time.Second,
				},
				Modbus:         wantModbus,
				Auth:           wantAuth,
				RelayLabels:    []string{"Fan 1", "Heater", "Lighting", "Aux Power", "Pump", "Alarm", "Spare 7", "Spare 8"},
				AutoFanChannel: 1,
				PrometheusURL:  "http://prometheus:9090",
			},
		},
		"request timeout equal to the poll interval": {
			change:       map[string]string{"MODBUS_REQUEST_TIMEOUT": "1s"},
			wantProblems: []string{"MODBUS_REQUEST_TIMEOUT"},
		},
		"request timeout longer than the poll interval": {
			change:       map[string]string{"MODBUS_REQUEST_TIMEOUT": "2s"},
			wantProblems: []string{"MODBUS_REQUEST_TIMEOUT"},
		},
		"simulator host missing": {
			remove:       []string{"MODBUS_SIM_HOST"},
			wantProblems: []string{"MODBUS_SIM_HOST"},
		},
		"sslmode not supported": {
			change:       map[string]string{"POSTGRES_SSLMODE": "verify-full"},
			wantProblems: []string{"POSTGRES_SSLMODE"},
		},
		"signing key missing": {
			remove:       []string{"JWT_SIGNING_KEY"},
			wantProblems: []string{"JWT_SIGNING_KEY"},
		},
		"signing key too short to be safe": {
			change:       map[string]string{"JWT_SIGNING_KEY": "short-key"},
			wantProblems: []string{"JWT_SIGNING_KEY"},
		},
		"cookie security not a boolean": {
			change:       map[string]string{"SESSION_COOKIE_SECURE": "maybe"},
			wantProblems: []string{"SESSION_COOKIE_SECURE"},
		},
		"labels for fewer than eight Channels": {
			change:       map[string]string{"RELAY_LABELS": "Fan 1,Heater"},
			wantProblems: []string{"RELAY_LABELS"},
		},
		"a Channel without a label": {
			change:       map[string]string{"RELAY_LABELS": "Fan 1,Heater,,Aux Power,Pump,Alarm,Spare 7,Spare 8"},
			wantProblems: []string{"RELAY_LABELS"},
		},
		"a Prometheus address that isn't an http(s) URL": {
			change:       map[string]string{"PROMETHEUS_URL": "prometheus:9090"},
			wantProblems: []string{"PROMETHEUS_URL"},
		},
		"a fan Channel the relay card doesn't have": {
			change:       map[string]string{"AUTO_FAN_CHANNEL": "9"},
			wantProblems: []string{"AUTO_FAN_CHANNEL"},
		},
		"a fan Channel that isn't a number": {
			change:       map[string]string{"AUTO_FAN_CHANNEL": "fan"},
			wantProblems: []string{"AUTO_FAN_CHANNEL"},
		},
		"labels are trimmed": {
			change: map[string]string{"RELAY_LABELS": " Fan 1 ,Heater,Lighting,Aux Power,Pump,Alarm,Spare 7, Spare 8"},
			want: config.Server{
				Log:  config.Log{Level: logger.LevelInfo, Format: logger.FormatJSON},
				HTTP: config.HTTP{Port: 8080, ShutdownTimeout: 10 * time.Second},
				Postgres: config.Postgres{
					Host: "postgres", Port: 5432, User: "plantwatch", Password: "s3cret",
					DB: "plantwatch", SSLMode: config.SSLModeDisable, ConnectTimeout: 30 * time.Second,
				},
				Modbus:         wantModbus,
				Auth:           wantAuth,
				RelayLabels:    []string{"Fan 1", "Heater", "Lighting", "Aux Power", "Pump", "Alarm", "Spare 7", "Spare 8"},
				AutoFanChannel: 1,
				PrometheusURL:  "http://prometheus:9090",
			},
		},
		"a demo password missing": {
			remove:       []string{"SEED_OPERATOR_PASSWORD"},
			wantProblems: []string{"SEED_OPERATOR_PASSWORD"},
		},
		"every problem reported at once": {
			remove:       []string{"POSTGRES_HOST"},
			change:       map[string]string{"LOG_FORMAT": "yaml", "POSTGRES_PORT": "abc"},
			wantProblems: []string{"POSTGRES_HOST", "LOG_FORMAT", "POSTGRES_PORT"},
		},
	}

	for name, tc := range tests {
		t.Run(name, func(t *testing.T) {
			vars := validVars()
			maps.Copy(vars, tc.change)
			for _, k := range tc.remove {
				delete(vars, k)
			}

			got, err := config.LoadServer(lookupFrom(vars))

			if diff := cmp.Diff(tc.wantProblems, problemVariables(t, err), cmpopts.SortSlices(func(a, b string) bool { return a < b })); diff != "" {
				t.Fatalf("problem variables mismatch (-want +got):\n%s", diff)
			}
			if diff := cmp.Diff(tc.want, got); diff != "" {
				t.Fatalf("config mismatch (-want +got):\n%s", diff)
			}
		})
	}
}

func TestLoadMigrate(t *testing.T) {
	tests := map[string]struct {
		remove       []string
		want         config.Migrate
		wantProblems []string
	}{
		"does not need HTTP variables": {
			remove: []string{"BACKEND_HTTP_PORT", "BACKEND_SHUTDOWN_TIMEOUT"},
			want: config.Migrate{
				Log: config.Log{Level: logger.LevelInfo, Format: logger.FormatJSON},
				Postgres: config.Postgres{
					Host: "postgres", Port: 5432, User: "plantwatch", Password: "s3cret",
					DB: "plantwatch", SSLMode: config.SSLModeDisable, ConnectTimeout: 30 * time.Second,
				},
			},
		},
		"still needs database variables": {
			remove:       []string{"POSTGRES_HOST"},
			wantProblems: []string{"POSTGRES_HOST"},
		},
	}

	for name, tc := range tests {
		t.Run(name, func(t *testing.T) {
			vars := validVars()
			for _, k := range tc.remove {
				delete(vars, k)
			}

			got, err := config.LoadMigrate(lookupFrom(vars))

			if diff := cmp.Diff(tc.wantProblems, problemVariables(t, err)); diff != "" {
				t.Fatalf("problem variables mismatch (-want +got):\n%s", diff)
			}
			if diff := cmp.Diff(tc.want, got); diff != "" {
				t.Fatalf("config mismatch (-want +got):\n%s", diff)
			}
		})
	}
}

func TestLoadSimulator(t *testing.T) {
	tests := map[string]struct {
		change       map[string]string
		remove       []string
		want         config.Simulator
		wantProblems []string
	}{
		"valid environment, no database or HTTP variables needed": {
			remove: []string{"POSTGRES_HOST", "POSTGRES_PASSWORD", "BACKEND_HTTP_PORT"},
			want: config.Simulator{
				Log:        config.Log{Level: logger.LevelInfo, Format: logger.FormatJSON},
				Sensor:     config.ModbusDevice{Port: 5020, UnitID: 1},
				RelayCard:  config.ModbusDevice{Port: 5021, UnitID: 2},
				SensorTick: time.Second,
				AdminPort:  8081,
			},
		},
		"lowest unit ID accepted": {
			change: map[string]string{"MODBUS_SENSOR_UNIT_ID": "1"},
			want: config.Simulator{
				Log:        config.Log{Level: logger.LevelInfo, Format: logger.FormatJSON},
				Sensor:     config.ModbusDevice{Port: 5020, UnitID: 1},
				RelayCard:  config.ModbusDevice{Port: 5021, UnitID: 2},
				SensorTick: time.Second,
				AdminPort:  8081,
			},
		},
		"highest unit ID accepted": {
			change: map[string]string{"MODBUS_SENSOR_UNIT_ID": "247"},
			want: config.Simulator{
				Log:        config.Log{Level: logger.LevelInfo, Format: logger.FormatJSON},
				Sensor:     config.ModbusDevice{Port: 5020, UnitID: 247},
				RelayCard:  config.ModbusDevice{Port: 5021, UnitID: 2},
				SensorTick: time.Second,
				AdminPort:  8081,
			},
		},
		"unit ID 0 is broadcast, not a device": {
			change:       map[string]string{"MODBUS_SENSOR_UNIT_ID": "0"},
			wantProblems: []string{"MODBUS_SENSOR_UNIT_ID"},
		},
		"unit ID 248 is reserved": {
			change:       map[string]string{"MODBUS_SENSOR_UNIT_ID": "248"},
			wantProblems: []string{"MODBUS_SENSOR_UNIT_ID"},
		},
		"unit ID not a number": {
			change:       map[string]string{"MODBUS_SENSOR_UNIT_ID": "one"},
			wantProblems: []string{"MODBUS_SENSOR_UNIT_ID"},
		},
		"tick missing": {
			remove:       []string{"SIM_SENSOR_TICK"},
			wantProblems: []string{"SIM_SENSOR_TICK"},
		},
		"admin port missing": {
			remove:       []string{"SIM_ADMIN_PORT"},
			wantProblems: []string{"SIM_ADMIN_PORT"},
		},
	}

	for name, tc := range tests {
		t.Run(name, func(t *testing.T) {
			vars := validVars()
			maps.Copy(vars, tc.change)
			for _, k := range tc.remove {
				delete(vars, k)
			}

			got, err := config.LoadSimulator(lookupFrom(vars))

			if diff := cmp.Diff(tc.wantProblems, problemVariables(t, err)); diff != "" {
				t.Fatalf("problem variables mismatch (-want +got):\n%s", diff)
			}
			if diff := cmp.Diff(tc.want, got); diff != "" {
				t.Fatalf("config mismatch (-want +got):\n%s", diff)
			}
		})
	}
}

func validVars() map[string]string {
	return map[string]string{
		"LOG_LEVEL":                "info",
		"LOG_FORMAT":               "json",
		"BACKEND_HTTP_PORT":        "8080",
		"BACKEND_SHUTDOWN_TIMEOUT": "10s",
		"POSTGRES_HOST":            "postgres",
		"POSTGRES_PORT":            "5432",
		"POSTGRES_USER":            "plantwatch",
		"POSTGRES_PASSWORD":        "s3cret",
		"POSTGRES_DB":              "plantwatch",
		"POSTGRES_SSLMODE":         "disable",
		"DB_CONNECT_TIMEOUT":       "30s",
		"MODBUS_SENSOR_PORT":       "5020",
		"MODBUS_SENSOR_UNIT_ID":    "1",
		"SIM_SENSOR_TICK":          "1s",
		"SIM_ADMIN_PORT":           "8081",
		"MODBUS_RELAY_PORT":        "5021",
		"MODBUS_RELAY_UNIT_ID":     "2",
		"RELAY_LABELS":             "Fan 1,Heater,Lighting,Aux Power,Pump,Alarm,Spare 7,Spare 8",
		"AUTO_FAN_CHANNEL":         "1",
		"PROMETHEUS_URL":           "http://prometheus:9090",
		"MODBUS_SIM_HOST":          "modbus-sim",
		"MODBUS_POLL_INTERVAL":     "1s",
		"MODBUS_REQUEST_TIMEOUT":   "500ms",
		"JWT_SIGNING_KEY":          "0123456789abcdef0123456789abcdef",
		"JWT_TTL":                  "8h",
		"SESSION_COOKIE_SECURE":    "false",
		"SEED_VIEWER_PASSWORD":     "viewer-demo",
		"SEED_OPERATOR_PASSWORD":   "operator-demo",
	}
}

// wantAuth is the Auth section validVars describes.
var wantAuth = config.Auth{
	SigningKey:       []byte("0123456789abcdef0123456789abcdef"),
	TokenTTL:         8 * time.Hour,
	CookieSecure:     false,
	ViewerPassword:   "viewer-demo",
	OperatorPassword: "operator-demo",
}

func lookupFrom(vars map[string]string) func(string) (string, bool) {
	return func(key string) (string, bool) {
		v, ok := vars[key]
		return v, ok
	}
}

// problemVariables returns the variables named in err, or nil if err is nil.
func problemVariables(t *testing.T, err error) []string {
	t.Helper()
	if err == nil {
		return nil
	}
	var envErr *env.Error
	if !errors.As(err, &envErr) {
		t.Fatalf("want *env.Error, got %T: %v", err, err)
	}
	vars := make([]string, len(envErr.Problems))
	for i, p := range envErr.Problems {
		vars[i] = p.Variable
	}
	return vars
}
