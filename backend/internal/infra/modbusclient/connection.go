package modbusclient

import (
	"context"
	"fmt"
	"net"
	"strconv"

	"github.com/simonvetter/modbus"

	"github.com/FeelsCoderMan/plantwatch/backend/internal/pkg/logger"
)

// connection is one long-lived Modbus TCP connection, opened on first use and
// reopened on the next read after any failure.
type connection struct {
	endpoint Endpoint
	client   *modbus.ModbusClient
}

func newConnection(endpoint Endpoint) *connection {
	return &connection{endpoint: endpoint}
}

// readInputRegisters reads quantity input registers from addr.
func (c *connection) readInputRegisters(ctx context.Context, addr, quantity uint16) ([]uint16, error) {
	return request(ctx, c, "read input registers", func(client *modbus.ModbusClient) ([]uint16, error) {
		return client.ReadRegisters(addr, quantity, modbus.INPUT_REGISTER)
	})
}

// readCoils reads quantity coils from addr.
func (c *connection) readCoils(ctx context.Context, addr, quantity uint16) ([]bool, error) {
	return request(ctx, c, "read coils", func(client *modbus.ModbusClient) ([]bool, error) {
		return client.ReadCoils(addr, quantity)
	})
}

// writeCoil sets the coil at addr.
func (c *connection) writeCoil(ctx context.Context, addr uint16, on bool) error {
	_, err := request(ctx, c, "write coil", func(client *modbus.ModbusClient) (struct{}, error) {
		return struct{}{}, client.WriteCoil(addr, on)
	})
	return err
}

// request runs one Modbus request on c, (re)opening the connection first if
// needed. Any failure closes it, so the next request reconnects.
func request[T any](ctx context.Context, c *connection, what string, do func(*modbus.ModbusClient) (T, error)) (T, error) {
	var zero T
	if err := c.ensureOpen(ctx); err != nil {
		return zero, fmt.Errorf("%w: %w", errConnect, err)
	}
	out, err := do(c.client)
	if err != nil {
		c.close()
		return zero, fmt.Errorf("%s: %w", what, err)
	}
	return out, nil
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
		Timeout: c.endpoint.Timeout,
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
	ctx, cancel := context.WithTimeout(ctx, c.endpoint.Timeout)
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
