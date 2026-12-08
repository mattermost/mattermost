// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

package setup

import (
	"fmt"
	"net"
	"net/url"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"sync"

	"github.com/pkg/errors"

	"github.com/mattermost/mattermost/server/v8/config"
)

// minimumRequiredPostgresVersion matches sqlstore.minimumRequiredPostgresVersion.
// The server logs and continues below this version; setup does the same.
const minimumRequiredPostgresVersion = 150000

// Defaults for the setup command's --env-file and --config-store flags.
const (
	DefaultEnvFile      = "/etc/mattermost/mattermost.env"
	ConfigStoreDatabase = "database"
)

const (
	defaultFileConfig    = "/etc/mattermost/config.json"
	mattermostUser       = "mattermost"
	mattermostHome       = "/var/lib/mattermost"
	stateDataDir         = "/var/lib/mattermost/data"
	stateLogDir          = "/var/log/mattermost"
	statePluginDir       = "/var/lib/mattermost/plugins"
	stateClientPluginDir = "/var/lib/mattermost/client/plugins"
	defaultGossipPort    = 8074
	configStoreFile      = "file"
	newInstallationLine  = "This is a new installation."
	existingInstallLine  = "This is an existing installation."
)

type clusterPeer struct {
	Hostname   string
	GossipPort int
	Port       int
}

func validateDatabaseURL(raw string) error {
	if strings.TrimSpace(raw) == "" {
		return errors.New("database URL is required")
	}
	if strings.ContainsAny(raw, "\r\n#") {
		return errors.New("database URL cannot contain a newline or '#', which systemd EnvironmentFile treats as a comment")
	}
	if !config.IsDatabaseDSN(raw) {
		return errors.New("database URL must use the postgres:// or postgresql:// scheme")
	}
	if _, err := url.Parse(raw); err != nil {
		return errors.New("database URL is not a valid URL")
	}
	return nil
}

func validateSiteURL(raw string) error {
	if raw == "" {
		return nil
	}
	parsed, err := url.Parse(raw)
	if err != nil || !parsed.IsAbs() || parsed.Host == "" || (parsed.Scheme != "http" && parsed.Scheme != "https") || parsed.User != nil || parsed.RawQuery != "" || parsed.Fragment != "" {
		return errors.New("SiteURL must be an absolute http:// or https:// URL with a host and no user info, query, or fragment")
	}
	return nil
}

func validateConfigStore(raw string) (string, error) {
	switch strings.ToLower(strings.TrimSpace(raw)) {
	case "", ConfigStoreDatabase:
		return ConfigStoreDatabase, nil
	case configStoreFile:
		return configStoreFile, nil
	default:
		return "", errors.New("--config-store must be database or file")
	}
}

func mmOverrides(environ []string) []string {
	var keys []string
	for _, entry := range environ {
		key, _, ok := strings.Cut(entry, "=")
		if ok && strings.HasPrefix(strings.ToUpper(key), "MM_") {
			keys = append(keys, key)
		}
	}
	slices.Sort(keys)
	return slices.Compact(keys)
}

// mergeEnvFile sets the keys setup owns in existing and keeps every other line
// and comment. An empty value removes the key.
func mergeEnvFile(existing, mmConfig, dataSource, logRoot string) string {
	keys := []string{"MM_CONFIG", "MM_SQLSETTINGS_DATASOURCE", "MM_LOG_PATH"}
	values := map[string]string{keys[0]: mmConfig, keys[1]: dataSource, keys[2]: logRoot}
	written := make(map[string]bool, len(keys))
	var b strings.Builder
	writeKey := func(key string) {
		if !written[key] && values[key] != "" {
			fmt.Fprintf(&b, "%s=%s\n", key, systemdQuote(values[key]))
		}
		written[key] = true
	}
	for line := range strings.SplitSeq(strings.TrimSuffix(existing, "\n"), "\n") {
		if existing == "" {
			break
		}
		if key, _, ok := strings.Cut(strings.TrimSpace(line), "="); ok {
			if _, owned := values[strings.TrimSpace(key)]; owned {
				writeKey(strings.TrimSpace(key))
				continue
			}
		}
		b.WriteString(line)
		b.WriteByte('\n')
	}
	for _, key := range keys {
		writeKey(key)
	}
	return b.String()
}

// systemdQuote wraps a value so systemd EnvironmentFile keeps spaces and quotes.
func systemdQuote(value string) string {
	var b strings.Builder
	b.WriteByte('"')
	for i := range len(value) {
		switch value[i] {
		case '\\', '"':
			b.WriteByte('\\')
		}
		b.WriteByte(value[i])
	}
	b.WriteByte('"')
	return b.String()
}

// rejectDifferentEnvURL stops a re-run from replacing MM_CONFIG unless --force
// is set. Setup does not rewrite the shared configuration row.
func rejectDifferentEnvURL(previous, next string, force bool) error {
	if previous != "" && previous != next && !force {
		return errors.New("database URL differs from the existing env file; pass --force to replace it")
	}
	return nil
}

func compareSchema(dbVersion int, hasMigrations bool, binaryVersion int) (string, error) {
	if !hasMigrations {
		return "", nil
	}
	if dbVersion > binaryVersion {
		return "", errors.Errorf("database schema version %d is newer than this binary (migration %d)", dbVersion, binaryVersion)
	}
	if dbVersion < binaryVersion {
		return fmt.Sprintf("Database schema version %d is older than this binary (migration %d). Setup will not migrate an existing installation; the server applies migrations on first start.", dbVersion, binaryVersion), nil
	}
	return "", nil
}

func postgresWarnings(version int, encoding string) []string {
	var warnings []string
	if version > 0 && version < minimumRequiredPostgresVersion {
		warnings = append(warnings, fmt.Sprintf("PostgreSQL version %s is older than 15. The server logs this and continues.", formatPostgresVersion(version)))
	}
	if encoding != "" && !strings.EqualFold(encoding, "UTF8") {
		warnings = append(warnings, fmt.Sprintf("Database encoding is %s, not UTF8.", encoding))
	}
	return warnings
}

func siteURLWarnings(raw string) []string {
	if raw == "" {
		return nil
	}
	parsed, err := url.Parse(raw)
	if err != nil {
		return nil
	}
	var warnings []string
	switch strings.ToLower(parsed.Hostname()) {
	case "localhost", "127.0.0.1", "::1":
		warnings = append(warnings, "Site URL is a loopback address. Other machines and TLS-terminating proxies will not match it.")
	}
	if parsed.Scheme == "http" {
		warnings = append(warnings, "Site URL uses http. Browsers will not treat it as a secure origin.")
	}
	return warnings
}

// siteURLPath returns the Site URL's path without a trailing slash, or "" when
// Mattermost is served from the root.
func siteURLPath(raw string) string {
	parsed, err := url.Parse(raw)
	if err != nil {
		return ""
	}
	return strings.TrimRight(parsed.Path, "/")
}

// siteURLSubpathWarning explains the manual step a subpath Site URL needs. The
// server rewrites the client assets on start, which fails when the mattermost
// user cannot write them, as in a deb or rpm install.
func siteURLSubpathWarning(siteURL, installRoot string) string {
	subpath := siteURLPath(siteURL)
	if subpath == "" {
		return ""
	}
	client := filepath.Join(installRoot, "client")
	return fmt.Sprintf("Site URL path is %s. If the mattermost user cannot write %s, the web client will not load until you run `mmctl config subpath --assets-dir %s --path %s` as root. Run it again after each upgrade.", subpath, client, client, subpath)
}

// unencryptedDatabaseWarning flags a URL that turns TLS off for a database on
// another machine. Without sslmode the driver requires TLS.
func unencryptedDatabaseWarning(raw string) string {
	parsed, err := url.Parse(raw)
	if err != nil {
		return ""
	}
	query := parsed.Query()
	mode := strings.ToLower(query.Get("sslmode"))
	switch mode {
	case "disable", "allow", "prefer":
	default:
		return ""
	}
	host := parsed.Hostname()
	if override := query.Get("host"); override != "" {
		host = override
	}
	if host == "" || strings.HasPrefix(host, "/") || strings.EqualFold(host, "localhost") {
		return ""
	}
	if ip := net.ParseIP(host); ip != nil && ip.IsLoopback() {
		return ""
	}
	return fmt.Sprintf("The database URL sets sslmode=%s for %s, so the database password and message data can cross the network unencrypted. Use sslmode=require, or verify-full to also check the server certificate.", mode, host)
}

func privilegedListenWarning(address string) string {
	_, portText, err := net.SplitHostPort(address)
	if err != nil {
		return ""
	}
	port, err := strconv.Atoi(portText)
	if err != nil || port <= 0 || port >= 1024 {
		return ""
	}
	return fmt.Sprintf("Listen address %s uses port %d. The mattermost service has no CAP_NET_BIND_SERVICE, so it cannot bind ports below 1024. Put a reverse proxy on this port and set ListenAddress to an unprivileged port.", address, port)
}

// dialPeers checks peers together. A refused connection is a warning, not a
// failed setup: a replaced node stays registered for 30 minutes.
func dialPeers(peers []clusterPeer, configuredPort int, dial func(string) error) []string {
	failed := make([]string, len(peers))
	var wg sync.WaitGroup
	for i, peer := range peers {
		wg.Add(1)
		go func(i int, peer clusterPeer) {
			defer wg.Done()
			addr := net.JoinHostPort(peer.Hostname, strconv.Itoa(peer.GossipPort))
			if err := dial(addr); err != nil {
				msg := fmt.Sprintf("%s did not accept a TCP connection on gossip port %d", peer.Hostname, peer.GossipPort)
				if peer.GossipPort != configuredPort {
					msg += fmt.Sprintf(" (ClusterSettings.GossipPort is %d)", configuredPort)
				}
				failed[i] = msg
			}
		}(i, peer)
	}
	wg.Wait()
	var out []string
	for _, msg := range failed {
		if msg != "" {
			out = append(out, msg)
		}
	}
	slices.Sort(out)
	return out
}

func peerIsSelf(peer clusterPeer, names []string) bool {
	host := strings.TrimSpace(peer.Hostname)
	if host == "" {
		return false
	}
	for _, name := range names {
		if name != "" && strings.EqualFold(host, name) {
			return true
		}
	}
	return false
}

func selfPeerNames(host, override string) []string {
	names := []string{strings.TrimSpace(host), strings.TrimSpace(override)}
	if short, _, ok := strings.Cut(host, "."); ok {
		names = append(names, short)
	}
	addrs, err := net.InterfaceAddrs()
	if err != nil {
		return names
	}
	for _, addr := range addrs {
		switch v := addr.(type) {
		case *net.IPNet:
			names = append(names, v.IP.String())
		case *net.IPAddr:
			names = append(names, v.IP.String())
		}
	}
	return names
}

type pathOwnership struct {
	uid  int
	gid  int
	mode os.FileMode
}

// serviceAccount is the mattermost user and group. Installs and packages have
// long given it /opt/mattermost, so it may own the binary and the
// configuration it already runs with.
type serviceAccount struct {
	uid int
	gid int
}

// writableByUntrusted reports whether a user other than root or svc can
// replace or rename the path. A nil svc trusts root only. A sticky directory
// only lets others remove their own entries, so it does not count.
func writableByUntrusted(o pathOwnership, svc *serviceAccount) bool {
	if o.uid != 0 && (svc == nil || o.uid != svc.uid) {
		return true
	}
	perm := o.mode.Perm()
	if perm&0o002 != 0 && !(o.mode.IsDir() && o.mode&os.ModeSticky != 0) {
		return true
	}
	return perm&0o020 != 0 && o.gid != 0 && (svc == nil || o.gid != svc.gid)
}

// untrustedWritablePaths returns the path and each parent directory that a
// user other than root or svc can change.
func untrustedWritablePaths(path string, stat func(string) (pathOwnership, error), svc *serviceAccount) ([]string, error) {
	var unsafe []string
	for p := filepath.Clean(path); ; p = filepath.Dir(p) {
		owner, err := stat(p)
		if err != nil {
			return nil, err
		}
		if writableByUntrusted(owner, svc) {
			unsafe = append(unsafe, p)
		}
		if p == filepath.Dir(p) {
			return unsafe, nil
		}
	}
}

func unsafeExecError(binary string, paths []string, svc *serviceAccount) error {
	return errors.Errorf("setup runs %s as root, but %s can change %s. %s", binary, untrustedWho(svc), strings.Join(paths, ", "), ownershipFix(paths, svc))
}

func untrustedWho(svc *serviceAccount) string {
	if svc == nil {
		return "a user other than root"
	}
	return "a user other than root or " + mattermostUser
}

func ownershipFix(paths []string, svc *serviceAccount) string {
	quoted := strings.Join(paths, " ")
	if svc == nil {
		return fmt.Sprintf("Run `chown root:root %s && chmod go-w %s`, then run setup again", quoted, quoted)
	}
	return fmt.Sprintf("Run `chmod o-w %s`. Each must be owned by root or %s, and writable by its group only when that group is root or %s. Then run setup again", quoted, mattermostUser, mattermostUser)
}

// checkInputFile refuses a file that setup reads as root when a user other than
// root or svc can change it or a directory above it: that user would choose the
// database setup connects to, or the configuration it imports. Symlinks are
// resolved, and the directories holding the link are checked too, so the link cannot be
// swapped after the check. Callers read the returned absolute path,
// which keeps the directory a configuration's relative files are found in.
// The returned warning flags a file other users can read.
func checkInputFile(flag, path string, stat func(string) (pathOwnership, error), svc *serviceAccount) (absPath, warning string, err error) {
	abs, err := filepath.Abs(path)
	if err != nil {
		return "", "", errors.Wrapf(err, "cannot resolve %s %s", flag, path)
	}
	resolved, err := filepath.EvalSymlinks(abs)
	if err != nil {
		return "", "", errors.Wrapf(err, "cannot read %s %s", flag, path)
	}
	unsafe, err := untrustedWritablePaths(resolved, stat, svc)
	if err != nil {
		return "", "", err
	}
	if resolved != abs {
		linkDirs, linkErr := untrustedWritablePaths(filepath.Dir(abs), stat, svc)
		if linkErr != nil {
			return "", "", linkErr
		}
		for _, dir := range linkDirs {
			if !slices.Contains(unsafe, dir) {
				unsafe = append(unsafe, dir)
			}
		}
	}
	if len(unsafe) > 0 {
		return "", "", errors.Errorf("setup trusts %s %s as root, but %s can change %s. %s", flag, path, untrustedWho(svc), strings.Join(unsafe, ", "), ownershipFix(unsafe, svc))
	}
	owner, err := stat(resolved)
	if err != nil {
		return "", "", err
	}
	perm := owner.mode.Perm()
	if perm&0o004 != 0 || (perm&0o040 != 0 && owner.gid != 0) {
		warning = fmt.Sprintf("Users other than root can read %s, which can hold the database password. Run `chmod 600 %s`.", resolved, resolved)
	}
	return abs, warning, nil
}

func needsPrivilegeProbe(hasMigrations bool) bool {
	return !hasMigrations
}
