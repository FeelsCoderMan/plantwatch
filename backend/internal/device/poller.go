// Package device talks to Devices over Modbus: one poller per Device, each
// keeping a long-lived connection and handing every Poll's Measurements on.
package device

import (
	"context"
	"fmt"
	"math/rand/v2"
	"net"
	"strconv"
	"time"

	"github.com/simonvetter/modbus"

	"github.com/FeelsCoderMan/plantwatch/backend/internal/measurement"
	"github.com/FeelsCoderMan/plantwatch/backend/internal/pkg/logger"
	"github.com/FeelsCoderMan/plantwatch/backend/internal/registers"
	"github.com/FeelsCoderMan/plantwatch/backend/internal/wait"
)

// Endpoint is where a Device listens and the unit ID it answers to.
type Endpoint struct {
	Host   string
	Port   int
	UnitID uint8
}

// PollTiming is how often to Poll and how long one request may take.
type PollTiming struct {
	Interval time.Duration
	Timeout  time.Duration
}

// SensorPoller Polls the Sensor, sends each Poll's batch to out and reports
// each Poll's outcome to the board. It never blocks on out: a full channel
// drops the batch (ADR 0007).
type SensorPoller struct {
	endpoint Endpoint
	timing   PollTiming
	out      chan<- []measurement.Measurement
	board    *StatusBoard
	log      *logger.Logger
}

// NewSensorPoller returns a poller for the Sensor at endpoint; call Run.
func NewSensorPoller(endpoint Endpoint, timing PollTiming, out chan<- []measurement.Measurement, board *StatusBoard, log *logger.Logger) *SensorPoller {
	return &SensorPoller{endpoint: endpoint, timing: timing, out: out, board: board, log: log}
}

// Run Polls immediately, then again after the wait the Sensor's health asks
// for (the interval while healthy, backing off while failing), until ctx is
// cancelled; then it closes the connection.
func (p *SensorPoller) Run(ctx context.Context) {
	conn := newConnection(p.endpoint, p.timing.Timeout, p.log)
	defer conn.close()

	for {
		started := time.Now()
		health := p.poll(ctx, conn)
		pause := time.Until(started.Add(health.NextPollIn(p.timing.Interval, rand.Float64)))
		if !wait.For(ctx, pause) {
			return
		}
	}
}

// poll reads the Sensor once, hands the batch on, and records the outcome.
// A Poll cut short by shutdown says nothing about the Sensor, so it isn't
// recorded; Run is about to return anyway.
func (p *SensorPoller) poll(ctx context.Context, conn *connection) Health {
	values, err := p.read(ctx, conn)
	at := time.Now().UTC()
	if isShuttingDown(ctx) {
		return Health{}
	}
	if err != nil {
		p.log.Debug(ctx, eventDevicePollFailed, "poll failed",
			logger.String("device", string(measurement.DeviceSensor)), logger.Err(err))
		return p.board.Record(ctx, measurement.DeviceSensor, PollOutcome{At: at, Err: errorCode(err), Cause: err})
	}
	p.handOn(ctx, sensorBatch(values, at))
	return p.board.Record(ctx, measurement.DeviceSensor, PollOutcome{At: at})
}

// read fetches and decodes the Sensor's register block.
func (p *SensorPoller) read(ctx context.Context, conn *connection) (registers.SensorValues, error) {
	regs, err := conn.readInputRegisters(ctx, registers.SensorTemperature, registers.SensorRegisterCount)
	if err != nil {
		return registers.SensorValues{}, err
	}
	values, err := registers.DecodeSensor(regs)
	if err != nil {
		return registers.SensorValues{}, fmt.Errorf("%w: %w", errMalformed, err)
	}
	if !values.InSpecifiedRange() {
		return registers.SensorValues{}, fmt.Errorf("%w: %+v", errOutOfRange, values)
	}
	return values, nil
}

// isShuttingDown reports whether the poller has been asked to stop.
func isShuttingDown(ctx context.Context) bool {
	return ctx.Err() != nil
}

// handOn sends batch without blocking; a full channel drops it (ADR 0007).
func (p *SensorPoller) handOn(ctx context.Context, batch []measurement.Measurement) {
	select {
	case p.out <- batch:
	default:
		p.log.Warn(ctx, eventMeasurementsDropped, "measurement channel full; batch dropped",
			logger.String("device", string(measurement.DeviceSensor)))
	}
}

// sensorBatch turns one Poll's values into Measurements sharing at.
func sensorBatch(v registers.SensorValues, at time.Time) []measurement.Measurement {
	return []measurement.Measurement{
		{Device: measurement.DeviceSensor, Quantity: measurement.QuantityTemperature, Value: v.Temperature, MeasuredAt: at},
		{Device: measurement.DeviceSensor, Quantity: measurement.QuantityHumidity, Value: v.Humidity, MeasuredAt: at},
	}
}

// connection is one long-lived Modbus TCP connection, opened on first use and
// reopened on the next read after any failure.
type connection struct {
	endpoint Endpoint
	timeout  time.Duration
	log      *logger.Logger
	client   *modbus.ModbusClient
}

func newConnection(endpoint Endpoint, timeout time.Duration, log *logger.Logger) *connection {
	return &connection{endpoint: endpoint, timeout: timeout, log: log}
}

// readInputRegisters reads quantity input registers from addr, (re)opening
// the connection first if needed. Any failure closes it.
func (c *connection) readInputRegisters(ctx context.Context, addr, quantity uint16) ([]uint16, error) {
	if err := c.ensureOpen(ctx); err != nil {
		return nil, fmt.Errorf("%w: %w", errConnect, err)
	}
	regs, err := c.client.ReadRegisters(addr, quantity, modbus.INPUT_REGISTER)
	if err != nil {
		c.close()
		return nil, fmt.Errorf("read input registers: %w", err)
	}
	return regs, nil
}

// ensureOpen connects if no connection is held. The library's own connect
// has a fixed 5 s timeout and no context, so we first resolve and test-connect
// ourselves, bounded by ctx and the request timeout, and then let the library
// connect to the address that just answered.
func (c *connection) ensureOpen(ctx context.Context) error {
	if c.isOpen() {
		return nil
	}
	addr, err := c.reachableAddr(ctx)
	if err != nil {
		return err
	}
	client, err := modbus.NewClient(&modbus.ClientConfiguration{
		URL:     "tcp://" + addr,
		Timeout: c.timeout,
		Logger:  logger.Discard().AsStdLogger(eventModbusClient), // every failure it reports is returned to us and logged once by us
	})
	if err != nil {
		return fmt.Errorf("create modbus client: %w", err)
	}
	if err := client.Open(); err != nil {
		return fmt.Errorf("connect: %w", err)
	}
	if err := client.SetUnitId(c.endpoint.UnitID); err != nil {
		_ = client.Close()
		return fmt.Errorf("set unit id: %w", err)
	}
	c.client = client
	return nil
}

// reachableAddr resolves the endpoint and opens a throwaway TCP connection to
// it within the request timeout, returning the IP:port that answered.
func (c *connection) reachableAddr(ctx context.Context) (string, error) {
	ctx, cancel := context.WithTimeout(ctx, c.timeout)
	defer cancel()
	probe, err := (&net.Dialer{}).DialContext(ctx, "tcp", net.JoinHostPort(c.endpoint.Host, strconv.Itoa(c.endpoint.Port)))
	if err != nil {
		return "", fmt.Errorf("connect: %w", err)
	}
	addr := probe.RemoteAddr().String()
	_ = probe.Close()
	return addr, nil
}

// isOpen reports whether a connection is currently held.
func (c *connection) isOpen() bool {
	return c.client != nil
}

func (c *connection) close() {
	if c.isOpen() {
		_ = c.client.Close()
		c.client = nil
	}
}
