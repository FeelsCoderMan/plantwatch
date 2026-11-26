package migrate

import (
	"github.com/FeelsCoderMan/plantwatch/backend/internal/pkg/logger"
)

// programName is how the binary refers to itself in help and errors.
const programName = "migrate"

// usageTemplate is the top-level help. Placeholders: program, command list, help flag line, program.
const usageTemplate = `Usage: %s <command> [flags]

Apply or roll back the device database's migrations.
Database settings come from the environment (see .env.example at the repo root).

Commands:
%s
Flags:
%s
Run '%s <command> --help' for details on a command.
`

// commandUsageTemplate is a command's help header. Placeholders: program, command, details.
const commandUsageTemplate = `Usage: %s %s [flags]

%s

Flags:
`

// helpFlagLine documents the help flag every command accepts.
const helpFlagLine = "  -h, --help   Show this help\n"

// eventMigrationFailed names the record written when a migration step fails.
const eventMigrationFailed logger.Event = "migration_failed"
