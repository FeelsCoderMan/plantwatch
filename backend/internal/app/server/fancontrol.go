package server

import (
	"context"
	"fmt"
	"time"

	"github.com/FeelsCoderMan/plantwatch/backend/internal/config"
	"github.com/FeelsCoderMan/plantwatch/backend/internal/domain/control"
	"github.com/FeelsCoderMan/plantwatch/backend/internal/domain/device"
	"github.com/FeelsCoderMan/plantwatch/backend/internal/infrastructure/postgres"
	"github.com/FeelsCoderMan/plantwatch/backend/internal/pkg/logger"
	"github.com/FeelsCoderMan/plantwatch/backend/internal/repository"
	"github.com/FeelsCoderMan/plantwatch/backend/internal/service/fancontrol"
	"github.com/FeelsCoderMan/plantwatch/backend/internal/service/journal"
	"github.com/FeelsCoderMan/plantwatch/backend/internal/service/polling"
	"github.com/FeelsCoderMan/plantwatch/backend/internal/transport/httpapi"
)

// startFanControl loads Fan control's saved settings (the defaults if never
// saved) and returns the controller, driving fan, and the settings service
// the API changes them through.
func startFanControl(ctx context.Context, db *postgres.DB, fan control.Fan, relayCard *polling.RelayCard, board *polling.StatusBoard,
	journal *journal.Journal, live *httpapi.LivePublisher, log *logger.Logger,
) (*fancontrol.Controller, *fancontrol.Service, error) {
	settings := repository.NewFanControl(db)
	saved, err := settings.Load(ctx, control.RuleFan1, control.DefaultSettings)
	if err != nil {
		return nil, nil, fmt.Errorf("load fan control: %w", err)
	}
	controller := fancontrol.NewController(fancontrol.ControllerDeps{
		Fan:      fan,
		Card:     relayCard,
		Status:   relayCardStatus{board},
		Events:   journal,
		Settings: saved.Settings,
		Now:      time.Now,
		Log:      log,
	})
	service := fancontrol.NewService(fancontrol.ServiceDeps{
		Store:      settings,
		Controller: controller,
		Events:     journal,
		Live:       live,
		Defaults:   control.DefaultSettings,
		Now:        time.Now,
		Log:        log,
	})
	return controller, service, nil
}

// relayCardStatus is the relay card's Device status, for Fan control.
type relayCardStatus struct {
	board *polling.StatusBoard
}

func (r relayCardStatus) IsOnline() bool {
	return r.board.IsOnline(device.RelayCard)
}

// fanOf is the fan Channel cfg names, with its label.
func fanOf(cfg config.Server) control.Fan {
	label, _ := device.ByChannel(cfg.RelayLabels, cfg.AutoFanChannel) // config guarantees both
	return control.Fan{Channel: cfg.AutoFanChannel, Label: label}
}
