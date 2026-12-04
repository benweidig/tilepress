package main

import (
	"bufio"
	"fmt"
	"io"
	"strconv"
	"strings"

	"github.com/spf13/cobra"

	"github.com/benweidig/tilepress/internal/bake"
	"github.com/benweidig/tilepress/internal/book"
	"github.com/benweidig/tilepress/internal/finding"
	"github.com/benweidig/tilepress/internal/fonts"
	"github.com/benweidig/tilepress/internal/imagestage"
	"github.com/benweidig/tilepress/internal/lang"
	"github.com/benweidig/tilepress/internal/marker"
	"github.com/benweidig/tilepress/internal/meta"
	"github.com/benweidig/tilepress/internal/profile"
	"github.com/benweidig/tilepress/internal/run"
	"github.com/benweidig/tilepress/internal/split"
	"github.com/benweidig/tilepress/internal/xhtml"
)

const profileName = "picco"

type optimizeFlags struct {
	outDir string
	force  bool
	skip   bool
	dryRun bool
	report string
	lang   string
	// maxWidth and maxHeight override the profile's image box; 0 keeps it.
	maxWidth, maxHeight int
}

func newOptimizeCmd(e env) *cobra.Command {
	var f optimizeFlags
	cmd := &cobra.Command{
		Use:   "optimize [flags] PATH...",
		Short: "Write an optimized copy of every EPUB in PATH",
		Long: `Write an optimized copy of every EPUB named by PATH. A folder is walked recursively.

Without -o, each book is replaced in place. Existing files are listed first, and one
question decides whether all of them are replaced or skipped.`,
		Args: func(_ *cobra.Command, args []string) error {
			if len(args) == 0 {
				return usageError{"optimize needs at least one PATH"}
			}
			return nil
		},
		ValidArgsFunction: func(*cobra.Command, []string, string) ([]string, cobra.ShellCompDirective) {
			return []string{"epub"}, cobra.ShellCompDirectiveFilterFileExt
		},
		RunE: func(cmd *cobra.Command, args []string) error {
			if f.force && f.skip {
				return usageError{"--force and --skip exclude each other"}
			}
			if _, ok := lang.Primary(f.lang); f.lang != "" && !ok {
				return usageError{"--lang needs a language code such as en or de-AT"}
			}
			for _, s := range []struct {
				name  string
				value int
				limit int
			}{
				{"max-width", f.maxWidth, profile.Default.Screen.X},
				{"max-height", f.maxHeight, profile.Default.Screen.Y},
			} {
				if cmd.Flags().Changed(s.name) && (s.value < 1 || s.value > s.limit) {
					return usageError{fmt.Sprintf("--%s needs a size from 1 to %d", s.name, s.limit)}
				}
			}
			if code := optimize(args, f, e); code != exitOK {
				return exitError{code}
			}
			return nil
		},
	}
	flags := cmd.Flags()
	flags.StringVarP(&f.outDir, "output", "o", "", "write results into `DIR`; a folder keeps its structure below DIR")
	flags.BoolVarP(&f.force, "force", "f", false, "replace existing files and redo books that are up to date")
	flags.BoolVarP(&f.skip, "skip", "s", false, "skip existing files without asking")
	flags.BoolVarP(&f.dryRun, "dry-run", "n", false, "print what would happen and write nothing")
	flags.StringVar(&f.report, "report", "", "write every finding to `FILE`")
	flags.StringVar(&f.lang, "lang", "", "set dc:language to `CODE` instead of detecting it")
	flags.IntVar(&f.maxWidth, "max-width", 0, fmt.Sprintf("scale content images to at most `PX` wide (default %d)", profile.Default.ImageBox.X))
	flags.IntVar(&f.maxHeight, "max-height", 0, fmt.Sprintf("scale content images to at most `PX` high (default %d)", profile.Default.ImageBox.Y))
	_ = cmd.MarkFlagDirname("output") // the flag exists, so this cannot fail
	return cmd
}

func optimize(paths []string, f optimizeFlags, e env) int {
	jobs, err := run.Discover(paths, f.outDir)
	if err != nil {
		fmt.Fprintln(e.stderr, "tilepress:", err)
		return exitFailure
	}
	if len(jobs) == 0 {
		fmt.Fprintln(e.stdout, "No EPUB files found.")
		return exitOK
	}

	want := marker.Marker{Tool: marker.Tool, Version: version, Profile: profileName}
	p := profile.Default.WithImageBox(f.maxWidth, f.maxHeight)
	settings := boxSettings(p)
	if f.lang != "" {
		settings["lang"] = f.lang
	}
	if len(settings) > 0 {
		want.Settings = settings
	}
	transform := transformer(meta.Options{Lang: f.lang}, p)
	failed := 0
	var items []run.Item
	for _, j := range jobs {
		status, err := run.Assess(j, want)
		if err != nil {
			fmt.Fprintf(e.stdout, "%s  failed: %v\n", j.Source, err)
			failed++
			continue
		}
		items = append(items, run.Item{Job: j, Status: status})
	}

	policy := run.Ask
	switch {
	case f.force:
		policy = run.Force
	case f.skip:
		policy = run.SkipAll
	}
	items = run.Decide(items, policy, e.interactive)

	if f.dryRun {
		for _, it := range items {
			fmt.Fprintf(e.stdout, "%s  %s\n", it.Job.Source, dryRunText(it.Action))
		}
		return exitCode(failed)
	}

	pending := run.Filter(items, func(it run.Item) bool { return it.Action == run.Pending })
	if len(pending) > 0 {
		upToDate := run.Filter(items, func(it run.Item) bool { return it.Action == run.SkipUpToDate })
		answer := askConflicts(e.stdin, e.stdout, pending, len(upToDate))
		var ok bool
		if items, ok = run.Resolve(items, answer); !ok {
			fmt.Fprintln(e.stdout, "Aborted. Nothing was written.")
			return exitFailure
		}
	}

	written, skipped := 0, 0
	var report strings.Builder
	for _, it := range items {
		res := run.Execute(it, want, transform)
		for _, fd := range res.Findings {
			fmt.Fprintf(&report, "%s\t%s\t%s\t%s\n", it.Job.Source, fd.Path, fd.Code, fd.Message)
		}
		switch {
		case res.Err != nil:
			failed++
			fmt.Fprintf(e.stdout, "%s  failed: %v\n", it.Job.Source, res.Err)
		case it.Action.Writes():
			written++
			fmt.Fprintf(e.stdout, "%s  optimized  %s -> %s%s\n", it.Job.Source, size(res.Before), size(res.After), warnings(len(res.Findings)))
		case it.Action == run.SkipUpToDate:
			skipped++
			fmt.Fprintf(e.stdout, "%s  up to date\n", it.Job.Source)
		default:
			skipped++
			fmt.Fprintf(e.stdout, "%s  skipped: exists\n", it.Job.Source)
		}
	}
	fmt.Fprintf(e.stdout, "%d written, %d skipped, %d failed\n", written, skipped, failed)
	if f.report != "" {
		if err := run.WriteFileAtomic(f.report, []byte(report.String())); err != nil {
			fmt.Fprintln(e.stderr, "tilepress:", err)
			failed++
		}
	}
	return exitCode(failed)
}

// boxSettings returns the marker settings for the image box of p. A side equal to the default
// is left out, so giving the default size changes nothing.
func boxSettings(p profile.Profile) map[string]string {
	s := map[string]string{}
	if p.ImageBox.X != profile.Default.ImageBox.X {
		s["max-width"] = strconv.Itoa(p.ImageBox.X)
	}
	if p.ImageBox.Y != profile.Default.ImageBox.Y {
		s["max-height"] = strconv.Itoa(p.ImageBox.Y)
	}
	return s
}

// boxProfile returns the default profile with the image box a marker records.
func boxProfile(settings map[string]string) profile.Profile {
	w, _ := strconv.Atoi(settings["max-width"])
	h, _ := strconv.Atoi(settings["max-height"])
	return profile.Default.WithImageBox(w, h)
}

// transformer returns the function that runs every stage built so far.
func transformer(o meta.Options, p profile.Profile) run.Transform {
	return func(b book.Book) (book.Book, []finding.Finding, error) { return transform(b, o, p) }
}

func transform(b book.Book, o meta.Options, p profile.Profile) (book.Book, []finding.Finding, error) {
	b, findings, err := meta.Apply(b, o)
	if err != nil {
		return b, findings, err
	}
	b, more, err := xhtml.Apply(b)
	findings = append(findings, more...)
	if err != nil {
		return b, findings, err
	}
	b, more, err = bake.Apply(b)
	findings = append(findings, more...)
	if err != nil {
		return b, findings, err
	}
	b, more, err = fonts.Apply(b)
	findings = append(findings, more...)
	if err != nil {
		return b, findings, err
	}
	b, more, err = split.Apply(b)
	findings = append(findings, more...)
	if err != nil {
		return b, findings, err
	}
	b, more, err = imagestage.Apply(b, p)
	return b, append(findings, more...), err
}

// warnings formats the finding count for the result line.
func warnings(n int) string {
	switch n {
	case 0:
		return ""
	case 1:
		return ", 1 warning"
	}
	return fmt.Sprintf(", %d warnings", n)
}

func askConflicts(stdin io.Reader, stdout io.Writer, pending []run.Item, upToDate int) run.Answer {
	if pending[0].Job.InPlace() {
		fmt.Fprintf(stdout, "%d books will be overwritten in place:\n", len(pending))
	} else {
		fmt.Fprintf(stdout, "%d output files already exist:\n", len(pending))
	}
	for _, it := range pending {
		fmt.Fprintf(stdout, "  %s\n", it.Job.Target)
	}
	if upToDate > 0 {
		fmt.Fprintf(stdout, "%d are already optimized (skipped unless --force)\n", upToDate)
	}
	in := bufio.NewScanner(stdin)
	for {
		fmt.Fprintf(stdout, "Replace %d / skip / abort? [r/s/A] ", len(pending))
		if !in.Scan() {
			fmt.Fprintln(stdout)
			return run.AnswerAbort
		}
		switch strings.ToLower(strings.TrimSpace(in.Text())) {
		case "r", "replace":
			return run.AnswerReplace
		case "s", "skip":
			return run.AnswerSkip
		case "", "a", "abort":
			return run.AnswerAbort
		}
	}
}

func dryRunText(a run.Action) string {
	switch a {
	case run.Write:
		return "would write"
	case run.Replace:
		return "would replace"
	case run.Pending:
		return "exists: would ask"
	case run.SkipUpToDate:
		return "up to date"
	default:
		return "exists: would skip"
	}
}

func size(n int64) string {
	if n >= 1<<20 {
		return fmt.Sprintf("%.1f MB", float64(n)/(1<<20))
	}
	return fmt.Sprintf("%d KB", (n+512)/1024)
}

func exitCode(failed int) int {
	if failed > 0 {
		return exitFailure
	}
	return exitOK
}
