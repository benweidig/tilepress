// Command tilepress optimizes EPUB files for the CrossInk firmware on a BOOX Picco.
package main

import (
	"errors"
	"fmt"
	"io"
	"os"

	"github.com/spf13/cobra"
)

// version is overridden at build time with -ldflags "-X main.version=...".
var version = "0.1.0-dev"

const (
	exitOK      = 0
	exitFailure = 1
	exitUsage   = 2
)

// env is what a command reads from and writes to.
type env struct {
	stdin       io.Reader
	stdout      io.Writer
	stderr      io.Writer
	interactive bool
}

// exitError ends a command with an exit code. Its message is already printed.
type exitError struct{ code int }

func (e exitError) Error() string { return fmt.Sprintf("exit %d", e.code) }

// usageError is wrong command-line input. Its message is printed with a hint to --help.
type usageError struct{ msg string }

func (e usageError) Error() string { return e.msg }

func main() {
	e := env{stdin: os.Stdin, stdout: os.Stdout, stderr: os.Stderr, interactive: isTerminal(os.Stdin)}
	os.Exit(execute(os.Args[1:], e))
}

// execute runs the command line and returns the exit code.
func execute(args []string, e env) int {
	root := newRootCmd(e)
	root.SetArgs(args)
	err := root.Execute()
	var exit exitError
	switch {
	case err == nil:
		return exitOK
	case errors.As(err, &exit):
		return exit.code
	default:
		// Flag, argument and unknown-command errors from cobra, and usageError.
		fmt.Fprintf(e.stderr, "tilepress: %v\nRun 'tilepress --help' for usage.\n", err)
		return exitUsage
	}
}

func newRootCmd(e env) *cobra.Command {
	root := &cobra.Command{
		Use:           "tilepress",
		Short:         "Optimize EPUB files for CrossInk on the BOOX Tiles",
		Version:       version,
		SilenceUsage:  true,
		SilenceErrors: true,
	}
	root.SetIn(e.stdin)
	root.SetOut(e.stdout)
	root.SetErr(e.stderr)
	root.SetVersionTemplate("tilepress {{.Version}}\n")
	root.AddCommand(newCheckCmd(e), newOptimizeCmd(e), newCalibrateCmd(e), newImagesCmd(e))
	return root
}

func isTerminal(f *os.File) bool {
	info, err := f.Stat()
	return err == nil && info.Mode()&os.ModeCharDevice != 0
}
