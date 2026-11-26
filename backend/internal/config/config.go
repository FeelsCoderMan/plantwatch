// Package config is each binary's start-up support: which environment
// variables it needs and how each one is parsed (no defaults: every variable
// a binary reads must be set), the logger built from them, and the process
// exit codes. Only cmd/* and internal/app import it.
package config

import (
	"net"
	"slices"
	"strconv"
	"time"

	"github.com/FeelsCoderMan/plantwatch/backend/internal/pkg/env"
	"github.com/FeelsCoderMan/plantwatch/backend/internal/pkg/logger"
)

// Server is the HTTP server's configuration. Only its main sees all of it;
// each module receives its own section.
type Server struct {
	Log            Log
	HTTP           HTTP
	Postgres       Postgres
	Modbus         Modbus
	Auth           Auth
	RelayLabels    []string // Channel n's label at n-1 (exactly device.RelayChannels)
	AutoFanChannel int      // the relay card Channel Fan control drives (1-based)
	PrometheusURL  string   // where the backend asks Prometheus its fixed questions
}

// Auth is how sessions are signed and kept, and the demo Users' passwords
// (ADR 0009). Signing moves to the identity service later.
type Auth struct {
	SigningKey       []byte        // HS256 key, at least minSigningKeyBytes
	TokenTTL         time.Duration // how long a session lasts
	CookieSecure     bool          // send the session cookie over HTTPS only
	ViewerPassword   string        // the seeded viewer's password (demo only)
	OperatorPassword string        // the seeded operator's password (demo only)
}

// Modbus is how the backend reaches and Polls the Devices.
type Modbus struct {
	SimHost        string       // where the Simulator runs
	Sensor         ModbusDevice // the Sensor's port and unit ID, shared with the Simulator
	RelayCard      ModbusDevice // the relay card's port and unit ID, shared with the Simulator
	PollInterval   time.Duration
	RequestTimeout time.Duration // must be shorter than PollInterval
}

// Migrate is the migration tool's configuration: no HTTP settings.
type Migrate struct {
	Log      Log
	Postgres Postgres
}

// Simulator is the Modbus Simulator's configuration: its Devices, no database.
type Simulator struct {
	Log        Log
	Sensor     ModbusDevice
	RelayCard  ModbusDevice
	SensorTick time.Duration // how often the Sensor's random walk steps
	AdminPort  int           // where the admin API (Fault injection) listens
}

// ModbusDevice is where one Device listens and which unit ID it answers to.
// The Simulator serves it there and the backend polls it there.
type ModbusDevice struct {
	Port   int
	UnitID uint8
}

// Log configures the process logger.
type Log struct {
	Level  logger.Level
	Format logger.Format
}

// HTTP configures the API server.
type HTTP struct {
	Port            int
	ShutdownTimeout time.Duration
}

// ListenAddr is the address the server binds: every interface, on Port.
func (h HTTP) ListenAddr() string {
	return net.JoinHostPort("", strconv.Itoa(h.Port))
}

// Postgres holds the device database connection settings. Its fields match
// postgres.Options one for one, so an app converts it with postgres.Options(pg);
// keep the two in step (the conversion fails to compile otherwise).
type Postgres struct {
	Host           string
	Port           int
	User           string
	Password       string
	DB             string
	SSLMode        SSLMode
	ConnectTimeout time.Duration // total time to keep retrying the first connection
}

// LogSettings returns the logger section; Load uses it to build the logger.
func (s Server) LogSettings() Log { return s.Log }

// LogSettings returns the logger section; Load uses it to build the logger.
func (m Migrate) LogSettings() Log { return m.Log }

// LogSettings returns the logger section; Load uses it to build the logger.
func (s Simulator) LogSettings() Log { return s.Log }

// LoadServer reads the server's variables through lookup (os.LookupEnv in
// production). On failure it returns an *env.Error listing every problem.
func LoadServer(lookup func(string) (string, bool)) (Server, error) {
	return load(lookup, readServer)
}

// LoadMigrate reads the migration tool's variables, as LoadServer does.
func LoadMigrate(lookup func(string) (string, bool)) (Migrate, error) {
	return load(lookup, readMigrate)
}

// LoadSimulator reads the Simulator's variables, as LoadServer does.
func LoadSimulator(lookup func(string) (string, bool)) (Simulator, error) {
	return load(lookup, readSimulator)
}

// Variables returns every variable any binary reads, each once, in order of
// first use. .env.example must declare exactly these.
func Variables() []string {
	var names []string
	all := slices.Concat(keysOf(readServer), keysOf(readMigrate), keysOf(readSimulator))
	for _, k := range all {
		if !slices.Contains(names, k) {
			names = append(names, k)
		}
	}
	return names
}

func readServer(r *env.Reader) Server {
	return Server{
		Log: readLog(r), HTTP: readHTTP(r), Postgres: readPostgres(r), Modbus: readModbus(r), Auth: readAuth(r),
		RelayLabels:    env.Parse(r, "RELAY_LABELS", parseRelayLabels),
		AutoFanChannel: env.Parse(r, "AUTO_FAN_CHANNEL", parseChannel),
		PrometheusURL:  env.Parse(r, "PROMETHEUS_URL", parseHTTPURL),
	}
}

func readMigrate(r *env.Reader) Migrate {
	return Migrate{Log: readLog(r), Postgres: readPostgres(r)}
}

func readSimulator(r *env.Reader) Simulator {
	return Simulator{
		Log:        readLog(r),
		Sensor:     readSensorDevice(r),
		RelayCard:  readRelayCardDevice(r),
		SensorTick: env.Parse(r, "SIM_SENSOR_TICK", env.PositiveDuration),
		AdminPort:  env.Parse(r, "SIM_ADMIN_PORT", env.Port),
	}
}

// readAuth reads the session and demo-User settings.
func readAuth(r *env.Reader) Auth {
	return Auth{
		SigningKey:       env.Parse(r, "JWT_SIGNING_KEY", parseSigningKey),
		TokenTTL:         env.Parse(r, "JWT_TTL", env.PositiveDuration),
		CookieSecure:     env.Parse(r, "SESSION_COOKIE_SECURE", env.Bool),
		ViewerPassword:   r.String("SEED_VIEWER_PASSWORD"),
		OperatorPassword: r.String("SEED_OPERATOR_PASSWORD"),
	}
}

// readModbus reads the backend's polling settings and checks the request
// timeout leaves room before the next Poll.
func readModbus(r *env.Reader) Modbus {
	m := Modbus{
		SimHost:        r.String("MODBUS_SIM_HOST"),
		Sensor:         readSensorDevice(r),
		RelayCard:      readRelayCardDevice(r),
		PollInterval:   env.Parse(r, "MODBUS_POLL_INTERVAL", env.PositiveDuration),
		RequestTimeout: env.Parse(r, "MODBUS_REQUEST_TIMEOUT", env.PositiveDuration),
	}
	if !fitsWithinInterval(m.RequestTimeout, m.PollInterval) {
		r.Reject("MODBUS_REQUEST_TIMEOUT", "must be shorter than MODBUS_POLL_INTERVAL")
	}
	return m
}

// readSensorDevice reads the Sensor's address, shared by Simulator and backend.
func readSensorDevice(r *env.Reader) ModbusDevice {
	return ModbusDevice{
		Port:   env.Parse(r, "MODBUS_SENSOR_PORT", env.Port),
		UnitID: env.Parse(r, "MODBUS_SENSOR_UNIT_ID", ParseUnitID),
	}
}

// readRelayCardDevice reads the relay card's address, shared by Simulator and backend.
func readRelayCardDevice(r *env.Reader) ModbusDevice {
	return ModbusDevice{
		Port:   env.Parse(r, "MODBUS_RELAY_PORT", env.Port),
		UnitID: env.Parse(r, "MODBUS_RELAY_UNIT_ID", ParseUnitID),
	}
}

// fitsWithinInterval reports whether a request timeout ends before the next
// Poll; unset (zero) values were already reported as problems, so they pass.
func fitsWithinInterval(timeout, interval time.Duration) bool {
	return timeout == 0 || interval == 0 || timeout < interval
}

func readLog(r *env.Reader) Log {
	return Log{
		Level:  env.Parse(r, "LOG_LEVEL", logger.ParseLevel),
		Format: env.Parse(r, "LOG_FORMAT", logger.ParseFormat),
	}
}

func readHTTP(r *env.Reader) HTTP {
	return HTTP{
		Port:            env.Parse(r, "BACKEND_HTTP_PORT", env.Port),
		ShutdownTimeout: env.Parse(r, "BACKEND_SHUTDOWN_TIMEOUT", env.PositiveDuration),
	}
}

func readPostgres(r *env.Reader) Postgres {
	return Postgres{
		Host:           r.String("POSTGRES_HOST"),
		Port:           env.Parse(r, "POSTGRES_PORT", env.Port),
		User:           r.String("POSTGRES_USER"),
		Password:       r.String("POSTGRES_PASSWORD"),
		DB:             r.String("POSTGRES_DB"),
		SSLMode:        env.Parse(r, "POSTGRES_SSLMODE", ParseSSLMode),
		ConnectTimeout: env.Parse(r, "DB_CONNECT_TIMEOUT", env.PositiveDuration),
	}
}

// load runs read over lookup and returns its result or every problem found.
func load[T any](lookup func(string) (string, bool), read func(*env.Reader) T) (T, error) {
	r := env.NewReader(lookup)
	cfg := read(r)
	if err := r.Err(); err != nil {
		var zero T
		return zero, err
	}
	return cfg, nil
}

// keysOf returns the variables read reads, by running it over an empty environment.
func keysOf[T any](read func(*env.Reader) T) []string {
	r := env.NewReader(func(string) (string, bool) { return "", false })
	read(r)
	return r.Keys()
}
