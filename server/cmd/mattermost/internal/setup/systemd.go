// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

package setup

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/pkg/errors"
)

const setupDropInName = "10-mattermost-setup.conf"

// shippedMattermostUnit is the unit copied into the tarball. Keep it identical
// to server/build/mattermost.service.
const shippedMattermostUnit = `[Unit]
Description=Mattermost
After=network.target

[Service]
Type=notify
EnvironmentFile=/etc/mattermost/mattermost.env
ExecStart=/opt/mattermost/bin/mattermost
TimeoutStartSec=3600
KillMode=mixed
Restart=always
RestartSec=10
WorkingDirectory=/opt/mattermost
User=mattermost
Group=mattermost
LimitNOFILE=49152

[Install]
WantedBy=multi-user.target
`

type systemdPaths struct {
	etcUnit   string
	libUnits  []string
	dropInDir string
}

func defaultSystemdPaths() systemdPaths {
	return systemdPaths{
		etcUnit: "/etc/systemd/system/mattermost.service",
		libUnits: []string{
			"/usr/lib/systemd/system/mattermost.service",
			"/lib/systemd/system/mattermost.service",
		},
		dropInDir: "/etc/systemd/system/mattermost.service.d",
	}
}

type mmConfigSource struct {
	value  string
	source string
	found  bool
}

type unitAssign struct {
	kind     string
	unit     string
	path     string
	optional bool
	key      string
	value    string
}

func (p systemdPaths) mainUnit() string {
	if st, err := os.Stat(p.etcUnit); err == nil && !st.IsDir() {
		return p.etcUnit
	}
	for _, lib := range p.libUnits {
		if st, err := os.Stat(lib); err == nil && !st.IsDir() {
			return lib
		}
	}
	return ""
}

func (p systemdPaths) dropIns() ([]string, error) {
	entries, err := os.ReadDir(p.dropInDir)
	if err != nil {
		if os.IsNotExist(err) {
			return nil, nil
		}
		return nil, err
	}
	var names []string
	for _, entry := range entries {
		if entry.IsDir() || !strings.HasSuffix(entry.Name(), ".conf") {
			continue
		}
		names = append(names, entry.Name())
	}
	slices.Sort(names)
	out := make([]string, len(names))
	for i, name := range names {
		out[i] = filepath.Join(p.dropInDir, name)
	}
	return out, nil
}

func parseEnvFile(data string) map[string]string {
	vals := make(map[string]string)
	for line := range strings.SplitSeq(data, "\n") {
		line = strings.TrimSpace(line)
		if line == "" || strings.HasPrefix(line, "#") || strings.HasPrefix(line, ";") {
			continue
		}
		key, value, ok := strings.Cut(line, "=")
		if !ok {
			continue
		}
		vals[strings.TrimSpace(key)] = systemdUnquote(strings.TrimSpace(value))
	}
	return vals
}

func systemdUnquote(value string) string {
	value = strings.TrimSpace(value)
	if value == "" {
		return ""
	}
	if value[0] == '"' || value[0] == '\'' {
		return systemdUnquoteWord(value)
	}
	before, _, _ := strings.Cut(value, "#")
	return strings.TrimSpace(before)
}

func systemdUnquoteWord(value string) string {
	var b strings.Builder
	var quote byte
	for i := 0; i < len(value); i++ {
		c := value[i]
		if quote != 0 {
			if c == '\\' && quote == '"' && i+1 < len(value) {
				b.WriteByte(value[i+1])
				i++
				continue
			}
			if c == quote {
				quote = 0
				continue
			}
			b.WriteByte(c)
			continue
		}
		if c == '"' || c == '\'' {
			quote = c
			continue
		}
		if c == '#' {
			break
		}
		b.WriteByte(c)
	}
	return b.String()
}

func splitEnvFilePaths(value string) []string {
	var paths []string
	var b strings.Builder
	var quote byte
	flush := func() {
		if b.Len() == 0 {
			return
		}
		paths = append(paths, b.String())
		b.Reset()
	}
	for i := range len(value) {
		c := value[i]
		if quote != 0 {
			if c == quote {
				quote = 0
				continue
			}
			b.WriteByte(c)
			continue
		}
		if c == '"' || c == '\'' {
			quote = c
			continue
		}
		if c == ' ' || c == '\t' {
			flush()
			continue
		}
		b.WriteByte(c)
	}
	flush()
	return paths
}

func splitEnvAssignments(value string) []string {
	var parts []string
	var b strings.Builder
	var quote byte
	flush := func() {
		if b.Len() == 0 {
			return
		}
		parts = append(parts, b.String())
		b.Reset()
	}
	for i := 0; i < len(value); i++ {
		c := value[i]
		if quote != 0 {
			if c == '\\' && quote == '"' && i+1 < len(value) {
				b.WriteByte(value[i+1])
				i++
				continue
			}
			if c == quote {
				quote = 0
				continue
			}
			b.WriteByte(c)
			continue
		}
		if c == '"' || c == '\'' {
			quote = c
			continue
		}
		if c == ' ' || c == '\t' {
			flush()
			continue
		}
		b.WriteByte(c)
	}
	flush()
	return parts
}

func parseUnitAssignments(path string) ([]unitAssign, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	var out []unitAssign
	section := ""
	for line := range strings.SplitSeq(string(data), "\n") {
		line = strings.TrimSpace(line)
		if line == "" || strings.HasPrefix(line, "#") || strings.HasPrefix(line, ";") {
			continue
		}
		if strings.HasPrefix(line, "[") && strings.HasSuffix(line, "]") {
			section = strings.Trim(line, "[]")
			continue
		}
		if !strings.EqualFold(section, "Service") {
			continue
		}
		key, value, ok := strings.Cut(line, "=")
		if !ok {
			continue
		}
		key = strings.TrimSpace(key)
		value = strings.TrimSpace(value)
		switch key {
		case "EnvironmentFile":
			if value == "" {
				out = append(out, unitAssign{kind: "reset-file"})
				continue
			}
			for _, entry := range splitEnvFilePaths(value) {
				out = append(out, unitAssign{kind: "file", path: strings.TrimPrefix(entry, "-"), optional: strings.HasPrefix(entry, "-")})
			}
		case "ExecStart":
			out = append(out, unitAssign{kind: "exec", value: value})
		case "Environment":
			if value == "" {
				out = append(out, unitAssign{kind: "reset-env"})
				continue
			}
			for _, assignment := range splitEnvAssignments(value) {
				envKey, envValue, ok := strings.Cut(assignment, "=")
				if !ok || strings.TrimSpace(envKey) == "" {
					continue
				}
				out = append(out, unitAssign{kind: "env", unit: path, key: strings.TrimSpace(envKey), value: envValue})
			}
		}
	}
	return out, nil
}

// unitAssignments parses the main unit and then its drop-ins, in the order
// systemd applies them. A missing file is skipped.
func unitAssignments(mainUnit string, dropIns []string) ([]unitAssign, error) {
	var out []unitAssign
	files := make([]string, 0, 1+len(dropIns))
	if mainUnit != "" {
		files = append(files, mainUnit)
	}
	files = append(files, dropIns...)
	for _, path := range files {
		parsed, err := parseUnitAssignments(path)
		if err != nil {
			if os.IsNotExist(err) {
				continue
			}
			return nil, err
		}
		out = append(out, parsed...)
	}
	return out, nil
}

func effectiveMMConfig(mainUnit string, dropIns []string) (mmConfigSource, error) {
	assigns, err := unitAssignments(mainUnit, dropIns)
	if err != nil {
		return mmConfigSource{}, err
	}
	var fromFile, fromEnv mmConfigSource
	for _, assign := range assigns {
		switch assign.kind {
		case "reset-file":
			fromFile = mmConfigSource{}
		case "reset-env":
			fromEnv = mmConfigSource{}
		case "file":
			for _, path := range envFileMatches(assign.path) {
				data, err := os.ReadFile(path)
				if err != nil {
					if os.IsNotExist(err) {
						continue
					}
					return mmConfigSource{}, err
				}
				if value, ok := parseEnvFile(string(data))["MM_CONFIG"]; ok {
					fromFile = mmConfigSource{value: value, source: path, found: true}
				}
			}
		case "env":
			if assign.key == "MM_CONFIG" {
				fromEnv = mmConfigSource{value: assign.value, source: assign.unit, found: true}
			}
		}
	}
	// systemd applies EnvironmentFile= over Environment=, whatever their order.
	if fromFile.found {
		return fromFile, nil
	}
	return fromEnv, nil
}

// unitStartConflict refuses a unit that would not run with envFile: one that
// requires an env file setup does not write, or whose ExecStart passes
// --config, which overrides MM_CONFIG.
func unitStartConflict(mainUnit string, dropIns []string, envFile string) error {
	assigns, err := unitAssignments(mainUnit, dropIns)
	if err != nil {
		return err
	}
	var required []string
	execStart := ""
	for _, assign := range assigns {
		switch assign.kind {
		case "reset-file":
			required = nil
		case "file":
			if !assign.optional {
				required = append(required, assign.path)
			}
		case "exec":
			execStart = assign.value
		}
	}
	for _, path := range required {
		if filepath.Clean(path) == filepath.Clean(envFile) {
			continue
		}
		if isEnvFilePattern(path) {
			if len(envFileMatches(path)) == 0 {
				return errors.Errorf("the mattermost unit requires a file matching %s, and none exists. Create one, or remove that EnvironmentFile line", path)
			}
			continue
		}
		if _, statErr := os.Stat(path); os.IsNotExist(statErr) {
			return errors.Errorf("the mattermost unit requires %s, which does not exist. Run setup with --env-file %s, or remove that EnvironmentFile line", path, path)
		}
	}
	if hasConfigFlag(execStart) {
		return errors.New("ExecStart in the mattermost unit passes --config, which overrides MM_CONFIG. Remove --config from ExecStart and run setup again")
	}
	return nil
}

// isEnvFilePattern reports whether an EnvironmentFile entry is a wildcard,
// which systemd expands to every matching file.
func isEnvFilePattern(path string) bool {
	return strings.ContainsAny(path, "*?[")
}

func envFileMatches(path string) []string {
	if !isEnvFilePattern(path) {
		return []string{path}
	}
	matches, err := filepath.Glob(path)
	if err != nil {
		return nil
	}
	return matches
}

func hasConfigFlag(execStart string) bool {
	args := splitEnvAssignments(execStart)
	if len(args) < 2 {
		return false
	}
	for _, arg := range args[1:] {
		if arg == "--config" || strings.HasPrefix(arg, "--config=") || (strings.HasPrefix(arg, "-c") && !strings.HasPrefix(arg, "--")) {
			return true
		}
	}
	return false
}

func mmConfigConflict(paths systemdPaths, envFile string) error {
	main := paths.mainUnit()
	if main == "" {
		return nil
	}
	dropIns, err := paths.dropIns()
	if err != nil {
		return err
	}
	if err = unitStartConflict(main, dropIns, envFile); err != nil {
		return err
	}
	src, err := effectiveMMConfig(main, dropIns)
	if err != nil {
		return err
	}
	if !src.found || filepath.Clean(src.source) == filepath.Clean(envFile) {
		return nil
	}
	if src.source == main || slices.Contains(dropIns, src.source) {
		return errors.Errorf("MM_CONFIG is already set in %s. Move it to an env file, or remove it, and run setup again", src.source)
	}
	return errors.Errorf("MM_CONFIG is already loaded from %s. Run setup again with --env-file %s to update that file; setup keeps its other settings", src.source, src.source)
}

func unitForInstall(envFile, installRoot string) string {
	content := strings.ReplaceAll(shippedMattermostUnit, DefaultEnvFile, envFile)
	root := filepath.Clean(installRoot)
	if root == "" || root == "." || root == "/opt/mattermost" {
		return content
	}
	return strings.ReplaceAll(content, "/opt/mattermost", root)
}

func installSystemd(paths systemdPaths, envFile, installRoot string, reload func() error) error {
	main := paths.mainUnit()
	if main == "" {
		if err := os.MkdirAll(filepath.Dir(paths.etcUnit), 0755); err != nil {
			return err
		}
		if err := os.WriteFile(paths.etcUnit, []byte(unitForInstall(envFile, installRoot)), 0644); err != nil {
			return err
		}
	} else {
		dropIns, err := paths.dropIns()
		if err != nil {
			return err
		}
		src, err := effectiveMMConfig(main, dropIns)
		if err != nil {
			return err
		}
		if !src.found || filepath.Clean(src.source) != filepath.Clean(envFile) {
			if err := writeDropIn(paths.dropInDir, envFile); err != nil {
				return err
			}
		}
	}
	if reload != nil {
		return reload()
	}
	return nil
}

func confirmSystemdEnv(paths systemdPaths, envFile string) error {
	dropIns, err := paths.dropIns()
	if err != nil {
		return err
	}
	src, err := effectiveMMConfig(paths.mainUnit(), dropIns)
	if err != nil {
		return err
	}
	if !src.found || filepath.Clean(src.source) != filepath.Clean(envFile) {
		return errors.Errorf("systemd unit does not load MM_CONFIG from %s", envFile)
	}
	return nil
}

func unitValue(path, want string) (string, bool) {
	data, err := os.ReadFile(path)
	if err != nil {
		return "", false
	}
	section := ""
	for line := range strings.SplitSeq(string(data), "\n") {
		line = strings.TrimSpace(line)
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		if strings.HasPrefix(line, "[") && strings.HasSuffix(line, "]") {
			section = strings.Trim(line, "[]")
			continue
		}
		if !strings.EqualFold(section, "Service") {
			continue
		}
		key, value, ok := strings.Cut(line, "=")
		if !ok || !strings.EqualFold(strings.TrimSpace(key), want) {
			continue
		}
		return systemdUnquote(strings.TrimSpace(value)), true
	}
	return "", false
}

func writeDropIn(dir, envFile string) error {
	if err := os.MkdirAll(dir, 0755); err != nil {
		return err
	}
	body := "[Service]\nEnvironmentFile=" + envFile + "\n"
	path := filepath.Join(dir, setupDropInName)
	existing, err := os.ReadFile(path)
	if err != nil && !os.IsNotExist(err) {
		return err
	}
	if string(existing) == body {
		return nil
	}
	return os.WriteFile(path, []byte(body), 0644)
}

func (e setupEnv) warnUnitBinary() {
	main := e.paths.mainUnit()
	if main == "" {
		return
	}
	execStart, ok := unitValue(main, "ExecStart")
	if !ok || execStart == "" {
		return
	}
	expected := filepath.Join(e.installRoot, "bin", "mattermost")
	if filepath.Clean(execStart) != filepath.Clean(expected) {
		e.warnf("The systemd unit starts %s, but this install's binary is %s. Setup does not rewrite an existing unit.", execStart, expected)
	}
}

func mattermostServiceActive() bool {
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	return exec.CommandContext(ctx, "systemctl", "is-active", "--quiet", "mattermost").Run() == nil
}

func mattermostLoadState() (string, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	out, err := exec.CommandContext(ctx, "systemctl", "show", "-p", "LoadState", "--value", "mattermost.service").Output()
	if err != nil {
		return "", errors.Wrap(err, "cannot read the state of mattermost.service from systemctl")
	}
	return strings.TrimSpace(string(out)), nil
}

func systemctlDaemonReload() error {
	out, err := exec.Command("systemctl", "daemon-reload").CombinedOutput()
	if err != nil {
		msg := strings.TrimSpace(string(out))
		if msg == "" {
			msg = err.Error()
		}
		return errors.Errorf("systemctl daemon-reload: %s", msg)
	}
	return nil
}
