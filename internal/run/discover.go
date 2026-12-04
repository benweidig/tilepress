// Package run turns command-line paths into jobs, decides what happens on a conflict and executes
// the jobs.
package run

import (
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
)

// Job is one book to optimize.
type Job struct {
	Source string
	Target string
}

// InPlace reports whether the job overwrites its source. Discover gives such a job the same
// string for both, however the output folder was named.
func (j Job) InPlace() bool { return j.Source == j.Target }

// Discover returns one job per EPUB named by args.
//
// A file argument must be an EPUB. A folder argument is walked recursively; hidden files and
// folders are skipped, and so is outDir inside it. An outDir equal to the folder means in place. With an empty outDir every job is in place.
// Otherwise a file goes to outDir under its base name, and a folder keeps its structure below
// outDir.
func Discover(args []string, outDir string) ([]Job, error) {
	absOut := ""
	if outDir != "" {
		var err error
		if absOut, err = filepath.Abs(outDir); err != nil {
			return nil, err
		}
	}
	var jobs []Job
	sources := map[string]bool{}
	targets := map[string]string{}
	add := func(source, rel string) error {
		absSource, err := filepath.Abs(source)
		if err != nil {
			return err
		}
		if sources[absSource] {
			return nil
		}
		sources[absSource] = true
		target := source
		if outDir != "" {
			target = filepath.Join(outDir, rel)
		}
		absTarget, err := filepath.Abs(target)
		if err != nil {
			return err
		}
		if absTarget == absSource {
			target = source
		}
		if other, ok := targets[absTarget]; ok {
			return fmt.Errorf("%s and %s would both be written to %s", other, source, target)
		}
		targets[absTarget] = source
		jobs = append(jobs, Job{Source: source, Target: target})
		return nil
	}

	for _, arg := range args {
		info, err := os.Stat(arg)
		if err != nil {
			return nil, err
		}
		if !info.IsDir() {
			if !IsEPUBName(info.Name()) {
				return nil, fmt.Errorf("%s is not an .epub file", arg)
			}
			if err := add(arg, filepath.Base(arg)); err != nil {
				return nil, err
			}
			continue
		}
		err = filepath.WalkDir(arg, func(p string, d fs.DirEntry, err error) error {
			if err != nil {
				return err
			}
			if p != arg && strings.HasPrefix(d.Name(), ".") {
				if d.IsDir() {
					return fs.SkipDir
				}
				return nil
			}
			if d.IsDir() {
				if absOut != "" && p != arg {
					if abs, err := filepath.Abs(p); err == nil && abs == absOut {
						return fs.SkipDir
					}
				}
				return nil
			}
			if !d.Type().IsRegular() || !IsEPUBName(d.Name()) {
				return nil
			}
			rel, err := filepath.Rel(arg, p)
			if err != nil {
				return err
			}
			return add(p, rel)
		})
		if err != nil {
			return nil, err
		}
	}
	return jobs, nil
}

// IsEPUBName reports whether a file name has the .epub extension, KEPUB included.
func IsEPUBName(name string) bool {
	return strings.EqualFold(filepath.Ext(name), ".epub")
}
