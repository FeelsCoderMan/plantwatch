package sim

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

// SensorServer serves one Sensor over Modbus TCP on its own port.
type SensorServer struct {
	cfg    ServerConfig
	sensor *Sensor
	log    *logger.Logger
}

// NewSensorServer returns a server for sensor; call Run to serve.
func NewSensorServer(cfg ServerConfig, sensor *Sensor, log *logger.Logger) *SensorServer {
	return &SensorServer{cfg: cfg, sensor: sensor, log: log}
}

// Run serves until ctx is cancelled, then stops the listener.
func (s *SensorServer) Run(ctx context.Context) error {
	srv, err := modbus.NewServer(&modbus.ServerConfiguration{
		URL:        "tcp://" + net.JoinHostPort(s.cfg.Host, strconv.Itoa(s.cfg.Port)),
		Timeout:    idleClientTimeout,
		MaxClients: maxClients,
		Logger:     s.log.AsStdLogger(eventModbusServer),
	}, sensorHandler{unitID: s.cfg.UnitID, sensor: s.sensor})
	if err != nil {
		return fmt.Errorf("create sensor server: %w", err)
	}
	if err := srv.Start(); err != nil {
		return fmt.Errorf("start sensor server: %w", err)
	}
	<-ctx.Done()
	if err := srv.Stop(); err != nil {
		return fmt.Errorf("stop sensor server: %w", err)
	}
	return nil
}
