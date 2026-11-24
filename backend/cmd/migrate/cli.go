package main

import (
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"strings"

	"github.com/FeelsCoderMan/plantwatch/backend/internal/bootstrap"
)

// commandFromArgs resolves the process's command-line arguments to a command.
// When ok is false, help or an error has already been printed and the process
// should exit with exitCode.
func commandFromArgs() (cmd command, exitCode int, ok bool) {
	_, args, _ := splitFirst(os.Args)
	return parseCLI(args, os.Stdout, os.Stderr)
}

// parseCLI resolves args to a command. When proceed is false the CLI has
// already printed help or an error, and the process should exit with exitCode.
func parseCLI(args []string, stdout, stderr io.Writer) (cmd command, exitCode int, proceed bool) {
	name, flags, hasName := splitFirst(args)
	switch {
	case !hasName:
		printUsage(stderr)
		return command{}, bootstrap.ExitUsage, false
	case isHelpFlag(name):
		printUsage(stdout)
		return command{}, bootstrap.ExitOK, false
	}

	cmd, found := findCommand(name)
	if !found {
		printf(stderr, "%s: unknown command %q\n\n", programName, name)
		printUsage(stderr)
		return command{}, bootstrap.ExitUsage, false
	}
	return parseCommandFlags(cmd, flags, stdout, stderr)
}

// parseCommandFlags parses a command's own flags (none yet beyond help).
func parseCommandFlags(cmd command, args []string, stdout, stderr io.Writer) (command, int, bool) {
	fs := flag.NewFlagSet(programName+" "+cmd.name, flag.ContinueOnError)
	fs.SetOutput(stderr)
	fs.Usage = func() {} // help is printed below, to the right stream

	err := fs.Parse(args)
	extra, _, hasExtra := splitFirst(fs.Args())
	switch {
	case errors.Is(err, flag.ErrHelp):
		printCommandUsage(stdout, cmd, fs)
		return command{}, bootstrap.ExitOK, false
	case err != nil: // flag already printed the reason to stderr
		printf(stderr, "\n")
		printCommandUsage(stderr, cmd, fs)
		return command{}, bootstrap.ExitUsage, false
	case hasExtra:
		printf(stderr, "%s %s: unexpected argument %q\n\n", programName, cmd.name, extra)
		printCommandUsage(stderr, cmd, fs)
		return command{}, bootstrap.ExitUsage, false
	}
	return cmd, bootstrap.ExitOK, true
}

// splitFirst returns the first argument and the ones after it; ok is false
// when args is empty.
func splitFirst(args []string) (first string, rest []string, ok bool) {
	if len(args) == 0 {
		return "", nil, false
	}
	return args[0], args[1:], true
}

// isHelpFlag reports whether arg asks for help.
func isHelpFlag(arg string) bool {
	return arg == "-h" || arg == "-help" || arg == "--help"
}

func printUsage(w io.Writer) {
	var list strings.Builder
	for _, c := range commands {
		fmt.Fprintf(&list, "  %-6s %s\n", c.name, c.summary)
	}
	printf(w, usageTemplate, programName, list.String(), helpFlagLine, programName)
}

func printCommandUsage(w io.Writer, cmd command, fs *flag.FlagSet) {
	printf(w, commandUsageTemplate, programName, cmd.name, cmd.details)
	fs.VisitAll(func(f *flag.Flag) {
		printf(w, "  --%-10s %s\n", f.Name, f.Usage)
	})
	printf(w, "%s", helpFlagLine)
}

// printf writes CLI output. A failed write to the terminal has no useful
// recovery, so the error is deliberately discarded here, in one place.
func printf(w io.Writer, format string, args ...any) {
	_, _ = fmt.Fprintf(w, format, args...)
}
