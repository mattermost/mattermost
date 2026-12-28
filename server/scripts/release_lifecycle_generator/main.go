// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

// release_lifecycle_generator adds the release lifecycle entry for a new version to
// public/model/version_lifecycle.go, with its EOL date and ESR status set by the release cadence.
package main

import (
	"bytes"
	"cmp"
	"errors"
	"flag"
	"fmt"
	"os"
	"regexp"
	"slices"

	"github.com/mattermost/mattermost/server/public/model"
)

const (
	// esrEvery is how many releases apart ESRs ship.
	esrEvery = 9
	// esrExtraSupportMonths is how much longer an ESR is supported than a regular release.
	esrExtraSupportMonths = 9
)

var (
	versionPattern = regexp.MustCompile(`^(\d+)\.(\d+)\.\d+$`)
	tableStart     = []byte("var releaseLifecycles = []ReleaseLifecycle{\n")
)

// lifecycleFile must be the source of model.ReleaseLifecycles, which supplies the table's history.
const lifecycleFile = "public/model/version_lifecycle.go"

func main() {
	version := flag.String("version", "", "version being added to versions, such as 12.4.0")
	flag.Parse()

	if err := run(*version, lifecycleFile, model.ReleaseLifecycles()); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}

func run(version, file string, table []model.ReleaseLifecycle) error {
	match := versionPattern.FindStringSubmatch(version)
	if match == nil {
		return fmt.Errorf("-version must look like 12.4.0, got %q", version)
	}
	line := match[1] + "." + match[2]

	if slices.ContainsFunc(table, func(l model.ReleaseLifecycle) bool { return l.MajorMinor == line }) {
		fmt.Printf("%s already has a release lifecycle entry\n", line)
		return nil
	}

	entry, err := nextLifecycle(table, line)
	if err != nil {
		return err
	}

	src, err := os.ReadFile(file)
	if err != nil {
		return err
	}
	out, err := insertEntry(src, entry)
	if err != nil {
		return fmt.Errorf("%s: %w", file, err)
	}
	if err := os.WriteFile(file, out, 0o644); err != nil {
		return err
	}

	fmt.Printf("Added %s", formatEntry(entry))
	return nil
}

// nextLifecycle returns the entry for line, the release after table's newest entry. Releases
// ship monthly, so a regular release's EOL date is one month after the line before it, counted
// from table's newest regular release.
func nextLifecycle(table []model.ReleaseLifecycle, line string) (model.ReleaseLifecycle, error) {
	if len(table) == 0 {
		return model.ReleaseLifecycle{}, errors.New("the release lifecycle table is empty")
	}
	newest := table[0].MajorMinor
	if compareMajorMinor(line, newest) <= 0 {
		return model.ReleaseLifecycle{}, fmt.Errorf("%s is not newer than the newest entry, %s; add its entry by hand", line, newest)
	}
	if !follows(line, newest) {
		return model.ReleaseLifecycle{}, fmt.Errorf("%s does not directly follow the newest entry, %s; add the lines in between first", line, newest)
	}

	regular := slices.IndexFunc(table, func(l model.ReleaseLifecycle) bool { return !l.ESR })
	if regular == -1 {
		return model.ReleaseLifecycle{}, errors.New("the release lifecycle table has no regular release to count from")
	}

	entry := model.ReleaseLifecycle{
		MajorMinor: line,
		EOLDate:    table[regular].EOLDate.AddDate(0, regular+1, 0),
	}
	if esr := slices.IndexFunc(table, func(l model.ReleaseLifecycle) bool { return l.ESR }); esr+1 == esrEvery {
		entry.ESR = true
		entry.EOLDate = entry.EOLDate.AddDate(0, esrExtraSupportMonths, 0)
	}
	return entry, nil
}

func insertEntry(src []byte, entry model.ReleaseLifecycle) ([]byte, error) {
	i := bytes.Index(src, tableStart)
	if i == -1 {
		return nil, fmt.Errorf("could not find %q", bytes.TrimSpace(tableStart))
	}
	at := i + len(tableStart)

	out := slices.Clone(src[:at])
	out = append(out, formatEntry(entry)...)
	return append(out, src[at:]...), nil
}

func formatEntry(entry model.ReleaseLifecycle) string {
	esr := ""
	if entry.ESR {
		esr = ", ESR: true"
	}
	return fmt.Sprintf("\t{MajorMinor: %q, EOLDate: eolDate(%d, time.%s, %d)%s},\n",
		entry.MajorMinor, entry.EOLDate.Year(), entry.EOLDate.Month(), entry.EOLDate.Day(), esr)
}

// follows reports whether line is the release right after prev: its next minor, or the next major.
func follows(line, prev string) bool {
	major, minor, _ := model.SplitVersion(line)
	prevMajor, prevMinor, _ := model.SplitVersion(prev)
	return (major == prevMajor && minor == prevMinor+1) || (major == prevMajor+1 && minor == 0)
}

func compareMajorMinor(a, b string) int {
	aMajor, aMinor, _ := model.SplitVersion(a)
	bMajor, bMinor, _ := model.SplitVersion(b)
	return cmp.Or(cmp.Compare(aMajor, bMajor), cmp.Compare(aMinor, bMinor))
}
