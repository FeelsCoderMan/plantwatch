package simulator

import (
	"context"
	"fmt"
	"net"
	"strconv"

	"github.com/simonvetter/modbus"

	"github.com/FeelsCoderMan/plantwatch/backend/internal/pkg/logger"
)

// ServerConfig is where one Device listens and which unit ID it answers to.
type ServerConfig struct {
	Host   string // interface to bind; empty means every interface
	Port   int
	UnitID uint8
}

// DeviceServer serves one Device over Modbus TCP on its own port (ADR 0005).
type DeviceServer struct {
	cfg     ServerConfig
	handler modbus.RequestHandler
	log     *logger.Logger
}

// NewSensorServer returns a server for sensor; call Run to serve.
func NewSensorServer(cfg ServerConfig, sensor *Sensor, log *logger.Logger) *DeviceServer {
	return &DeviceServer{cfg: cfg, handler: sensorHandler{unitID: cfg.UnitID, sensor: sensor}, log: log}
}

// NewRelayCardServer returns a server for card; call Run to serve.
func NewRelayCardServer(cfg ServerConfig, card *RelayCard, log *logger.Logger) *DeviceServer {
	return &DeviceServer{cfg: cfg, handler: relayCardHandler{unitID: cfg.UnitID, card: card}, log: log}
}

// Run serves until ctx is cancelled, then stops the listener.
func (s *DeviceServer) Run(ctx context.Context) error {
	srv, err := modbus.NewServer(&modbus.ServerConfiguration{
		URL:        "tcp://" + net.JoinHostPort(s.cfg.Host, strconv.Itoa(s.cfg.Port)),
		Timeout:    idleClientTimeout,
		MaxClients: maxClients,
		Logger:     s.log.AsStdLogger(eventModbusServer),
	}, s.handler)
	if err != nil {
		return fmt.Errorf("create modbus server: %w", err)
	}
	if err := srv.Start(); err != nil {
		return fmt.Errorf("start modbus server: %w", err)
	}
	<-ctx.Done()
	if err := srv.Stop(); err != nil {
		return fmt.Errorf("stop modbus server: %w", err)
	}
	return nil
}
