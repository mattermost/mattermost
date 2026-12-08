// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

package setup

import (
	"net"
	"os"
	"os/user"
	"path/filepath"
	"slices"
	"strconv"
	"strings"

	"github.com/pkg/errors"

	"github.com/mattermost/mattermost/server/public/model"
)

func createProbeFile(dir string) error {
	file, err := os.CreateTemp(dir, ".mm-setup-probe-*")
	if err != nil {
		return err
	}
	name := file.Name()
	if err := file.Close(); err != nil {
		_ = os.Remove(name)
		return err
	}
	return os.Remove(name)
}

func probeDirWritable(dir string, uid, gid int) error {
	if os.Geteuid() == uid {
		return createProbeFile(dir)
	}
	return probeDirWritableAs(dir, uid, gid)
}

func ensureRuntimeDirs(dirs, roots []string, uid, gid int) error {
	for _, dir := range dirs {
		if err := mkdirOwned(dir, roots, uid, gid); err != nil {
			return err
		}
		if err := probeDirWritable(dir, uid, gid); err != nil {
			return errors.Errorf("%s is not writable by the mattermost user (owner %s). Run: chown %s:%s %s", dir, fileOwner(dir), mattermostUser, mattermostUser, dir)
		}
	}
	return nil
}

// mkdirOwned creates dir when it is missing. Directory paths can be set in the
// System Console, so setup only creates dir when it resolves inside one of
// roots, and only hands the created directories inside roots to the service
// user. Parents outside roots are created root-owned with mode 0755.
func mkdirOwned(dir string, roots []string, uid, gid int) error {
	dir = filepath.Clean(dir)
	var created []string
	cur := dir
	for {
		if _, err := os.Lstat(cur); err == nil {
			break
		} else if !os.IsNotExist(err) {
			return errors.Wrapf(err, "cannot stat %s", cur)
		}
		created = append(created, cur)
		parent := filepath.Dir(cur)
		if parent == cur {
			break
		}
		cur = parent
	}
	if len(created) == 0 {
		return nil
	}
	if !resolvesUnder(dir, roots) {
		return errors.Errorf("%s does not exist. Setup only creates directories under %s. Create it, owned by %s, and run setup again", dir, strings.Join(roots, ", "), mattermostUser)
	}
	for _, path := range slices.Backward(created) {
		owned := resolvesUnder(path, roots)
		mode := os.FileMode(0755)
		if owned {
			mode = 0750
		}
		if err := os.Mkdir(path, mode); err != nil {
			return errors.Wrapf(err, "cannot create %s", path)
		}
		if !owned || os.Geteuid() != 0 {
			continue
		}
		if !resolvesUnder(path, roots) {
			return errors.Errorf("%s moved outside %s while setup was creating it", path, strings.Join(roots, ", "))
		}
		if err := os.Lchown(path, uid, gid); err != nil {
			return errors.Wrapf(err, "cannot chown %s", path)
		}
	}
	return nil
}

// resolvesUnder reports whether path, with symlinks in its existing part
// resolved, is one of roots or inside one.
func resolvesUnder(path string, roots []string) bool {
	resolved, err := resolveExisting(path)
	if err != nil {
		return false
	}
	for _, root := range roots {
		base, rootErr := resolveExisting(root)
		if rootErr != nil {
			continue
		}
		rel, relErr := filepath.Rel(base, resolved)
		if relErr == nil && rel != ".." && !strings.HasPrefix(rel, ".."+string(filepath.Separator)) {
			return true
		}
	}
	return false
}

func resolveExisting(path string) (string, error) {
	path = filepath.Clean(path)
	var missing []string
	for {
		resolved, err := filepath.EvalSymlinks(path)
		if err == nil {
			return filepath.Join(append([]string{resolved}, missing...)...), nil
		}
		if !os.IsNotExist(err) {
			return "", err
		}
		parent := filepath.Dir(path)
		if parent == path {
			return "", err
		}
		missing = append([]string{filepath.Base(path)}, missing...)
		path = parent
	}
}

type statePaths struct {
	data          string
	logs          string
	plugins       string
	clientPlugins string
}

func defaultStatePaths() statePaths {
	return statePaths{
		data:          stateDataDir,
		logs:          stateLogDir,
		plugins:       statePluginDir,
		clientPlugins: stateClientPluginDir,
	}
}

func legacyStatePath(value string, defaults ...string) bool {
	if strings.TrimSpace(value) == "" {
		return true
	}
	cleaned := filepath.Clean(value)
	for _, candidate := range defaults {
		if cleaned == filepath.Clean(candidate) {
			return true
		}
	}
	return false
}

func applyNewInstallPaths(cfg *model.Config, paths statePaths) {
	if cfg.FileSettings.Directory == nil || legacyStatePath(*cfg.FileSettings.Directory, model.FileSettingsDefaultDirectory, "data", "./data", "./data/") {
		cfg.FileSettings.Directory = model.NewPointer(paths.data)
	}
	if cfg.FileSettings.ExportDirectory == nil || legacyStatePath(*cfg.FileSettings.ExportDirectory, model.FileSettingsDefaultDirectory, "data", "./data", "./data/") {
		cfg.FileSettings.ExportDirectory = model.NewPointer(*cfg.FileSettings.Directory)
	}
	if cfg.LogSettings.FileLocation == nil || legacyStatePath(*cfg.LogSettings.FileLocation, "logs", "./logs", "./logs/") {
		cfg.LogSettings.FileLocation = model.NewPointer(paths.logs)
	}
	if cfg.PluginSettings.Directory == nil || legacyStatePath(*cfg.PluginSettings.Directory, model.PluginSettingsDefaultDirectory, "plugins", "./plugins") {
		cfg.PluginSettings.Directory = model.NewPointer(paths.plugins)
	}
	if cfg.PluginSettings.ClientDirectory == nil || legacyStatePath(*cfg.PluginSettings.ClientDirectory, model.PluginSettingsDefaultClientDirectory, "client/plugins", "./client/plugins") {
		cfg.PluginSettings.ClientDirectory = model.NewPointer(paths.clientPlugins)
	}
}

func newInstallDirs(cfg *model.Config, paths statePaths) *modelConfigDirs {
	applied := &model.Config{}
	if cfg != nil {
		applied = cfg.Clone()
	}
	applied.SetDefaults()
	applyNewInstallPaths(applied, paths)
	return dirsFromConfig(applied)
}

type modelConfigDirs struct {
	data          string
	logs          string
	plugins       string
	clientPlugins string
	export        string
}

func runtimeDirs(root string, cfg *modelConfigDirs) []string {
	data := model.FileSettingsDefaultDirectory
	logs := "logs"
	plugins := model.PluginSettingsDefaultDirectory
	client := model.PluginSettingsDefaultClientDirectory
	if cfg != nil {
		if cfg.data != "" {
			data = cfg.data
		}
		if cfg.logs != "" {
			logs = cfg.logs
		}
		if cfg.plugins != "" {
			plugins = cfg.plugins
		}
		if cfg.clientPlugins != "" {
			client = cfg.clientPlugins
		}
	}
	dirs := []string{
		resolveUnderRoot(root, data),
		resolveUnderRoot(root, logs),
		resolveUnderRoot(root, plugins),
		resolveUnderRoot(root, client),
	}
	if cfg != nil && cfg.export != "" {
		export := resolveUnderRoot(root, cfg.export)
		if export != dirs[0] {
			dirs = append(dirs, export)
		}
	}
	return dirs
}

func resolveUnderRoot(root, path string) string {
	if filepath.IsAbs(path) {
		return filepath.Clean(path)
	}
	return filepath.Join(root, filepath.Clean(path))
}

// logRootFor returns the MM_LOG_PATH value for the configured log directory.
// The server only reads logs under MM_LOG_PATH or <installRoot>/logs, so a
// directory outside the default needs the variable for Server Logs and
// support packets to work.
func logRootFor(installRoot string, dirs *modelConfigDirs) string {
	if dirs == nil || dirs.logs == "" {
		return ""
	}
	logs := resolveUnderRoot(installRoot, dirs.logs)
	if logs == filepath.Join(installRoot, "logs") {
		return ""
	}
	return logs
}

// writeEnvFile sets setup's keys in the env file and keeps every other line,
// so per-host settings an admin added survive a second run.
func writeEnvFile(path, mmConfig, dataSource, logRoot string, fileStore bool) error {
	existing, err := os.ReadFile(path)
	if err != nil && !os.IsNotExist(err) {
		return err
	}
	if err := ensureConfigDir(filepath.Dir(path), fileStore); err != nil {
		return err
	}
	contents := mergeEnvFile(string(existing), mmConfig, dataSource, logRoot)
	return replaceFile(path, ".mattermost.env.*", func(tmp *os.File) error {
		_, writeErr := tmp.WriteString(contents)
		return writeErr
	}, 0, 0)
}

// replaceFile writes a root-owned temp file in the target directory and renames
// it over path. The rename replaces a symlink at path rather than following it.
func replaceFile(path, pattern string, write func(*os.File) error, uid, gid int) error {
	if info, err := os.Lstat(path); err == nil && !info.Mode().IsRegular() {
		return errors.Errorf("%s is not a regular file. Remove it and run setup again", path)
	}
	tmp, err := os.CreateTemp(filepath.Dir(path), pattern)
	if err != nil {
		return err
	}
	tmpName := tmp.Name()
	cleanup := true
	defer func() {
		if cleanup {
			_ = os.Remove(tmpName)
		}
	}()
	if err := tmp.Chmod(0600); err != nil {
		_ = tmp.Close()
		return err
	}
	if err := write(tmp); err != nil {
		_ = tmp.Close()
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	// The config store saves by renaming a new file over tmpName, so the open
	// handle no longer names the file that is published.
	if err := os.Chmod(tmpName, 0600); err != nil {
		return err
	}
	if os.Geteuid() == 0 {
		if err := os.Lchown(tmpName, uid, gid); err != nil {
			return err
		}
	}
	if err := os.Rename(tmpName, path); err != nil {
		return err
	}
	cleanup = false
	return nil
}

// ensureConfigDir creates the directory for the env file. /etc/mattermost is
// root:mattermost: mode 1770 when the configuration is a file there, so the
// service can save it and create certificate files, and 0750 otherwise.
func ensureConfigDir(dir string, fileStore bool) error {
	mode := os.FileMode(0755)
	shared := filepath.Clean(dir) == filepath.Dir(DefaultEnvFile)
	if shared {
		mode = 0750
		if fileStore {
			mode = os.ModeSticky | 0770
		}
	}
	if err := os.MkdirAll(dir, mode); err != nil {
		return err
	}
	if !shared || os.Geteuid() != 0 {
		return nil
	}
	gid := 0
	if group, err := user.LookupGroup(mattermostUser); err == nil {
		if n, convErr := strconv.Atoi(group.Gid); convErr == nil {
			gid = n
		}
	}
	if err := os.Chown(dir, 0, gid); err != nil {
		return err
	}
	return os.Chmod(dir, mode)
}

func readEnvValues(path string) (map[string]string, bool, error) {
	data, err := os.ReadFile(path)
	if os.IsNotExist(err) {
		return nil, false, nil
	}
	if err != nil {
		return nil, false, err
	}
	return parseEnvFile(string(data)), true, nil
}

func existingConfigFile(root string) (string, bool) {
	for _, path := range []string{
		filepath.Join(root, "config", "config.json"),
		filepath.Join(root, "config.json"),
	} {
		info, err := os.Stat(path)
		if err == nil && !info.IsDir() {
			return path, true
		}
	}
	return "", false
}

func executablePath() string {
	exe, err := os.Executable()
	if err != nil {
		return ""
	}
	if resolved, resolveErr := filepath.EvalSymlinks(exe); resolveErr == nil {
		return resolved
	}
	return exe
}

func detectInstallRoot() string {
	exe := executablePath()
	if exe == "" {
		return "/opt/mattermost"
	}
	dir := filepath.Dir(exe)
	if filepath.Base(dir) == "bin" {
		return filepath.Dir(dir)
	}
	return "/opt/mattermost"
}

func bindAndClose(network, address string) error {
	switch network {
	case "tcp":
		ln, err := net.Listen(network, address)
		if err != nil {
			return err
		}
		return ln.Close()
	case "udp":
		pc, err := net.ListenPacket(network, address)
		if err != nil {
			return err
		}
		return pc.Close()
	default:
		return errors.Errorf("unsupported network %s", network)
	}
}
