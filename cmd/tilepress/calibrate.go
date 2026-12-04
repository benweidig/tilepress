package main

import (
	"bytes"
	"errors"
	"fmt"
	"io/fs"
	"os"

	"github.com/spf13/cobra"

	"github.com/benweidig/tilepress/internal/calibrate"
	"github.com/benweidig/tilepress/internal/container"
	"github.com/benweidig/tilepress/internal/run"
)

func newCalibrateCmd(e env) *cobra.Command {
	var out string
	var force bool
	cmd := &cobra.Command{
		Use:    "calibrate [flags]",
		Short:  "Write a test book that measures the usable image size on the device",
		Hidden: true,
		Args:   cobra.NoArgs,
		RunE: func(*cobra.Command, []string) error {
			if _, err := os.Stat(out); err == nil && !force {
				return usageError{out + " exists; use --force to replace it"}
			} else if err != nil && !errors.Is(err, fs.ErrNotExist) {
				return err
			}
			b, err := calibrate.Build(version, calibrate.DefaultSizes())
			if err != nil {
				fmt.Fprintln(e.stderr, "tilepress:", err)
				return exitError{exitFailure}
			}
			var buf bytes.Buffer
			if err := container.Write(&buf, b); err != nil {
				fmt.Fprintln(e.stderr, "tilepress:", err)
				return exitError{exitFailure}
			}
			if err := run.WriteFileAtomic(out, buf.Bytes()); err != nil {
				fmt.Fprintln(e.stderr, "tilepress:", err)
				return exitError{exitFailure}
			}
			fmt.Fprintf(e.stdout, "Wrote %s. Copy it to the SD card and open it on the device.\n", out)
			return nil
		},
	}
	cmd.Flags().StringVarP(&out, "output", "o", "tilepress-calibrate.epub", "write the book to `FILE`")
	cmd.Flags().BoolVarP(&force, "force", "f", false, "replace an existing file")
	return cmd
}
