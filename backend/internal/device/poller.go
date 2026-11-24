// Package device talks to Devices over Modbus: one poller per Device, each
// keeping a long-lived connection and handing every Poll's Measurements on.
package device

import (
	"context"
	"fmt"
	"net"
	"strconv"
	"time"

	"github.com/simonvetter/modbus"

	"github.com/FeelsCoderMan/plantwatch/backend/internal/measurement"
	"github.com/FeelsCoderMan/plantwatch/backend/internal/pkg/logger"
	"github.com/FeelsCoderMan/plantwatch/backend/internal/registers"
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

// SensorPoller Polls the Sensor and sends each Poll's batch to out. It never
// blocks on out: a full channel drops the batch (ADR 0007).
type SensorPoller struct {
	endpoint Endpoint
	timing   PollTiming
	out      chan<- []measurement.Measurement
	log      *logger.Logger
}

// NewSensorPoller returns a poller for the Sensor at endpoint; call Run.
func NewSensorPoller(endpoint Endpoint, timing PollTiming, out chan<- []measurement.Measurement, log *logger.Logger) *SensorPoller {
	return &SensorPoller{endpoint: endpoint, timing: timing, out: out, log: log}
}

// Run Polls immediately and then every Interval until ctx is cancelled, then
// closes the connection.
func (p *SensorPoller) Run(ctx context.Context) {
	conn := newConnection(p.endpoint, p.timing.Timeout)
	defer conn.close()

	ticker := time.NewTicker(p.timing.Interval)
	defer ticker.Stop()
	for {
		p.poll(ctx, conn)
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
		}
	}
}

// poll reads the Sensor once and hands the batch on, or logs why it couldn't.
func (p *SensorPoller) poll(ctx context.Context, conn *connection) {
	values, err := p.read(ctx, conn)
	if err != nil {
		p.log.Warn(ctx, eventDevicePollFailed, "poll failed",
			logger.String("device", string(measurement.DeviceSensor)), logger.Err(err))
		return
	}
	p.handOn(ctx, sensorBatch(values, time.Now().UTC()))
}

// read fetches and decodes the Sensor's register block.
func (p *SensorPoller) read(ctx context.Context, conn *connection) (registers.SensorValues, error) {
	regs, err := conn.readInputRegisters(ctx, registers.SensorTemperature, registers.SensorRegisterCount)
	if err != nil {
		return registers.SensorValues{}, err
	}
	return registers.DecodeSensor(regs)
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
	client   *modbus.ModbusClient
}

func newConnection(endpoint Endpoint, timeout time.Duration) *connection {
	return &connection{endpoint: endpoint, timeout: timeout}
}

// readInputRegisters reads quantity input registers from addr, (re)opening
// the connection first if needed. Any failure closes it.
func (c *connection) readInputRegisters(ctx context.Context, addr, quantity uint16) ([]uint16, error) {
	if err := c.ensureOpen(ctx); err != nil {
		return nil, err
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
