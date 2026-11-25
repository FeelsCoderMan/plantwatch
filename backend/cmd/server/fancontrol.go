package main

import (
	"context"
	"fmt"
	"time"

	"github.com/FeelsCoderMan/plantwatch/backend/internal/api"
	"github.com/FeelsCoderMan/plantwatch/backend/internal/audit"
	"github.com/FeelsCoderMan/plantwatch/backend/internal/config"
	"github.com/FeelsCoderMan/plantwatch/backend/internal/device"
	"github.com/FeelsCoderMan/plantwatch/backend/internal/fancontrol"
	"github.com/FeelsCoderMan/plantwatch/backend/internal/measurement"
	"github.com/FeelsCoderMan/plantwatch/backend/internal/pkg/logger"
	"github.com/FeelsCoderMan/plantwatch/backend/internal/registers"
	"github.com/FeelsCoderMan/plantwatch/backend/internal/store"
)

// startFanControl loads Fan control's saved settings (the defaults if never
// saved) and returns the controller, driving fan, and the settings service
// the API changes them through.
func startFanControl(ctx context.Context, db *store.DB, fan fancontrol.Fan, relayCard *device.RelayPoller, board *device.StatusBoard,
	journal *audit.Journal, live *api.LivePublisher, log *logger.Logger,
) (*fancontrol.Controller, *fancontrol.Service, error) {
	settings := store.NewFanControl(db)
	saved, err := settings.Load(ctx, fancontrol.RuleFan1, fancontrol.DefaultSettings)
	if err != nil {
		return nil, nil, fmt.Errorf("load fan control: %w", err)
	}
	controller := fancontrol.NewController(fan, relayCard, relayCardStatus{board}, journal, saved.Settings, time.Now, log)
	service := fancontrol.NewService(settings, controller, journal, live, fancontrol.DefaultSettings, time.Now, log)
	return controller, service, nil
}

// relayCardStatus is the relay card's Device status, for Fan control.
type relayCardStatus struct {
	board *device.StatusBoard
}

func (r relayCardStatus) IsOnline() bool {
	return r.board.IsOnline(measurement.DeviceRelayCard)
}

// fanOf is the fan Channel cfg names, with its label.
func fanOf(cfg config.Server) fancontrol.Fan {
	label, _ := registers.ByChannel(cfg.RelayLabels, cfg.AutoFanChannel) // config guarantees both
	return fancontrol.Fan{Channel: cfg.AutoFanChannel, Label: label}
}
