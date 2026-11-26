// Command modbus-sim is the Simulator: it hosts the simulated Devices and
// answers for them over Modbus TCP, one port per Device, until SIGINT/SIGTERM.
package main

import (
	"context"
	"os"
	"os/signal"
	"syscall"

	"github.com/FeelsCoderMan/plantwatch/backend/internal/app/modbussim"
	"github.com/FeelsCoderMan/plantwatch/backend/internal/config"
)

func main() {
	os.Exit(run())
}

func run() int {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	cfg, log, ok := config.Load(ctx, config.LoadSimulator)
	if !ok {
		return config.ExitFailure
	}
	return modbussim.Run(ctx, cfg, log)
}
