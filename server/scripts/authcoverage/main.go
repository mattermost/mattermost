// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

// authcoverage fails when authentication code is under-tested. It reads Go
// coverage profiles and a config naming the authentication packages and
// files, and checks three gates:
//
//   - every new authentication package reaches new_package_min,
//   - every listed legacy file the change touches reaches legacy_file_min
//     (reported without failing when legacy_file_min is null or absent),
//   - the changed statements in authentication paths reach patch_min.
package main

import (
	"bufio"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path"
	"regexp"
	"slices"
	"strconv"
	"strings"
)

type config struct {
	// Modules maps a Go module path to its folder in the repo, so profile
	// entries can be matched to the files git reports.
	Modules map[string]string `json:"modules"`
	// NewPackages are repo-relative package folders, held to NewPackageMin.
	NewPackages   []string `json:"new_packages"`
	NewPackageMin float64  `json:"new_package_min"`
	// LegacyFiles are existing authentication files, held to LegacyFileMin
	// when the change touches them. With no LegacyFileMin their coverage is
	// reported only.
	LegacyFiles   []string `json:"legacy_files"`
	LegacyFileMin *float64 `json:"legacy_file_min"`
	// PatchPaths are path prefixes whose changed lines count for PatchMin.
	PatchPaths []string `json:"patch_paths"`
	PatchMin   float64  `json:"patch_min"`
}

type block struct {
	startLine, endLine int
	stmts              int
	count              int
}

// coverage is the merged profile: blocks per repo-relative file.
type coverage map[string]map[string]*block

var blockRe = regexp.MustCompile(`^(.+\.go):(\d+)\.(\d+),(\d+)\.(\d+) (\d+) (\d+)$`)

func (c coverage) add(r io.Reader, modules map[string]string) error {
	sc := bufio.NewScanner(r)
	sc.Buffer(make([]byte, 1024*1024), 1024*1024)
	for sc.Scan() {
		line := sc.Text()
		if line == "" || strings.HasPrefix(line, "mode:") {
			continue
		}
		m := blockRe.FindStringSubmatch(line)
		if m == nil {
			return fmt.Errorf("bad profile line %q", line)
		}
		file, ok := repoPath(m[1], modules)
		if !ok {
			continue
		}
		start, _ := strconv.Atoi(m[2])
		end, _ := strconv.Atoi(m[4])
		stmts, _ := strconv.Atoi(m[6])
		count, _ := strconv.Atoi(m[7])
		key := strings.Join(m[2:6], ",")
		if c[file] == nil {
			c[file] = map[string]*block{}
		}
		if b, ok := c[file][key]; ok {
			b.count = max(b.count, count)
			continue
		}
		c[file][key] = &block{startLine: start, endLine: end, stmts: stmts, count: count}
	}
	return sc.Err()
}

// repoPath turns an import-path file name into a repo-relative one, using
// the longest matching module.
func repoPath(importFile string, modules map[string]string) (string, bool) {
	best := ""
	for mod := range modules {
		if (importFile == mod || strings.HasPrefix(importFile, mod+"/")) && len(mod) > len(best) {
			best = mod
		}
	}
	if best == "" {
		return "", false
	}
	return path.Join(modules[best], strings.TrimPrefix(importFile, best+"/")), true
}

type pct struct{ covered, total int }

func (p pct) value() float64 {
	if p.total == 0 {
		return 100
	}
	return 100 * float64(p.covered) / float64(p.total)
}

func (p *pct) addBlock(b *block) {
	p.total += b.stmts
	if b.count > 0 {
		p.covered += b.stmts
	}
}

func (c coverage) file(f string) pct {
	var p pct
	for _, b := range c[f] {
		p.addBlock(b)
	}
	return p
}

func (c coverage) pkg(dir string) (pct, bool) {
	var p pct
	found := false
	for f := range c {
		if path.Dir(f) == dir && !strings.HasSuffix(f, "_test.go") {
			found = true
			for _, b := range c[f] {
				p.addBlock(b)
			}
		}
	}
	return p, found
}

// patch counts the statements on changed lines: a line counts once, as
// covered when any block that spans it ran.
func (c coverage) patch(changed map[string][]int) pct {
	var p pct
	for f, lines := range changed {
		for _, l := range lines {
			hit, isStmt := false, false
			for _, b := range c[f] {
				if l >= b.startLine && l <= b.endLine && b.stmts > 0 {
					isStmt = true
					hit = hit || b.count > 0
				}
			}
			if isStmt {
				p.total++
				if hit {
					p.covered++
				}
			}
		}
	}
	return p
}

var hunkRe = regexp.MustCompile(`^@@ -\d+(?:,\d+)? \+(\d+)(?:,(\d+))? @@`)

// parseDiff returns the added line numbers per file of a unified diff with
// no context lines.
func parseDiff(r io.Reader) (map[string][]int, error) {
	changed := map[string][]int{}
	sc := bufio.NewScanner(r)
	sc.Buffer(make([]byte, 1024*1024), 1024*1024)
	file := ""
	for sc.Scan() {
		line := sc.Text()
		switch {
		case strings.HasPrefix(line, "+++ "):
			file = strings.TrimPrefix(strings.TrimPrefix(line, "+++ "), "b/")
			if file == "/dev/null" {
				file = ""
			}
		case strings.HasPrefix(line, "@@") && file != "":
			m := hunkRe.FindStringSubmatch(line)
			if m == nil {
				return nil, fmt.Errorf("bad hunk header %q", line)
			}
			start, _ := strconv.Atoi(m[1])
			n := 1
			if m[2] != "" {
				n, _ = strconv.Atoi(m[2])
			}
			for i := range n {
				changed[file] = append(changed[file], start+i)
			}
		}
	}
	return changed, sc.Err()
}

func inPaths(f string, prefixes []string) bool {
	for _, p := range prefixes {
		if f == p || strings.HasPrefix(f, strings.TrimSuffix(p, "/")+"/") {
			return true
		}
	}
	return false
}

func isGoSource(f string) bool {
	return strings.HasSuffix(f, ".go") && !strings.HasSuffix(f, "_test.go")
}

// check runs the three gates and returns one line per failure.
func check(cfg config, cov coverage, changed map[string][]int, w io.Writer) []string {
	var failures []string
	report := func(kind, name string, p pct, threshold float64) {
		status := "ok"
		if p.value() < threshold {
			status = "FAIL"
			failures = append(failures, fmt.Sprintf("%s %s: %.1f%% < %.0f%%", kind, name, p.value(), threshold))
		}
		fmt.Fprintf(w, "%-4s %-8s %6.1f%% (%d/%d, min %.0f%%) %s\n", status, kind, p.value(), p.covered, p.total, threshold, name)
	}

	for _, dir := range cfg.NewPackages {
		p, found := cov.pkg(dir)
		if !found {
			if hasGoSource(dir) {
				failures = append(failures, fmt.Sprintf("package %s: no coverage data", dir))
				fmt.Fprintf(w, "FAIL package  no coverage data %s\n", dir)
			}
			continue
		}
		report("package", dir, p, cfg.NewPackageMin)
	}

	touched := make([]string, 0, len(changed))
	for f := range changed {
		touched = append(touched, f)
	}
	slices.Sort(touched)
	for _, f := range touched {
		if !isGoSource(f) || !inPaths(f, cfg.LegacyFiles) {
			continue
		}
		if cfg.LegacyFileMin == nil {
			p := cov.file(f)
			fmt.Fprintf(w, "%-4s %-8s %6.1f%% (%d/%d, report only) %s\n", "info", "file", p.value(), p.covered, p.total, f)
			continue
		}
		report("file", f, cov.file(f), *cfg.LegacyFileMin)
	}

	patchLines := map[string][]int{}
	for f, lines := range changed {
		if isGoSource(f) && inPaths(f, cfg.PatchPaths) {
			patchLines[f] = lines
		}
	}
	report("patch", "changed authentication lines", cov.patch(patchLines), cfg.PatchMin)
	return failures
}

var hasGoSource = func(dir string) bool {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return false
	}
	for _, e := range entries {
		if isGoSource(e.Name()) {
			return true
		}
	}
	return false
}

func run(args []string, stdout io.Writer) error {
	fs := flag.NewFlagSet("authcoverage", flag.ContinueOnError)
	cfgPath := fs.String("config", "", "path to the gate config (JSON)")
	profiles := fs.String("profiles", "", "comma-separated coverage profiles")
	base := fs.String("base", "", "git ref the change starts from; empty checks only new packages")
	diffFile := fs.String("diff", "", "a unified diff with -U0 to use instead of git")
	if err := fs.Parse(args); err != nil {
		return err
	}
	if *cfgPath == "" || *profiles == "" {
		return errors.New("-config and -profiles are required")
	}

	data, err := os.ReadFile(*cfgPath)
	if err != nil {
		return err
	}
	var cfg config
	if err = json.Unmarshal(data, &cfg); err != nil {
		return fmt.Errorf("config: %w", err)
	}

	cov := coverage{}
	for p := range strings.SplitSeq(*profiles, ",") {
		f, err := os.Open(p)
		if err != nil {
			return err
		}
		err = cov.add(f, cfg.Modules)
		f.Close()
		if err != nil {
			return fmt.Errorf("%s: %w", p, err)
		}
	}

	changed := map[string][]int{}
	switch {
	case *diffFile != "":
		f, err := os.Open(*diffFile)
		if err != nil {
			return err
		}
		defer f.Close()
		if changed, err = parseDiff(f); err != nil {
			return err
		}
	case *base != "":
		out, err := exec.Command("git", "diff", "-U0", "--no-color", *base+"...HEAD").Output()
		if err != nil {
			return fmt.Errorf("git diff: %w", err)
		}
		if changed, err = parseDiff(strings.NewReader(string(out))); err != nil {
			return err
		}
	}

	if failures := check(cfg, cov, changed, stdout); len(failures) > 0 {
		return fmt.Errorf("authentication coverage gate failed:\n  %s", strings.Join(failures, "\n  "))
	}
	return nil
}

func main() {
	if err := run(os.Args[1:], os.Stdout); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}
