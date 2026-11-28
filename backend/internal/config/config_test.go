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
				Modbus:          wantModbus,
				Auth:            wantAuth,
				RelayLabels:     []string{"Fan 1", "Heater", "Lighting", "Aux Power", "Pump", "Alarm", "Spare 7", "Spare 8"},
				FanControlRules: wantFanControlRules,
				PrometheusURL:   "http://prometheus:9090",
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
				Modbus:          wantModbus,
				Auth:            wantAuth,
				RelayLabels:     []string{"Fan 1", "Heater", "Lighting", "Aux Power", "Pump", "Alarm", "Spare 7", "Spare 8"},
				FanControlRules: wantFanControlRules,
				PrometheusURL:   "http://prometheus:9090",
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
		"the identity service's public key path missing": {
			remove:       []string{"JWT_PUBLIC_KEY_PATH"},
			wantProblems: []string{"JWT_PUBLIC_KEY_PATH"},
		},
		"labels for fewer than eight Channels": {
			change:       map[string]string{"RELAY_LABELS": "Fan 1,Heater"},
			wantProblems: []string{"RELAY_LABELS"},
		},
		"a Channel without a label": {
			change:       map[string]string{"RELAY_LABELS": "Fan 1,Heater,,Aux Power,Pump,Alarm,Spare 7,Spare 8"},
			wantProblems: []string{"RELAY_LABELS"},
		},
		"Prometheus host missing": {
			remove:       []string{"PROMETHEUS_HOST"},
			wantProblems: []string{"PROMETHEUS_HOST"},
		},
		"a Prometheus port that isn't a port": {
			change:       map[string]string{"PROMETHEUS_HTTP_PORT": "http"},
			wantProblems: []string{"PROMETHEUS_HTTP_PORT"},
		},
		"Fan control rules missing": {
			remove:       []string{"FAN_CONTROL_RULES"},
			wantProblems: []string{"FAN_CONTROL_RULES"},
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
				Modbus:          wantModbus,
				Auth:            wantAuth,
				RelayLabels:     []string{"Fan 1", "Heater", "Lighting", "Aux Power", "Pump", "Alarm", "Spare 7", "Spare 8"},
				FanControlRules: wantFanControlRules,
				PrometheusURL:   "http://prometheus:9090",
			},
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
		"FAN_CONTROL_RULES":        "fan-1:1",
		"PROMETHEUS_HOST":          "prometheus",
		"PROMETHEUS_HTTP_PORT":     "9090",
		"MODBUS_SIM_HOST":          "modbus-sim",
		"MODBUS_POLL_INTERVAL":     "1s",
		"MODBUS_REQUEST_TIMEOUT":   "500ms",
		"JWT_PUBLIC_KEY_PATH":      "/run/keys/public/public.pem",
	}
}

// wantFanControlRules is the Fan control rules validVars describes.
var wantFanControlRules = []config.FanControlRule{{ID: "fan-1", Channel: 1}}

// wantAuth is the Auth section validVars describes.
var wantAuth = config.Auth{PublicKeyPath: "/run/keys/public/public.pem"}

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

// Fan control rules are wiring (ADR 0014): each problem is its own reason,
// naming the entry or rule, so stderr says exactly what to fix.
func TestFanControlRules(t *testing.T) {
	tests := map[string]struct {
		rules       string
		want        []config.FanControlRule
		wantReasons []string
	}{
		"several rules, in configured order": {
			rules: "fan-1:1,booster:7",
			want:  []config.FanControlRule{{ID: "fan-1", Channel: 1}, {ID: "booster", Channel: 7}},
		},
		"a rule driving two Channels, and a Channel with two rules": {
			rules: "fan-1:1, fan-1:7 ,booster:7",
			want:  []config.FanControlRule{{ID: "fan-1", Channel: 1}, {ID: "fan-1", Channel: 7}, {ID: "booster", Channel: 7}},
		},
		"five rules is the most": {
			rules: "a:1,b:2,c:3,d:4,e:5,e:6",
			want: []config.FanControlRule{
				{ID: "a", Channel: 1}, {ID: "b", Channel: 2}, {ID: "c", Channel: 3},
				{ID: "d", Channel: 4}, {ID: "e", Channel: 5}, {ID: "e", Channel: 6},
			},
		},
		"an entry that isn't id:channel": {
			rules:       "fan-1:1,heater",
			wantReasons: []string{`entry "heater" must be id:channel`},
		},
		"an empty entry": {
			rules:       "fan-1:1,",
			wantReasons: []string{`entry "" must be id:channel`},
		},
		"an id with capitals and a space": {
			rules:       "Fan 2:3",
			wantReasons: []string{`rule id "Fan 2" must be 1-32 lowercase letters, digits and -`},
		},
		"an id in capitals": {
			rules:       "FAN-1:1",
			wantReasons: []string{`rule id "FAN-1" must be 1-32 lowercase letters, digits and -`},
		},
		"an id longer than 32": {
			rules:       "a-very-long-rule-id-of-33-letters:1",
			wantReasons: []string{`rule id "a-very-long-rule-id-of-33-letters" must be 1-32 lowercase letters, digits and -`},
		},
		"an empty id": {
			rules:       ":1",
			wantReasons: []string{`rule id "" must be 1-32 lowercase letters, digits and -`},
		},
		"a Channel the relay card doesn't have": {
			rules:       "pump:9",
			wantReasons: []string{`rule "pump": Channel 9 isn't on the relay card (1 to 8)`},
		},
		"a Channel that isn't a number": {
			rules:       "pump:x",
			wantReasons: []string{`rule "pump": Channel x isn't on the relay card (1 to 8)`},
		},
		"the same entry twice": {
			rules:       "fan-1:1,fan-1:1",
			wantReasons: []string{`entry "fan-1:1" is listed twice`},
		},
		"more than five rules": {
			rules:       "a:1,b:2,c:3,d:4,e:5,f:6",
			wantReasons: []string{"at most 5 rules are supported, found 6 (a, b, c, d, e, f)"},
		},
		"every problem reported at once": {
			rules: "fan-1:1,Fan 2:3,pump:9,fan-1:1,heater",
			wantReasons: []string{
				`rule id "Fan 2" must be 1-32 lowercase letters, digits and -`,
				`rule "pump": Channel 9 isn't on the relay card (1 to 8)`,
				`entry "fan-1:1" is listed twice`,
				`entry "heater" must be id:channel`,
			},
		},
	}

	for name, tc := range tests {
		t.Run(name, func(t *testing.T) {
			vars := validVars()
			vars["FAN_CONTROL_RULES"] = tc.rules

			got, err := config.LoadServer(lookupFrom(vars))

			if diff := cmp.Diff(tc.wantReasons, problemReasons(t, err, "FAN_CONTROL_RULES")); diff != "" {
				t.Fatalf("reasons mismatch (-want +got):\n%s", diff)
			}
			if diff := cmp.Diff(tc.want, got.FanControlRules); diff != "" {
				t.Fatalf("rules mismatch (-want +got):\n%s", diff)
			}
		})
	}
}

// problemReasons returns the reasons err gives for variable, or nil if none.
func problemReasons(t *testing.T, err error, variable string) []string {
	t.Helper()
	if err == nil {
		return nil
	}
	var envErr *env.Error
	if !errors.As(err, &envErr) {
		t.Fatalf("want *env.Error, got %T: %v", err, err)
	}
	var reasons []string
	for _, p := range envErr.Problems {
		if p.Variable == variable {
			reasons = append(reasons, p.Reason)
		}
	}
	return reasons
}
