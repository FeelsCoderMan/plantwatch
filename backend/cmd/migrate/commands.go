package main

import (
	"context"

	"gorm.io/gorm"

	"github.com/FeelsCoderMan/plantwatch/backend/internal/pkg/logger"
	"github.com/FeelsCoderMan/plantwatch/backend/internal/store/migrations"
)

// command is one migrate subcommand.
type command struct {
	name    string
	summary string // one line, shown in the command list
	details string // shown by "migrate <name> --help"
	run     func(ctx context.Context, db *gorm.DB, log *logger.Logger) error
}

// commands is the single source for both dispatch and help output.
var commands = []command{
	{
		name:    "up",
		summary: "Apply every pending migration",
		details: "Applies every pending migration, in order, each in a transaction.\n" +
			"Fails without changing anything if the database contains a migration\n" +
			"this binary doesn't know (it was migrated by a newer version).",
		run: migrations.Up,
	},
	{
		name:    "down",
		summary: "Roll back the last applied migration",
		details: "Rolls back the most recently applied migration only, in a transaction.\n" +
			"Run it again to step further back.",
		run: migrations.Down,
	},
}

// findCommand returns the command called name.
func findCommand(name string) (command, bool) {
	for _, c := range commands {
		if c.name == name {
			return c, true
		}
	}
	return command{}, false
}
