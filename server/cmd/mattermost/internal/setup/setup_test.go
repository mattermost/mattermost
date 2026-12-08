// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

package setup

import (
	"bufio"
	"bytes"
	"os"
	"os/user"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/pkg/errors"
	"github.com/stretchr/testify/require"

	"github.com/mattermost/mattermost/server/public/model"
)

// Test Main removes the database settings Server CI exports. The config store
// applies them as overrides and keeps them out of saved configuration.
func TestMain(m *testing.M) {
	os.Unsetenv("MM_SQLSETTINGS_DRIVERNAME")
	os.Unsetenv("MM_SQLSETTINGS_DATASOURCE")
	os.Exit(m.Run())
}

func TestValidateDatabaseURL(t *testing.T) {
	t.Parallel()
	ok := "postgres://mmuser:secret@db.example.com:5432/mattermost?sslmode=disable"
	require.NoError(t, validateDatabaseURL(ok))
	require.NoError(t, validateDatabaseURL("postgresql://mmuser@/mattermost?host=/var/run/postgresql"))

	for _, raw := range []string{
		"",
		"   ",
		"mysql://mmuser@localhost/mattermost",
		"http://db.example.com/mattermost",
		"postgres://mmuser:secret@db.example.com/mattermost\nMM_CONFIG=other",
		"postgres://mmuser:secret@db.example.com/mattermost#comment",
	} {
		require.Error(t, validateDatabaseURL(raw), raw)
	}
}

func TestValidateSiteURL(t *testing.T) {
	t.Parallel()
	require.NoError(t, validateSiteURL(""))
	require.NoError(t, validateSiteURL("https://mattermost.example.com"))
	require.NoError(t, validateSiteURL("https://mattermost.example.com/team"))
	require.NoError(t, validateSiteURL("http://localhost:8065"))

	for _, raw := range []string{
		"mattermost.example.com",
		"ftp://mattermost.example.com",
		"https://user:pass@mattermost.example.com",
		"https://mattermost.example.com?x=1",
		"https://mattermost.example.com#frag",
		"/relative",
	} {
		require.Error(t, validateSiteURL(raw), raw)
	}
}

func TestWritableByUntrusted(t *testing.T) {
	t.Parallel()
	svc := &serviceAccount{uid: 999, gid: 999}
	for name, tc := range map[string]struct {
		owner pathOwnership
		svc   *serviceAccount
		want  bool
	}{
		"root 0755":                         {owner: pathOwnership{mode: 0o755}, want: false},
		"root world-writable":               {owner: pathOwnership{mode: 0o777}, want: true},
		"root sticky directory":             {owner: pathOwnership{mode: os.ModeDir | os.ModeSticky | 0o777}, want: false},
		"root group-writable root":          {owner: pathOwnership{mode: 0o775}, want: false},
		"root group-writable other group":   {owner: pathOwnership{gid: 1000, mode: 0o775}, svc: svc, want: true},
		"root group-writable service group": {owner: pathOwnership{gid: 999, mode: 0o775}, svc: svc, want: false},
		"service user, no service account":  {owner: pathOwnership{uid: 999, gid: 999, mode: 0o755}, want: true},
		"service user":                      {owner: pathOwnership{uid: 999, gid: 999, mode: 0o775}, svc: svc, want: false},
		"service user world-writable":       {owner: pathOwnership{uid: 999, gid: 999, mode: 0o777}, svc: svc, want: true},
		"other user":                        {owner: pathOwnership{uid: 1000, gid: 1000, mode: 0o755}, svc: svc, want: true},
	} {
		t.Run(name, func(t *testing.T) {
			require.Equal(t, tc.want, writableByUntrusted(tc.owner, tc.svc))
		})
	}
}

func TestCheckInputFile(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	file := filepath.Join(dir, "database.url")
	require.NoError(t, os.WriteFile(file, []byte("postgres://db/mm\n"), 0600))
	resolved, err := filepath.EvalSymlinks(file)
	require.NoError(t, err)
	owners := map[string]pathOwnership{resolved: {mode: 0o600}}
	stat := func(p string) (pathOwnership, error) {
		if o, ok := owners[p]; ok {
			return o, nil
		}
		return pathOwnership{mode: os.ModeDir | 0o755}, nil
	}

	checked, warning, err := checkInputFile("--database-url-file", file, stat, nil)
	require.NoError(t, err)
	require.Empty(t, warning)
	require.Equal(t, file, checked, "callers read the path as given, made absolute")

	owners[resolved] = pathOwnership{mode: 0o644}
	_, warning, err = checkInputFile("--database-url-file", file, stat, nil)
	require.NoError(t, err)
	require.Contains(t, warning, "chmod 600 "+resolved)

	owners[resolved] = pathOwnership{gid: 0, mode: 0o640}
	_, warning, err = checkInputFile("--database-url-file", file, stat, nil)
	require.NoError(t, err)
	require.Empty(t, warning, "readable only by root's group")

	owners[resolved] = pathOwnership{uid: 1000, gid: 1000, mode: 0o600}
	_, _, err = checkInputFile("--database-url-file", file, stat, nil)
	require.Error(t, err)
	require.Contains(t, err.Error(), "chown root:root "+resolved)

	svc := &serviceAccount{uid: 999, gid: 999}
	owners[resolved] = pathOwnership{uid: 999, gid: 999, mode: 0o600}
	_, _, err = checkInputFile("--migrate-from", file, stat, svc)
	require.NoError(t, err, "the service's own config.json")
	_, _, err = checkInputFile("--database-url-file", file, stat, nil)
	require.Error(t, err, "the URL file trusts root only")

	owners[resolved] = pathOwnership{mode: 0o600}
	owners[filepath.Dir(resolved)] = pathOwnership{mode: os.ModeDir | 0o777}
	_, _, err = checkInputFile("--migrate-from", file, stat, svc)
	require.Error(t, err)
	require.Contains(t, err.Error(), "--migrate-from")
	require.Contains(t, err.Error(), filepath.Dir(resolved))

	_, _, err = checkInputFile("--database-url-file", filepath.Join(dir, "missing"), stat, nil)
	require.Error(t, err)
}

func TestCheckInputFileFollowsSymlinks(t *testing.T) {
	t.Parallel()
	unsafeDir := t.TempDir()
	target := filepath.Join(unsafeDir, "database.url")
	require.NoError(t, os.WriteFile(target, []byte("postgres://db/mm\n"), 0600))
	resolvedDir, err := filepath.EvalSymlinks(unsafeDir)
	require.NoError(t, err)
	link := filepath.Join(t.TempDir(), "database.url")
	require.NoError(t, os.Symlink(target, link))
	stat := func(p string) (pathOwnership, error) {
		if p == resolvedDir {
			return pathOwnership{uid: 1000, gid: 1000, mode: os.ModeDir | 0o755}, nil
		}
		if strings.HasSuffix(p, "database.url") {
			return pathOwnership{mode: 0o600}, nil
		}
		return pathOwnership{mode: os.ModeDir | 0o755}, nil
	}

	_, _, err = checkInputFile("--database-url-file", link, stat, nil)
	require.Error(t, err)
	require.Contains(t, err.Error(), resolvedDir)
}

func TestCheckInputFileChecksLinkDirectory(t *testing.T) {
	t.Parallel()
	target := filepath.Join(t.TempDir(), "database.url")
	require.NoError(t, os.WriteFile(target, []byte("postgres://db/mm\n"), 0600))
	linkDir := t.TempDir()
	link := filepath.Join(linkDir, "database.url")
	require.NoError(t, os.Symlink(target, link))
	stat := func(p string) (pathOwnership, error) {
		if p == linkDir {
			return pathOwnership{uid: 1000, gid: 1000, mode: os.ModeDir | 0o755}, nil
		}
		if strings.HasSuffix(p, "database.url") {
			return pathOwnership{mode: 0o600}, nil
		}
		return pathOwnership{mode: os.ModeDir | 0o755}, nil
	}

	_, _, err := checkInputFile("--database-url-file", link, stat, nil)
	require.Error(t, err, "another user could swap the link")
	require.Contains(t, err.Error(), linkDir)
}

func TestSetupRefusesInputFileWritableByNonRoot(t *testing.T) {
	env, opts, _, calls := newTestSetup(t)
	path := filepath.Join(t.TempDir(), "database.url")
	require.NoError(t, os.WriteFile(path, []byte(opts.DatabaseURL+"\n"), 0600))
	resolved, err := filepath.EvalSymlinks(path)
	require.NoError(t, err)
	opts.DatabaseURL = ""
	opts.DatabaseURLFile = path
	env.binaryPath = "/opt/mattermost/bin/mattermost"
	env.statOwnership = func(p string) (pathOwnership, error) {
		if p == resolved {
			return pathOwnership{uid: 1000, gid: 1000, mode: 0o600}, nil
		}
		if p == env.binaryPath {
			return pathOwnership{mode: 0o755}, nil
		}
		return pathOwnership{mode: os.ModeDir | 0o755}, nil
	}

	err = runSetup(opts, env)
	require.Error(t, err)
	require.Contains(t, err.Error(), "--database-url-file")
	require.Empty(t, calls.order)
	_, statErr := os.Stat(opts.EnvFile)
	require.True(t, os.IsNotExist(statErr))
}

func TestUntrustedWritablePaths(t *testing.T) {
	t.Parallel()
	svc := &serviceAccount{uid: 999, gid: 999}
	owners := map[string]pathOwnership{
		"/opt/mattermost/bin/mattermost": {mode: 0o777},
		"/opt/mattermost/bin":            {mode: os.ModeDir | 0o755},
		"/opt/mattermost":                {uid: 1000, gid: 1000, mode: os.ModeDir | 0o755},
	}
	stat := func(p string) (pathOwnership, error) {
		if o, ok := owners[p]; ok {
			return o, nil
		}
		return pathOwnership{mode: os.ModeDir | 0o755}, nil
	}
	unsafe, err := untrustedWritablePaths("/opt/mattermost/bin/mattermost", stat, svc)
	require.NoError(t, err)
	require.Equal(t, []string{"/opt/mattermost/bin/mattermost", "/opt/mattermost"}, unsafe)

	owners["/opt/mattermost/bin/mattermost"] = pathOwnership{mode: 0o755}
	owners["/opt/mattermost"] = pathOwnership{mode: os.ModeDir | 0o755}
	unsafe, err = untrustedWritablePaths("/opt/mattermost/bin/mattermost", stat, svc)
	require.NoError(t, err)
	require.Empty(t, unsafe)

	// The layout the deb package and the earlier guides create.
	for _, p := range []string{"/opt/mattermost/bin/mattermost", "/opt/mattermost/bin", "/opt/mattermost"} {
		owners[p] = pathOwnership{uid: 999, gid: 999, mode: owners[p].mode | 0o775}
	}
	unsafe, err = untrustedWritablePaths("/opt/mattermost/bin/mattermost", stat, svc)
	require.NoError(t, err)
	require.Empty(t, unsafe)

	unsafe, err = untrustedWritablePaths("/opt/mattermost/bin/mattermost", stat, nil)
	require.NoError(t, err)
	require.Len(t, unsafe, 3, "without the service user only root is trusted")
}

func TestSetupAcceptsBinaryOwnedByServiceUser(t *testing.T) {
	env, opts, _, _ := newTestSetup(t)
	uid, gid, err := env.lookupUser(mattermostUser)
	require.NoError(t, err)
	env.binaryPath = "/opt/mattermost/bin/mattermost"
	env.statOwnership = func(p string) (pathOwnership, error) {
		if strings.HasPrefix(p, "/opt/mattermost") {
			return pathOwnership{uid: uid, gid: gid, mode: os.ModeDir | 0o775}, nil
		}
		return pathOwnership{mode: os.ModeDir | 0o755}, nil
	}

	require.NoError(t, runSetup(opts, env))
}

func TestSetupRefusesBinaryWritableByNonRoot(t *testing.T) {
	env, opts, _, calls := newTestSetup(t)
	env.binaryPath = "/opt/mattermost/bin/mattermost"
	env.statOwnership = func(p string) (pathOwnership, error) {
		if p == env.binaryPath {
			return pathOwnership{uid: 1000, gid: 1000, mode: 0o777}, nil
		}
		return pathOwnership{mode: os.ModeDir | 0o755}, nil
	}

	err := runSetup(opts, env)
	require.Error(t, err)
	require.Contains(t, err.Error(), "chmod o-w /opt/mattermost/bin/mattermost")
	require.Empty(t, calls.order)
	_, statErr := os.Stat(opts.EnvFile)
	require.True(t, os.IsNotExist(statErr))
}

func TestDatabaseURLFlagWarnsAboutPassword(t *testing.T) {
	t.Parallel()
	var out bytes.Buffer
	env := setupEnv{out: &out, errOut: &out}

	_, err := env.obtainDatabaseURL(Options{DatabaseURL: "postgres://mmuser@db/mattermost"})
	require.NoError(t, err)
	require.Empty(t, out.String())

	_, err = env.obtainDatabaseURL(Options{DatabaseURL: "postgres://mmuser:secret@db/mattermost"})
	require.NoError(t, err)
	require.Contains(t, out.String(), "--database-url-file")
	require.NotContains(t, out.String(), "secret")
}

func TestRejectDifferentEnvURL(t *testing.T) {
	t.Parallel()
	const next = "postgres://mmuser:new@db.example.com/mattermost"
	const previous = "postgres://mmuser:old@db.example.com/mattermost"

	require.NoError(t, rejectDifferentEnvURL(next, next, false))
	require.Error(t, rejectDifferentEnvURL(previous, next, false))
	require.NoError(t, rejectDifferentEnvURL(previous, next, true))
	require.NoError(t, rejectDifferentEnvURL("", next, false))
}

func TestSystemdQuoteRoundTrip(t *testing.T) {
	t.Parallel()
	raw := `postgres://mmuser:se cret"\@db/mattermost`
	require.Equal(t, raw, systemdUnquote(systemdQuote(raw)))
	vals := parseEnvFile(mergeEnvFile("", raw, raw, "/var/log/mattermost"))
	require.Equal(t, raw, vals["MM_CONFIG"])
	require.Equal(t, raw, vals["MM_SQLSETTINGS_DATASOURCE"])
	require.Equal(t, "/var/log/mattermost", vals["MM_LOG_PATH"])

	_, hasLogPath := parseEnvFile(mergeEnvFile("", raw, "", ""))["MM_LOG_PATH"]
	require.False(t, hasLogPath)
}

func TestMergeEnvFileKeepsOtherLines(t *testing.T) {
	t.Parallel()
	existing := "# per-host settings\nMM_CONFIG=\"postgres://old\"\nMM_CLUSTERSETTINGS_OVERRIDEHOSTNAME=node1\nMM_LOG_PATH=\"/var/log/mattermost\"\nMM_CONFIG=\"postgres://dup\"\n"
	merged := mergeEnvFile(existing, "/etc/mattermost/config.json", "", "")
	require.Equal(t, "# per-host settings\nMM_CONFIG=\"/etc/mattermost/config.json\"\nMM_CLUSTERSETTINGS_OVERRIDEHOSTNAME=node1\n", merged)

	merged = mergeEnvFile("MM_SERVICESETTINGS_ENABLELOCALMODE=true", "postgres://new", "postgres://new", "")
	require.Equal(t, "MM_SERVICESETTINGS_ENABLELOCALMODE=true\nMM_CONFIG=\"postgres://new\"\nMM_SQLSETTINGS_DATASOURCE=\"postgres://new\"\n", merged)
}

func TestLogRootFor(t *testing.T) {
	t.Parallel()
	root := "/opt/mattermost"
	for name, tc := range map[string]struct {
		logs string
		want string
	}{
		"unset":               {logs: "", want: ""},
		"relative default":    {logs: "./logs", want: ""},
		"absolute default":    {logs: "/opt/mattermost/logs/", want: ""},
		"setup state dir":     {logs: "/var/log/mattermost", want: "/var/log/mattermost"},
		"relative custom":     {logs: "custom-logs", want: "/opt/mattermost/custom-logs"},
		"no config directory": {logs: "-", want: ""},
	} {
		t.Run(name, func(t *testing.T) {
			var dirs *modelConfigDirs
			if tc.logs != "-" {
				dirs = &modelConfigDirs{logs: tc.logs}
			}
			require.Equal(t, tc.want, logRootFor(root, dirs))
		})
	}
}

func TestPrivilegedListenWarning(t *testing.T) {
	t.Parallel()
	require.Empty(t, privilegedListenWarning(":8065"))
	require.Contains(t, privilegedListenWarning(":443"), "443")
	require.Contains(t, privilegedListenWarning(":443"), "reverse proxy")
}

func TestPeerIsSelf(t *testing.T) {
	t.Parallel()
	peer := clusterPeer{Hostname: "Setup-Host"}
	require.True(t, peerIsSelf(peer, []string{"setup-host"}))
	require.False(t, peerIsSelf(peer, []string{"other.example.com"}))
}

func TestCompareSchema(t *testing.T) {
	t.Parallel()
	warning, err := compareSchema(0, false, 234)
	require.NoError(t, err)
	require.Empty(t, warning)

	warning, err = compareSchema(200, true, 234)
	require.NoError(t, err)
	require.NotEmpty(t, warning)

	_, err = compareSchema(300, true, 234)
	require.Error(t, err)

	warning, err = compareSchema(234, true, 234)
	require.NoError(t, err)
	require.Empty(t, warning)
}

func TestDialPeers(t *testing.T) {
	t.Parallel()
	var mu sync.Mutex
	var dialed []string
	peers := []clusterPeer{{Hostname: "a.example.com", GossipPort: 8074}, {Hostname: "b.example.com", GossipPort: 8075}}
	failed := dialPeers(peers, 8074, func(addr string) error {
		mu.Lock()
		dialed = append(dialed, addr)
		mu.Unlock()
		if strings.HasPrefix(addr, "b.example.com") {
			return errors.New("connection refused")
		}
		return nil
	})
	require.Len(t, failed, 1)
	require.Contains(t, failed[0], "b.example.com")
	require.Contains(t, failed[0], "8075")
	require.Contains(t, failed[0], "8074")
	require.ElementsMatch(t, []string{"a.example.com:8074", "b.example.com:8075"}, dialed)
}

func TestMMOverrides(t *testing.T) {
	t.Parallel()
	require.Empty(t, mmOverrides([]string{"PATH=/usr/bin", "HOME=/root"}))
	require.Equal(t, []string{"MM_CONFIG", "MM_SQLSETTINGS_DATASOURCE"}, mmOverrides([]string{
		"MM_SQLSETTINGS_DATASOURCE=postgres://db",
		"PATH=/bin",
		"MM_CONFIG=postgres://db",
		"MM_CONFIG=postgres://db",
	}))
	require.Equal(t, []string{"mm_servicesettings_siteurl"}, mmOverrides([]string{"mm_servicesettings_siteurl=http://x"}))
}

func TestActiveConfigQueryIsReadOnly(t *testing.T) {
	t.Parallel()
	upper := strings.ToUpper(activeConfigQuery)
	require.Contains(t, upper, "SELECT")
	require.NotContains(t, upper, "INSERT")
	require.NotContains(t, upper, "UPDATE")
	require.NotContains(t, upper, "DELETE")
}

func TestNeedsPrivilegeProbe(t *testing.T) {
	t.Parallel()
	require.True(t, needsPrivilegeProbe(false))
	require.False(t, needsPrivilegeProbe(true))
}

func TestOSPrettyName(t *testing.T) {
	t.Parallel()
	ubuntu := "NAME=\"Ubuntu\"\nVERSION=\"26.04.1 LTS (Resolute Raccoon)\"\nID=ubuntu\nPRETTY_NAME=\"Ubuntu 26.04.1 LTS\"\n"
	require.Equal(t, "Ubuntu 26.04.1 LTS", osPrettyName(ubuntu, ""))
	rhel := "NAME=\"Red Hat Enterprise Linux\"\nVERSION_ID=\"9.4\"\n"
	require.Equal(t, "Red Hat Enterprise Linux 9.4", osPrettyName(rhel, ""))
	require.Equal(t, "Rocky Linux release 9.4 (Blue Onyx)", osPrettyName("", "Rocky Linux release 9.4 (Blue Onyx)\n"))
	require.Equal(t, "Linux", osPrettyName("", ""))
}

func TestSystemdVersion(t *testing.T) {
	t.Parallel()
	require.Equal(t, "259", systemdVersion("systemd 259 (259.5-0ubuntu3.4)\n+PAM +AUDIT\n"))
	require.Empty(t, systemdVersion(""))
}

func TestAppArmorStatus(t *testing.T) {
	t.Parallel()
	status, warning := apparmorStatus("N\n", "", false)
	require.Equal(t, "not enabled", status)
	require.Empty(t, warning)

	status, warning = apparmorStatus("Y\n", "/usr/bin/man (enforce)\n", true)
	require.Equal(t, "enabled, no Mattermost profile", status)
	require.Empty(t, warning)

	status, warning = apparmorStatus("Y\n", "mattermost (enforce)\n", true)
	require.Equal(t, "enforcing mattermost", status)
	require.NotEmpty(t, warning)

	status, warning = apparmorStatus("Y\n", "/opt/mattermost/bin/mattermost (complain)\n", true)
	require.Equal(t, "complain /opt/mattermost/bin/mattermost", status)
	require.Empty(t, warning)
}

func TestSELinuxStatus(t *testing.T) {
	t.Parallel()
	status, warning := selinuxStatus("", true, "", "")
	require.Equal(t, "disabled", status)
	require.Empty(t, warning)

	status, warning = selinuxStatus("1\n", false, "system_u:object_r:bin_t:s0", "")
	require.Equal(t, "enforcing, binary bin_t", status)
	require.Empty(t, warning)

	status, warning = selinuxStatus("1\n", false, "system_u:object_r:mattermost_t:s0", "")
	require.Equal(t, "enforcing, binary mattermost_t", status)
	require.Contains(t, warning, "mattermost_t")

	status, warning = selinuxStatus("1\n", false, "system_u:object_r:usr_t:s0", "/srv/mattermost/bin/mattermost")
	require.Equal(t, "enforcing, binary usr_t", status)
	require.Contains(t, warning, "semanage fcontext -a -t bin_t '/srv/mattermost/bin(/.*)?'")
	require.NotContains(t, warning, "must be allowed")

	status, warning = selinuxStatus("0\n", false, "system_u:object_r:mattermost_t:s0", "")
	require.Equal(t, "permissive, binary mattermost_t", status)
	require.Empty(t, warning)
}

func TestFapolicydStatus(t *testing.T) {
	t.Parallel()
	status, warning := fapolicydStatus(false, false, "")
	require.Equal(t, "not installed", status)
	require.Empty(t, warning)

	status, warning = fapolicydStatus(true, false, "")
	require.Equal(t, "installed, not running", status)
	require.Empty(t, warning)

	status, warning = fapolicydStatus(true, true, "/srv/mattermost/bin/mattermost")
	require.Equal(t, "running", status)
	require.Contains(t, warning, "/srv/mattermost/bin/mattermost")
	require.Contains(t, warning, "/var/lib/mattermost")
}

func TestClassifyPostgres(t *testing.T) {
	t.Parallel()
	stock := "PostgreSQL 16.4 on x86_64-pc-linux-gnu, compiled by gcc"
	require.Equal(t, "PostgreSQL", classifyPostgres(stock, postgresVendor{}))
	require.Equal(t, "Amazon Aurora", classifyPostgres(stock, postgresVendor{aurora: true, rds: true}))
	require.Equal(t, "Amazon RDS", classifyPostgres(stock, postgresVendor{rds: true}))
	require.Equal(t, "Google AlloyDB", classifyPostgres(stock, postgresVendor{alloydb: true, cloudsql: true}))
	require.Equal(t, "Google Cloud SQL", classifyPostgres(stock, postgresVendor{cloudsql: true}))
	require.Equal(t, "Azure Database for PostgreSQL", classifyPostgres(stock, postgresVendor{azure: true}))
	require.Equal(t, "Citus", classifyPostgres(stock, postgresVendor{citus: true}))
	require.Equal(t, "EDB Postgres Advanced Server", classifyPostgres("EnterpriseDB 16.4", postgresVendor{rds: true}))
	require.Equal(t, "16.4", formatPostgresVersion(160004))
	require.Equal(t, "16.10", formatPostgresVersion(160010))
	require.Equal(t, "9.6.24", formatPostgresVersion(90624))
}

func TestFormatInfoBox(t *testing.T) {
	t.Parallel()
	box := formatInfoBox("System information", [][2]string{
		{"Mattermost", "12.1.0"},
		{"OS", "Ubuntu 26.04.1 LTS"},
		{"AppArmor", "enabled, no Mattermost profile"},
	})
	lines := strings.Split(strings.TrimRight(box, "\n"), "\n")
	require.GreaterOrEqual(t, len(lines), 3)
	width := len(lines[0])
	for _, line := range lines {
		require.Equal(t, width, len(line), line)
	}
	require.Contains(t, box, "System information")
	require.Contains(t, box, "Ubuntu 26.04.1 LTS")
	require.LessOrEqual(t, width, 78)
}

func TestSetupBanner(t *testing.T) {
	t.Parallel()
	for line := range strings.SplitSeq(strings.TrimRight(setupBanner, "\n"), "\n") {
		require.LessOrEqual(t, len(line), 78, line)
	}
	var buf bytes.Buffer
	(setupEnv{out: &buf, errOut: &buf, terminal: true}).printBanner()
	text := buf.String()
	require.Contains(t, text, setupBanner)
	require.Contains(t, text, "System information")
	require.Contains(t, text, model.CurrentVersion)
	if runtime.GOOS == "linux" {
		require.Contains(t, text, "AppArmor")
		require.Contains(t, text, "SELinux")
	}

	buf.Reset()
	(setupEnv{out: &buf, errOut: &buf}).printBanner()
	require.NotContains(t, buf.String(), setupBanner)
	require.Contains(t, buf.String(), "Mattermost "+model.CurrentVersion+" setup\n")
}

func TestOutputMarkers(t *testing.T) {
	t.Parallel()
	var out, errOut bytes.Buffer
	plain := setupEnv{out: &out, errOut: &errOut}
	plain.note("done")
	plain.warnf("careful")
	require.Equal(t, "[+] done\n", out.String())
	require.Equal(t, "[!] careful\n", errOut.String())
}

func TestUnencryptedDatabaseWarning(t *testing.T) {
	t.Parallel()
	for raw, warns := range map[string]bool{
		"postgres://mmuser@db.example.com/mattermost?sslmode=disable":            true,
		"postgres://mmuser@10.0.0.5/mattermost?sslmode=prefer":                   true,
		"postgres://mmuser@db.example.com/mattermost?sslmode=require":            false,
		"postgres://mmuser@db.example.com/mattermost":                            false,
		"postgres://mmuser@localhost/mattermost?sslmode=disable":                 false,
		"postgres://mmuser@127.0.0.1:5432/mattermost?sslmode=disable":            false,
		"postgres://mmuser@[::1]/mattermost?sslmode=disable":                     false,
		"postgres://mmuser@/mattermost?host=/var/run/postgresql&sslmode=disable": false,
	} {
		require.Equal(t, warns, unencryptedDatabaseWarning(raw) != "", raw)
	}
	require.NotContains(t, unencryptedDatabaseWarning("postgres://mmuser:secret@db.example.com/mm?sslmode=disable"), "secret")
}

func TestSiteURLSubpathWarning(t *testing.T) {
	t.Parallel()
	warning := siteURLSubpathWarning("https://example.com/mattermost/", "/opt/mattermost")
	require.Contains(t, warning, "mmctl config subpath --assets-dir /opt/mattermost/client --path /mattermost`")
	require.Empty(t, siteURLSubpathWarning("https://example.com/", "/opt/mattermost"))
	require.Empty(t, siteURLSubpathWarning("", "/opt/mattermost"))
}

func TestShippedUnitMatchesFile(t *testing.T) {
	t.Parallel()
	_, source, _, ok := runtime.Caller(0)
	require.True(t, ok)
	data, err := os.ReadFile(filepath.Join(filepath.Dir(source), "..", "..", "..", "..", "build", "mattermost.service"))
	require.NoError(t, err)
	require.Equal(t, shippedMattermostUnit, string(data))
}

func TestWriteEnvFileMode(t *testing.T) {
	t.Parallel()
	path := filepath.Join(t.TempDir(), "mattermost.env")
	dsn := "postgres://mmuser:secret@db/mattermost"
	require.NoError(t, writeEnvFile(path, dsn, dsn, "", false))
	info, err := os.Stat(path)
	require.NoError(t, err)
	require.Equal(t, os.FileMode(0600), info.Mode().Perm())
	first, err := os.ReadFile(path)
	require.NoError(t, err)

	require.NoError(t, writeEnvFile(path, dsn, dsn, "", false))
	again, err := os.ReadFile(path)
	require.NoError(t, err)
	require.Equal(t, string(first), string(again))
}

func TestReplaceFileRefusesSymlink(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	target := filepath.Join(dir, "missing")
	path := filepath.Join(dir, "config.json")
	require.NoError(t, os.Symlink(target, path))

	err := replaceFile(path, ".config.json.*", func(tmp *os.File) error {
		_, writeErr := tmp.WriteString("{}")
		return writeErr
	}, 0, 0)
	require.Error(t, err)
	require.Contains(t, err.Error(), "is not a regular file")
	_, err = os.Lstat(target)
	require.True(t, os.IsNotExist(err))
}

func TestReplaceFileAppliesModeAfterWriterReplacesTemp(t *testing.T) {
	t.Parallel()
	path := filepath.Join(t.TempDir(), "config.json")
	err := replaceFile(path, ".config.json.*", func(tmp *os.File) error {
		replacement := tmp.Name() + ".new"
		if writeErr := os.WriteFile(replacement, []byte("{}"), 0644); writeErr != nil {
			return writeErr
		}
		if chmodErr := os.Chmod(replacement, 0644); chmodErr != nil {
			return chmodErr
		}
		return os.Rename(replacement, tmp.Name())
	}, os.Getuid(), os.Getgid())
	require.NoError(t, err)
	info, err := os.Stat(path)
	require.NoError(t, err)
	require.Equal(t, os.FileMode(0600), info.Mode().Perm())
}

func TestEnsureRuntimeDirsRejectsUnwritable(t *testing.T) {
	if os.Geteuid() == 0 {
		t.Skip("root can write a directory mode 0555")
	}
	uid, gid := currentIDs(t)
	root := t.TempDir()
	dir := filepath.Join(root, "data")
	require.NoError(t, os.Mkdir(dir, 0555))
	err := ensureRuntimeDirs([]string{dir}, []string{root}, uid, gid)
	require.Error(t, err)
	require.Contains(t, err.Error(), "chown mattermost:mattermost")
}

func TestEnsureRuntimeDirsCreatesMissing(t *testing.T) {
	uid, gid := currentIDs(t)
	root := t.TempDir()
	err := ensureRuntimeDirs(runtimeDirs(root, nil), []string{root}, uid, gid)
	require.NoError(t, err)
	for _, dir := range []string{"data", "logs", "plugins", filepath.Join("client", "plugins")} {
		info, statErr := os.Stat(filepath.Join(root, dir))
		require.NoError(t, statErr)
		require.True(t, info.IsDir())
	}
}

func TestEnsureRuntimeDirsRefusesOutsideRoots(t *testing.T) {
	uid, gid := currentIDs(t)
	base := t.TempDir()
	root := filepath.Join(base, "mattermost")
	outside := filepath.Join(base, "etc")
	require.NoError(t, os.Mkdir(root, 0755))
	require.NoError(t, os.Mkdir(outside, 0755))
	require.NoError(t, os.Symlink(outside, filepath.Join(root, "link")))

	for _, dir := range []string{filepath.Join(outside, "cron.d"), filepath.Join(root, "link", "cron.d")} {
		err := ensureRuntimeDirs([]string{dir}, []string{root}, uid, gid)
		require.Error(t, err)
		require.Contains(t, err.Error(), "Setup only creates directories under")
	}
	_, err := os.Stat(filepath.Join(outside, "cron.d"))
	require.True(t, os.IsNotExist(err))
}

func TestBindAndClose(t *testing.T) {
	require.NoError(t, bindAndClose("tcp", "127.0.0.1:0"))
	require.NoError(t, bindAndClose("udp", "127.0.0.1:0"))
}

func TestEffectiveMMConfig(t *testing.T) {
	root := t.TempDir()
	unit := filepath.Join(root, "mattermost.service")
	other := filepath.Join(root, "mattermost.environment")
	setupFile := filepath.Join(root, "mattermost.env")
	require.NoError(t, os.WriteFile(other, []byte("MM_CONFIG=postgres://old\n"), 0600))
	require.NoError(t, os.WriteFile(setupFile, []byte("MM_CONFIG=postgres://new\n"), 0600))
	require.NoError(t, os.WriteFile(unit, []byte("[Service]\nEnvironmentFile="+other+"\n"), 0644))

	src, err := effectiveMMConfig(unit, nil)
	require.NoError(t, err)
	require.Equal(t, other, src.source)
	require.Equal(t, "postgres://old", src.value)

	dropIn := filepath.Join(root, "10-mattermost-setup.conf")
	require.NoError(t, os.WriteFile(dropIn, []byte("[Service]\nEnvironmentFile="+setupFile+"\n"), 0644))
	src, err = effectiveMMConfig(unit, []string{dropIn})
	require.NoError(t, err)
	require.Equal(t, setupFile, src.source)
	require.Equal(t, "postgres://new", src.value)

	quoted := filepath.Join(root, "quoted.service")
	require.NoError(t, os.WriteFile(quoted, []byte("[Service]\nEnvironment=\"MM_CONFIG=postgres://quoted/db\"\n"), 0644))
	src, err = effectiveMMConfig(quoted, nil)
	require.NoError(t, err)
	require.Equal(t, "postgres://quoted/db", src.value)

	reset := filepath.Join(root, "reset.conf")
	require.NoError(t, os.WriteFile(reset, []byte("[Service]\nEnvironment=\n"), 0644))
	src, err = effectiveMMConfig(quoted, []string{reset})
	require.NoError(t, err)
	require.False(t, src.found)

	inline := filepath.Join(root, "20-inline.conf")
	require.NoError(t, os.WriteFile(inline, []byte("[Service]\nEnvironment=MM_CONFIG=postgres://inline\n"), 0644))
	src, err = effectiveMMConfig(unit, []string{dropIn, inline})
	require.NoError(t, err)
	require.Equal(t, setupFile, src.source, "an env file wins over a later Environment= line")
}

func TestUnitStartConflict(t *testing.T) {
	root := t.TempDir()
	envFile := filepath.Join(root, "custom.env")
	missing := filepath.Join(root, "mattermost.env")
	writeUnit := func(service string) string {
		unit := filepath.Join(t.TempDir(), "mattermost.service")
		require.NoError(t, os.WriteFile(unit, []byte("[Service]\n"+service), 0644))
		return unit
	}

	unit := writeUnit("EnvironmentFile=" + missing + "\nExecStart=/opt/mattermost/bin/mattermost\n")
	err := unitStartConflict(unit, nil, envFile)
	require.Error(t, err)
	require.Contains(t, err.Error(), "--env-file "+missing)
	require.NoError(t, unitStartConflict(unit, nil, missing))

	optional := writeUnit("EnvironmentFile=-" + missing + "\n")
	require.NoError(t, unitStartConflict(optional, nil, envFile))

	confDir := filepath.Join(root, "conf.d")
	require.NoError(t, os.Mkdir(confDir, 0755))
	pattern := writeUnit("EnvironmentFile=" + filepath.Join(confDir, "*.env") + "\n")
	err = unitStartConflict(pattern, nil, envFile)
	require.Error(t, err)
	require.Contains(t, err.Error(), "a file matching")
	require.NoError(t, os.WriteFile(filepath.Join(confDir, "host.env"), []byte("MM_LOGSETTINGS_CONSOLELEVEL=INFO\n"), 0600))
	require.NoError(t, unitStartConflict(pattern, nil, envFile))

	for _, execStart := range []string{
		"/opt/mattermost/bin/mattermost -c /etc/config.json",
		"/opt/mattermost/bin/mattermost --config=postgres://mmuser:secret@db/mm",
		`/opt/mattermost/bin/mattermost "--config=/etc/mattermost/legacy.json"`,
	} {
		err = unitStartConflict(writeUnit("ExecStart="+execStart+"\n"), nil, envFile)
		require.Error(t, err, execStart)
		require.Contains(t, err.Error(), "overrides MM_CONFIG")
		require.NotContains(t, err.Error(), "secret")
	}
}

func TestEffectiveMMConfigExpandsEnvFilePattern(t *testing.T) {
	root := t.TempDir()
	envFile := filepath.Join(root, "10-mattermost.env")
	require.NoError(t, os.WriteFile(envFile, []byte("MM_CONFIG=postgres://db\n"), 0600))
	unit := filepath.Join(root, "mattermost.service")
	require.NoError(t, os.WriteFile(unit, []byte("[Service]\nEnvironmentFile="+filepath.Join(root, "*.env")+"\n"), 0644))

	src, err := effectiveMMConfig(unit, nil)
	require.NoError(t, err)
	require.Equal(t, envFile, src.source)
}

func TestHostPortsPreferEnvFile(t *testing.T) {
	t.Parallel()
	cfg := &model.Config{}
	cfg.SetDefaults()
	envFile := filepath.Join(t.TempDir(), "mattermost.env")

	listen, gossip, err := hostPorts(cfg, envFile)
	require.NoError(t, err)
	require.Equal(t, *cfg.ServiceSettings.ListenAddress, listen)
	require.Equal(t, *cfg.ClusterSettings.GossipPort, gossip)

	require.NoError(t, os.WriteFile(envFile, []byte("MM_SERVICESETTINGS_LISTENADDRESS=:9065\nMM_CLUSTERSETTINGS_GOSSIPPORT=9074\n"), 0600))
	listen, gossip, err = hostPorts(cfg, envFile)
	require.NoError(t, err)
	require.Equal(t, ":9065", listen)
	require.Equal(t, 9074, gossip)

	require.NoError(t, os.WriteFile(envFile, []byte("MM_CLUSTERSETTINGS_GOSSIPPORT=gossip\n"), 0600))
	_, _, err = hostPorts(cfg, envFile)
	require.Error(t, err)
}

func TestPreflightRefusesRelativeEnvFile(t *testing.T) {
	env, opts, _, _ := newTestSetup(t)
	opts.EnvFile = "mattermost.env"
	err := env.preflight(&opts)
	require.Error(t, err)
	require.Contains(t, err.Error(), "absolute path")
}

type setupCalls struct {
	order   []string
	migrate string
	probe   bool
	file    bool
	binds   []string
	peers   int
}

func currentIDs(t *testing.T) (int, int) {
	t.Helper()
	account, err := user.Current()
	require.NoError(t, err)
	uid, err := strconv.Atoi(account.Uid)
	require.NoError(t, err)
	gid, err := strconv.Atoi(account.Gid)
	require.NoError(t, err)
	return uid, gid
}

func newTestSetup(t *testing.T) (setupEnv, Options, *bytes.Buffer, *setupCalls) {
	t.Helper()
	buf := &bytes.Buffer{}
	calls := &setupCalls{}
	root := t.TempDir()
	sys := t.TempDir()
	uid, gid := currentIDs(t)
	state := filepath.Join(root, "state")
	fileConfig := filepath.Join(sys, "etc/mattermost/config.json")
	env := setupEnv{
		out:         buf,
		errOut:      buf,
		in:          bufio.NewReader(strings.NewReader("")),
		tty:         false,
		geteuid:     func() int { return 0 },
		installRoot: root,
		fileConfig:  fileConfig,
		state: statePaths{
			data:          filepath.Join(state, "data"),
			logs:          filepath.Join(state, "logs"),
			plugins:       filepath.Join(state, "plugins"),
			clientPlugins: filepath.Join(state, "client", "plugins"),
		},
		paths: systemdPaths{
			etcUnit:   filepath.Join(sys, "etc/systemd/system/mattermost.service"),
			dropInDir: filepath.Join(sys, "etc/systemd/system/mattermost.service.d"),
		},
		serviceActive: func() bool { return false },
		lookupUser: func(name string) (int, int, error) {
			if name != mattermostUser {
				return 0, 0, errors.New("missing user")
			}
			return uid, gid, nil
		},
		createUser: func(string, int) error {
			return errors.New("createUser should not be called")
		},
		dial: func(string) error { return nil },
		inspect: func(_ string, probe bool) (dbInspection, error) {
			calls.order = append(calls.order, "inspect")
			calls.probe = probe
			return dbInspection{version: 160000, encoding: "UTF8", hasMigrations: false, probedCreate: true}, nil
		},
		readActiveConfig: func(string) (*model.Config, bool, error) {
			calls.order = append(calls.order, "read")
			return nil, false, nil
		},
		listPeers: func(string, string, int64) ([]clusterPeer, error) {
			calls.peers++
			return nil, nil
		},
		seedDatabase: func(_, migrateFrom, _ string, _ bool) error {
			calls.order = append(calls.order, "seed")
			calls.migrate = migrateFrom
			return nil
		},
		initSchema: func(string) error {
			calls.order = append(calls.order, "schema")
			return nil
		},
		readFileConfig: readConfigFile,
		writeFileConfig: func(path, _, _ string, _, _ int, _ *model.Config) error {
			calls.file = true
			require.Equal(t, fileConfig, path)
			return nil
		},
		daemonReload:    func() error { return nil },
		binaryMigration: func() (int, error) { return 234, nil },
		hostname:        func() (string, error) { return "setup-host", nil },
		goos:            "linux",
		bind: func(network, address string) error {
			calls.binds = append(calls.binds, network+" "+address)
			return nil
		},
		now: func() time.Time { return time.Unix(1_700_000_000, 0).UTC() },
	}
	opts := Options{
		DatabaseURL:    "postgres://mmuser:secret@db.example.com:5432/mattermost?sslmode=disable",
		ConfigStore:    ConfigStoreDatabase,
		ConfigStoreSet: true,
		SiteURL:        "https://mattermost.example.com",
		SiteURLSet:     true,
		EnvFile:        filepath.Join(t.TempDir(), "mattermost.env"),
	}
	return env, opts, buf, calls
}

func TestPromptRetriesUnreachableURL(t *testing.T) {
	env, opts, out, _ := newTestSetup(t)
	env.tty = true
	opts.DatabaseURL = ""
	env.in = bufio.NewReader(strings.NewReader("postgres://mmuser:secret@typo/mattermost\npostgres://mmuser@db/mattermost?password=secret&sslmode=disable\n"))
	var pinged int
	env.ping = func(dsn string) error {
		pinged++
		if strings.Contains(dsn, "typo") {
			return errors.New("database is not reachable")
		}
		return nil
	}
	dsn, err := env.obtainValidDatabaseURL(opts)
	require.NoError(t, err)
	require.Equal(t, "postgres://mmuser@db/mattermost?password=secret&sslmode=disable", dsn)
	require.Equal(t, 2, pinged)
	require.Contains(t, out.String(), "Enter the URL again")
	require.Contains(t, out.String(), "Using postgres://mmuser:****@typo/mattermost")
	require.Contains(t, out.String(), "Using postgres://mmuser@db/mattermost?password=****&sslmode=disable")
	require.NotContains(t, out.String(), "secret")
}

func TestUnreachableErrorSSLHint(t *testing.T) {
	t.Parallel()
	err := unreachableError(errors.New("pq: SSL is not enabled on the server"), "postgres://mmuser:secret@localhost/mattermost")
	require.Contains(t, err.Error(), "add ?sslmode=disable")
	err = unreachableError(errors.New("dial tcp: connection refused"), "postgres://mmuser:secret@localhost/mattermost")
	require.NotContains(t, err.Error(), "sslmode")
}

func TestRedactDSNHidesPasswords(t *testing.T) {
	t.Parallel()
	for _, dsn := range []string{
		"postgres://mmuser:secret@db/mattermost",
		"postgres://mmuser@db/mattermost?password=secret&sslmode=disable",
	} {
		msg := redactDSN(errors.New("pq: auth failed with secret"), dsn)
		require.NotContains(t, msg, "secret", dsn)
		require.Contains(t, msg, "****", dsn)
	}
}

func TestRunSetupMaskedStopsBeforeWrites(t *testing.T) {
	env, opts, _, calls := newTestSetup(t)
	env.loadState = func() (string, error) { return "masked", nil }
	err := runSetup(opts, env)
	require.ErrorContains(t, err, "masked")
	require.NotContains(t, calls.order, "seed")
	for _, path := range []string{env.state.data, opts.EnvFile} {
		_, statErr := os.Stat(path)
		require.True(t, os.IsNotExist(statErr), path)
	}
}

func TestSetupPrintsSectionsInOrder(t *testing.T) {
	env, opts, out, _ := newTestSetup(t)
	require.NoError(t, runSetup(opts, env))
	text := out.String()
	last := -1
	for _, title := range []string{"Database", "Configuration", "Network", "Install", "Next steps"} {
		at := strings.Index(text, "\n== "+title+" ==\n")
		require.Greater(t, at, last, title)
		last = at
	}
}

func TestSetupDatabaseURLFile(t *testing.T) {
	env, opts, _, calls := newTestSetup(t)
	path := filepath.Join(t.TempDir(), "database.url")
	require.NoError(t, os.WriteFile(path, []byte(opts.DatabaseURL+"\n"), 0600))
	opts.DatabaseURL = ""
	opts.DatabaseURLFile = path
	require.NoError(t, runSetup(opts, env))
	require.Contains(t, calls.order, "seed")

	env, opts, _, _ = newTestSetup(t)
	opts.DatabaseURLFile = path
	err := runSetup(opts, env)
	require.Error(t, err)
	require.Contains(t, err.Error(), "only one")
}

func TestSetupRejectsEnvChangeBeforeSeed(t *testing.T) {
	env, opts, _, calls := newTestSetup(t)
	require.NoError(t, os.WriteFile(opts.EnvFile, []byte("MM_CONFIG="+systemdQuote("postgres://other/db")+"\n"), 0600))
	err := runSetup(opts, env)
	require.Error(t, err)
	require.Contains(t, err.Error(), "--force")
	require.NotContains(t, calls.order, "seed")
	require.NotContains(t, calls.order, "schema")
}

func TestSetupFileStoreKeepsImportedConfig(t *testing.T) {
	env, opts, _, _ := newTestSetup(t)
	opts.ConfigStore = configStoreFile
	src := filepath.Join(t.TempDir(), "old.json")
	original := &model.Config{}
	original.ServiceSettings.EnableDeveloper = model.NewPointer(true)
	require.NoError(t, os.WriteFile(src, model.ToJSON(original), 0600))
	opts.MigrateFrom = src
	var got *model.Config
	env.writeFileConfig = func(_, _, _ string, _, _ int, imported *model.Config) error {
		got = imported
		return nil
	}
	require.NoError(t, runSetup(opts, env))
	require.NotNil(t, got)
	require.NotNil(t, got.ServiceSettings.EnableDeveloper)
	require.True(t, *got.ServiceSettings.EnableDeveloper)
}

func TestWriteFileConfigAppliesImport(t *testing.T) {
	imported := &model.Config{}
	imported.SetDefaults()
	imported.TeamSettings.SiteName = model.NewPointer("Imported Site")
	root := t.TempDir()
	path := filepath.Join(root, "config.json")
	paths := statePaths{
		data:          filepath.Join(root, "data"),
		logs:          filepath.Join(root, "logs"),
		plugins:       filepath.Join(root, "plugins"),
		clientPlugins: filepath.Join(root, "client", "plugins"),
	}
	dsn := "postgres://mmuser:secret@db.example.com/mattermost?sslmode=disable"
	require.NoError(t, writeFileConfig(path, dsn, "https://mattermost.example.com", os.Getuid(), os.Getgid(), paths, imported))
	saved, err := readConfigFile(path)
	require.NoError(t, err)
	require.Equal(t, "Imported Site", *saved.TeamSettings.SiteName)
	require.Equal(t, dsn, *saved.SqlSettings.DataSource)
	require.Equal(t, filepath.Clean(paths.data), filepath.Clean(*saved.FileSettings.Directory))
	info, err := os.Stat(path)
	require.NoError(t, err)
	require.Equal(t, os.FileMode(0600), info.Mode().Perm())
}

func TestSetupNonInteractiveMissingURL(t *testing.T) {
	env, opts, _, calls := newTestSetup(t)
	opts.DatabaseURL = ""
	opts.NonInteractive = true
	err := runSetup(opts, env)
	require.Error(t, err)
	require.Empty(t, calls.order)
	_, statErr := os.Stat(opts.EnvFile)
	require.True(t, os.IsNotExist(statErr))
}

func TestSetupRejectsAmbientMMOverrides(t *testing.T) {
	env, opts, _, calls := newTestSetup(t)
	env.environ = []string{"MM_SERVICESETTINGS_SITEURL=https://wrong.example.com"}
	err := runSetup(opts, env)
	require.Error(t, err)
	require.Contains(t, err.Error(), "MM_SERVICESETTINGS_SITEURL")
	require.Empty(t, calls.order)
}

func TestSetupRejectsForeignMMConfig(t *testing.T) {
	env, opts, _, calls := newTestSetup(t)
	other := filepath.Join(t.TempDir(), "mattermost.environment")
	require.NoError(t, os.WriteFile(other, []byte("MM_CONFIG=postgres://other/mattermost\n"), 0600))
	require.NoError(t, os.MkdirAll(filepath.Dir(env.paths.etcUnit), 0755))
	require.NoError(t, os.WriteFile(env.paths.etcUnit, []byte("[Service]\nEnvironmentFile="+other+"\n"), 0644))

	err := runSetup(opts, env)
	require.Error(t, err)
	require.Contains(t, err.Error(), other)
	require.Empty(t, calls.order)
}

func TestSetupNewInstallDoesNotImportShippedConfig(t *testing.T) {
	env, opts, out, calls := newTestSetup(t)
	require.NoError(t, os.MkdirAll(filepath.Join(env.installRoot, "config"), 0755))
	require.NoError(t, os.WriteFile(filepath.Join(env.installRoot, "config", "config.json"), []byte("{}\n"), 0600))

	require.NoError(t, runSetup(opts, env))
	require.Equal(t, []string{"inspect", "read", "seed", "schema"}, calls.order)
	require.True(t, calls.probe)
	require.Empty(t, calls.migrate)
	require.False(t, calls.file)

	data, err := os.ReadFile(opts.EnvFile)
	require.NoError(t, err)
	require.Contains(t, string(data), "MM_CONFIG="+systemdQuote(opts.DatabaseURL)+"\n")
	require.Contains(t, string(data), "MM_SQLSETTINGS_DATASOURCE="+systemdQuote(opts.DatabaseURL)+"\n")
	require.Contains(t, string(data), "MM_LOG_PATH="+systemdQuote(env.state.logs)+"\n")
	info, err := os.Stat(opts.EnvFile)
	require.NoError(t, err)
	require.Equal(t, os.FileMode(0600), info.Mode().Perm())

	unit, err := os.ReadFile(env.paths.etcUnit)
	require.NoError(t, err)
	require.Contains(t, string(unit), "EnvironmentFile="+opts.EnvFile)
	require.Contains(t, string(unit), "ExecStart="+filepath.Join(env.installRoot, "bin", "mattermost"))

	text := out.String()
	require.Contains(t, text, "Initializing the database schema. This can take several minutes.")
	require.Contains(t, text, "[+] "+newInstallationLine)
	require.Contains(t, text, "[+] Can create a table in the current schema.")
	require.Contains(t, text, "System information")
	require.Contains(t, text, model.CurrentVersion)
	require.Contains(t, text, "Variant")
	require.Contains(t, text, "Open https://mattermost.example.com and create the first system admin account.")
	require.Contains(t, text, "systemctl enable --now mattermost")
	require.Contains(t, text, "will not be read")
	require.Contains(t, text, "File storage: "+env.state.data)
	require.Contains(t, text, "Mattermost was not started.")
	infoData, err := os.Stat(env.state.data)
	require.NoError(t, err)
	require.True(t, infoData.IsDir())
}

func TestSetupFileStoreOmitsDataSourceOverride(t *testing.T) {
	env, opts, _, calls := newTestSetup(t)
	opts.ConfigStore = configStoreFile
	require.NoError(t, runSetup(opts, env))
	require.True(t, calls.file)
	require.NotContains(t, calls.order, "seed")
	require.Contains(t, calls.order, "schema")
	data, err := os.ReadFile(opts.EnvFile)
	require.NoError(t, err)
	require.Equal(t, "MM_CONFIG="+systemdQuote(env.fileConfig)+"\nMM_LOG_PATH="+systemdQuote(env.state.logs)+"\n", string(data))
}

func TestSetupFileStoreKeepsExistingConfigWithoutForce(t *testing.T) {
	env, opts, _, calls := newTestSetup(t)
	opts.ConfigStore = configStoreFile
	require.NoError(t, os.MkdirAll(filepath.Dir(env.fileConfig), 0755))
	require.NoError(t, os.WriteFile(env.fileConfig, []byte("{}\n"), 0600))

	err := runSetup(opts, env)
	require.Error(t, err)
	require.Contains(t, err.Error(), "--force")
	require.False(t, calls.file)

	opts.Force = true
	require.NoError(t, runSetup(opts, env))
	require.True(t, calls.file)
}

func TestSetupExistingJoinSkipsSeedAndSiteURL(t *testing.T) {
	env, opts, out, calls := newTestSetup(t)
	cfg := &model.Config{}
	cfg.SetDefaults()
	cfg.SqlSettings.DataSource = model.NewPointer(opts.DatabaseURL)
	env.inspect = func(string, bool) (dbInspection, error) {
		calls.order = append(calls.order, "inspect")
		return dbInspection{version: 160000, encoding: "UTF8", hasMigrations: true, schemaVersion: 234}, nil
	}
	env.readActiveConfig = func(string) (*model.Config, bool, error) {
		calls.order = append(calls.order, "read")
		return cfg, true, nil
	}
	env.serviceActive = func() bool { return true }
	require.NoError(t, os.MkdirAll(filepath.Dir(env.paths.etcUnit), 0755))
	require.NoError(t, os.WriteFile(env.paths.etcUnit, []byte("[Service]\nExecStart=/opt/mattermost/bin/mattermost\n"), 0644))

	require.NoError(t, runSetup(opts, env))
	require.Equal(t, []string{"inspect", "read"}, calls.order)
	require.Empty(t, calls.binds)
	text := out.String()
	require.Contains(t, text, "[+] "+existingInstallLine)
	require.NotContains(t, text, "Can create a table")
	require.Contains(t, text, "Ignoring --site-url")
	require.Contains(t, text, "Clustering is disabled")
	dropIn, err := os.ReadFile(filepath.Join(env.paths.dropInDir, setupDropInName))
	require.NoError(t, err)
	require.Contains(t, string(dropIn), "EnvironmentFile="+opts.EnvFile)
}

func TestSetupClusterDialFailureWarnsAndContinues(t *testing.T) {
	env, opts, out, calls := newTestSetup(t)
	cfg := &model.Config{}
	cfg.SetDefaults()
	cfg.SqlSettings.DataSource = model.NewPointer(opts.DatabaseURL)
	cfg.ClusterSettings.Enable = model.NewPointer(true)
	cfg.ClusterSettings.ClusterName = model.NewPointer("production")
	env.inspect = func(string, bool) (dbInspection, error) {
		return dbInspection{version: 160000, encoding: "UTF8", hasMigrations: true, schemaVersion: 234}, nil
	}
	env.readActiveConfig = func(string) (*model.Config, bool, error) {
		return cfg, true, nil
	}
	env.listPeers = func(_, cluster string, _ int64) ([]clusterPeer, error) {
		require.Equal(t, "production", cluster)
		calls.peers++
		return []clusterPeer{{Hostname: "peer.example.com", GossipPort: 8074}}, nil
	}
	env.dial = func(string) error { return errors.New("connection refused") }

	require.NoError(t, runSetup(opts, env))
	require.Contains(t, out.String(), "peer.example.com")
	require.Contains(t, out.String(), "This host will join the cluster.")
	require.Equal(t, 1, calls.peers)
	_, statErr := os.Stat(opts.EnvFile)
	require.NoError(t, statErr)
	require.NotContains(t, calls.order, "seed")
}

func TestSetupSkipsDialToThisHost(t *testing.T) {
	env, opts, out, _ := newTestSetup(t)
	cfg := &model.Config{}
	cfg.SetDefaults()
	cfg.SqlSettings.DataSource = model.NewPointer(opts.DatabaseURL)
	cfg.ClusterSettings.Enable = model.NewPointer(true)
	env.inspect = func(string, bool) (dbInspection, error) {
		return dbInspection{version: 160000, encoding: "UTF8", hasMigrations: true, schemaVersion: 234}, nil
	}
	env.readActiveConfig = func(string) (*model.Config, bool, error) {
		return cfg, true, nil
	}
	env.hostname = func() (string, error) { return "setup-host", nil }
	env.listPeers = func(string, string, int64) ([]clusterPeer, error) {
		return []clusterPeer{{Hostname: "setup-host", GossipPort: 8074}}, nil
	}
	dialed := 0
	env.dial = func(string) error {
		dialed++
		return errors.New("connection refused")
	}
	require.NoError(t, runSetup(opts, env))
	require.Equal(t, 0, dialed)
	require.Contains(t, out.String(), "30 minutes")
}

func TestSetupSchemaNewerThanBinary(t *testing.T) {
	env, opts, _, _ := newTestSetup(t)
	cfg := &model.Config{}
	cfg.SetDefaults()
	cfg.SqlSettings.DataSource = model.NewPointer(opts.DatabaseURL)
	env.inspect = func(string, bool) (dbInspection, error) {
		return dbInspection{version: 160000, encoding: "UTF8", hasMigrations: true, schemaVersion: 999}, nil
	}
	env.readActiveConfig = func(string) (*model.Config, bool, error) {
		return cfg, true, nil
	}
	err := runSetup(opts, env)
	require.Error(t, err)
	require.Contains(t, err.Error(), "newer")
	_, statErr := os.Stat(opts.EnvFile)
	require.True(t, os.IsNotExist(statErr))
}

func TestSetupLeavesDifferentStoredDataSource(t *testing.T) {
	env, opts, out, _ := newTestSetup(t)
	cfg := &model.Config{}
	cfg.SetDefaults()
	cfg.SqlSettings.DataSource = model.NewPointer("postgres://other:secret@elsewhere/mattermost")
	env.inspect = func(string, bool) (dbInspection, error) {
		return dbInspection{version: 160000, encoding: "UTF8", hasMigrations: true, schemaVersion: 234}, nil
	}
	env.readActiveConfig = func(string) (*model.Config, bool, error) {
		return cfg, true, nil
	}
	require.NoError(t, runSetup(opts, env))
	require.Contains(t, out.String(), "left unchanged")
	_, statErr := os.Stat(opts.EnvFile)
	require.NoError(t, statErr)
}

func TestSetupForceReplacesEnvURL(t *testing.T) {
	env, opts, _, _ := newTestSetup(t)
	opts.Force = true
	previous := "postgres://mmuser:old@db.example.com/mattermost"
	require.NoError(t, os.WriteFile(opts.EnvFile, []byte("MM_CONFIG="+previous+"\n"), 0600))
	cfg := &model.Config{}
	cfg.SetDefaults()
	cfg.SqlSettings.DataSource = model.NewPointer(previous)
	env.inspect = func(string, bool) (dbInspection, error) {
		return dbInspection{version: 160000, encoding: "UTF8", hasMigrations: true, schemaVersion: 234}, nil
	}
	env.readActiveConfig = func(string) (*model.Config, bool, error) {
		return cfg, true, nil
	}
	require.NoError(t, runSetup(opts, env))
	data, err := os.ReadFile(opts.EnvFile)
	require.NoError(t, err)
	require.Contains(t, string(data), "MM_CONFIG="+systemdQuote(opts.DatabaseURL))
}

func TestSetupKeepsExistingFileConfig(t *testing.T) {
	env, opts, _, calls := newTestSetup(t)
	opts.ConfigStoreSet = false
	path := filepath.Join(env.installRoot, "config", "config.json")
	require.NoError(t, os.MkdirAll(filepath.Dir(path), 0755))
	cfg := &model.Config{}
	cfg.SqlSettings.DataSource = model.NewPointer(opts.DatabaseURL)
	require.NoError(t, os.WriteFile(path, model.ToJSON(cfg), 0600))
	env.inspect = func(string, bool) (dbInspection, error) {
		return dbInspection{version: 160000, encoding: "UTF8", hasMigrations: true, schemaVersion: 200}, nil
	}
	require.NoError(t, runSetup(opts, env))
	require.NotContains(t, calls.order, "seed")
	require.NotContains(t, calls.order, "schema")
	data, err := os.ReadFile(opts.EnvFile)
	require.NoError(t, err)
	require.Equal(t, "MM_CONFIG="+systemdQuote(path)+"\n", string(data))
}

func TestSetupRejectsSampleFileConfig(t *testing.T) {
	env, opts, _, calls := newTestSetup(t)
	opts.ConfigStoreSet = false
	path := filepath.Join(env.installRoot, "config", "config.json")
	require.NoError(t, os.MkdirAll(filepath.Dir(path), 0755))
	require.NoError(t, os.WriteFile(path, []byte("{}\n"), 0600))
	env.inspect = func(string, bool) (dbInspection, error) {
		return dbInspection{version: 160000, encoding: "UTF8", hasMigrations: true, schemaVersion: 200}, nil
	}
	err := runSetup(opts, env)
	require.Error(t, err)
	require.Contains(t, err.Error(), "--migrate-from")
	require.NotContains(t, calls.order, "seed")
	_, statErr := os.Stat(opts.EnvFile)
	require.True(t, os.IsNotExist(statErr))
}

func TestSetupDryRunWritesNothing(t *testing.T) {
	env, opts, out, calls := newTestSetup(t)
	opts.DryRun = true
	require.NoError(t, runSetup(opts, env))
	require.Equal(t, []string{"inspect", "read"}, calls.order)
	require.False(t, calls.probe, "a dry run must not create the probe table")
	_, err := os.Stat(opts.EnvFile)
	require.True(t, os.IsNotExist(err))
	require.Contains(t, out.String(), newInstallationLine)
	require.Contains(t, out.String(), "Dry run skipped the table check.")
	require.Contains(t, out.String(), "Listen address :8065 is free.")
	require.Contains(t, out.String(), "Dry run")
	require.NotContains(t, calls.order, "seed")
	require.NotEmpty(t, calls.binds)
}

func TestApplyNewInstallPaths(t *testing.T) {
	t.Parallel()
	paths := defaultStatePaths()
	cfg := &model.Config{}
	cfg.SetDefaults()
	applyNewInstallPaths(cfg, paths)
	require.Equal(t, paths.data, *cfg.FileSettings.Directory)
	require.Equal(t, paths.data, *cfg.FileSettings.ExportDirectory)
	require.Equal(t, paths.logs, *cfg.LogSettings.FileLocation)
	require.Equal(t, paths.plugins, *cfg.PluginSettings.Directory)
	require.Equal(t, paths.clientPlugins, *cfg.PluginSettings.ClientDirectory)

	custom := &model.Config{}
	custom.SetDefaults()
	custom.FileSettings.Directory = model.NewPointer("/srv/mattermost/data")
	custom.FileSettings.ExportDirectory = model.NewPointer("/srv/mattermost/export")
	applyNewInstallPaths(custom, paths)
	require.Equal(t, "/srv/mattermost/data", *custom.FileSettings.Directory)
	require.Equal(t, "/srv/mattermost/export", *custom.FileSettings.ExportDirectory)
	require.Equal(t, paths.logs, *custom.LogSettings.FileLocation)
}

func TestSetupCreatesMissingServiceUser(t *testing.T) {
	env, opts, out, _ := newTestSetup(t)
	looked := 0
	uid, gid := currentIDs(t)
	env.lookupUser = func(string) (int, int, error) {
		looked++
		if looked == 1 {
			return 0, 0, user.UnknownUserError(mattermostUser)
		}
		return uid, gid, nil
	}
	env.createUser = func(name string, uid int) error {
		require.Equal(t, mattermostUser, name)
		require.Equal(t, 500, uid)
		return nil
	}
	opts.UID = 500
	opts.UIDSet = true
	require.NoError(t, runSetup(opts, env))
	require.Contains(t, out.String(), "Created system user and group mattermost.")
}

func TestSetupNoCreateUser(t *testing.T) {
	env, opts, _, _ := newTestSetup(t)
	env.lookupUser = func(string) (int, int, error) {
		return 0, 0, user.UnknownUserError(mattermostUser)
	}
	opts.NoCreateUser = true
	err := runSetup(opts, env)
	require.Error(t, err)
	require.Contains(t, err.Error(), "--no-create-user")
	_, statErr := os.Stat(opts.EnvFile)
	require.True(t, os.IsNotExist(statErr))
}

func TestSetupDeclinesUserCreation(t *testing.T) {
	env, opts, _, _ := newTestSetup(t)
	env.tty = true
	env.in = bufio.NewReader(strings.NewReader("n\n"))
	env.lookupUser = func(string) (int, int, error) {
		return 0, 0, user.UnknownUserError(mattermostUser)
	}
	err := runSetup(opts, env)
	require.Error(t, err)
	require.Contains(t, err.Error(), "does not exist")
	_, statErr := os.Stat(opts.EnvFile)
	require.True(t, os.IsNotExist(statErr))
}

func TestSetupLeavesExistingUserUnchanged(t *testing.T) {
	env, opts, out, _ := newTestSetup(t)
	opts.UID = 500
	opts.UIDSet = true
	require.NoError(t, runSetup(opts, env))
	require.Contains(t, out.String(), "already exists")
	require.Contains(t, out.String(), "Leaving it unchanged.")
}

func TestSetupRequiresRootOnLinux(t *testing.T) {
	env, opts, _, calls := newTestSetup(t)
	env.geteuid = func() int { return 1000 }
	require.Error(t, runSetup(opts, env))
	env.geteuid = func() int { return 0 }
	env.goos = "darwin"
	require.Error(t, runSetup(opts, env))
	require.Empty(t, calls.order)
}

func TestPostgresWarnings(t *testing.T) {
	t.Parallel()
	old := postgresWarnings(140000, "UTF8")
	require.NotEmpty(t, old)
	require.Contains(t, old[0], "14.0")
	require.NotContains(t, old[0], "140000")
	require.NotEmpty(t, postgresWarnings(160000, "SQL_ASCII"))
	require.Empty(t, postgresWarnings(160000, "UTF8"))

	loopback := strings.Join(siteURLWarnings("http://localhost:8065"), " ")
	require.Contains(t, loopback, "loopback")
	require.Contains(t, loopback, "http")
	httpOnly := strings.Join(siteURLWarnings("http://mattermost.example.com"), " ")
	require.NotContains(t, httpOnly, "loopback")
	require.Contains(t, httpOnly, "secure origin")
}
