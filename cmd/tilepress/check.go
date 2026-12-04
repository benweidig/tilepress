package main

import (
	"encoding/json"
	"fmt"
	"io"

	"github.com/spf13/cobra"

	"github.com/benweidig/tilepress/internal/finding"
	"github.com/benweidig/tilepress/internal/fonts"
	"github.com/benweidig/tilepress/internal/imagestage"
	"github.com/benweidig/tilepress/internal/marker"
	"github.com/benweidig/tilepress/internal/meta"
	"github.com/benweidig/tilepress/internal/profile"
	"github.com/benweidig/tilepress/internal/run"
	"github.com/benweidig/tilepress/internal/split"
	"github.com/benweidig/tilepress/internal/xhtml"
)

// open are the codes of findings that optimize reports but cannot fix. Every other finding names
// a change optimize makes.
var open = map[string]bool{
	xhtml.CodeUnreadable:        true,
	xhtml.CodeTables:            true,
	fonts.CodeMissing:           true,
	fonts.CodeEncryption:        true,
	split.CodeTooLong:           true,
	imagestage.CodeUnreadable:   true,
	imagestage.CodeNoCover:      true,
	imagestage.CodeSidecarLimit: true,
	imagestage.CodeTooLarge:     true,
	meta.CodeMismatch:           true,
	meta.CodeUnknown:            true,
}

type checkFlags struct {
	json bool
}

func newCheckCmd(e env) *cobra.Command {
	var f checkFlags
	cmd := &cobra.Command{
		Use:   "check [flags] PATH...",
		Short: "Report what CrossInk would drop or render badly in every EPUB in PATH",
		Long: `Report what CrossInk would drop or render badly in every EPUB named by PATH. A folder is
walked recursively. Nothing is written.

Each finding is marked "fixed" when optimize changes the book to fix it, and "open" when it
stays after optimize. The exit code is 0 when no book has a finding, 1 otherwise.`,
		Args: func(_ *cobra.Command, args []string) error {
			if len(args) == 0 {
				return usageError{"check needs at least one PATH"}
			}
			return nil
		},
		ValidArgsFunction: func(*cobra.Command, []string, string) ([]string, cobra.ShellCompDirective) {
			return []string{"epub"}, cobra.ShellCompDirectiveFilterFileExt
		},
		RunE: func(_ *cobra.Command, args []string) error {
			if code := check(args, f, e); code != exitOK {
				return exitError{code}
			}
			return nil
		},
	}
	cmd.Flags().BoolVar(&f.json, "json", false, "write the report as JSON")
	return cmd
}

// checkedBook is one book of the report.
type checkedBook struct {
	Book     string         `json:"book"`
	Error    string         `json:"error,omitempty"`
	Findings []checkFinding `json:"findings"`
}

type checkFinding struct {
	Path    string `json:"path,omitempty"`
	Code    string `json:"code"`
	Message string `json:"message"`
	// Fixed is true when optimize fixes the finding.
	Fixed bool `json:"fixed"`
}

func check(paths []string, f checkFlags, e env) int {
	jobs, err := run.Discover(paths, "")
	if err != nil {
		fmt.Fprintln(e.stderr, "tilepress:", err)
		return exitFailure
	}
	report := []checkedBook{}
	bad := 0
	for _, j := range jobs {
		cb := checkedBook{Book: j.Source, Findings: []checkFinding{}}
		p := profile.Default
		if m, ok := marker.ReadFile(j.Source); ok {
			p = boxProfile(m.Settings) // an optimized book is measured against its own box
		}
		findings, err := run.Check(j.Source, transformer(meta.Options{}, p))
		if err != nil {
			cb.Error = err.Error()
		}
		for _, fd := range findings {
			cb.Findings = append(cb.Findings, toCheckFinding(fd))
		}
		if err != nil || len(findings) > 0 {
			bad++
		}
		report = append(report, cb)
	}
	if f.json {
		enc := json.NewEncoder(e.stdout)
		enc.SetIndent("", "  ")
		if err := enc.Encode(report); err != nil {
			fmt.Fprintln(e.stderr, "tilepress:", err)
			return exitFailure
		}
	} else {
		writeCheckText(e.stdout, report)
	}
	if bad > 0 {
		return exitFailure
	}
	return exitOK
}

func toCheckFinding(f finding.Finding) checkFinding {
	return checkFinding{Path: f.Path, Code: f.Code, Message: f.Message, Fixed: !open[f.Code]}
}

// writeCheckText writes one block per book: a summary line, then one line per finding.
func writeCheckText(w io.Writer, report []checkedBook) {
	if len(report) == 0 {
		fmt.Fprintln(w, "No EPUB files found.")
		return
	}
	withFindings, failed := 0, 0
	for _, cb := range report {
		if cb.Error != "" {
			failed++
			fmt.Fprintf(w, "%s  failed: %s\n", cb.Book, cb.Error)
			continue
		}
		if len(cb.Findings) == 0 {
			fmt.Fprintf(w, "%s  no findings\n", cb.Book)
			continue
		}
		withFindings++
		left := 0
		for _, fd := range cb.Findings {
			if !fd.Fixed {
				left++
			}
		}
		fmt.Fprintf(w, "%s  %s, %d open after optimize\n", cb.Book, plural(len(cb.Findings), "finding"), left)
		for _, fd := range cb.Findings {
			state := "fixed"
			if !fd.Fixed {
				state = "open "
			}
			msg := fd.Message
			if fd.Path != "" {
				msg = fd.Path + ": " + msg
			}
			fmt.Fprintf(w, "  %s  %-20s %s\n", state, fd.Code, msg)
		}
	}
	fmt.Fprintf(w, "%s, %d with findings, %d failed\n", plural(len(report), "book"), withFindings, failed)
}

func plural(n int, noun string) string {
	if n == 1 {
		return "1 " + noun
	}
	return fmt.Sprintf("%d %ss", n, noun)
}
