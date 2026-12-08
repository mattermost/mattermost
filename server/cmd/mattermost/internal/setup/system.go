// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

package setup

import (
	"fmt"
	"io"
	"os"
	"os/exec"
	"os/user"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/pkg/errors"
)

type systemFacts struct {
	rows     [][2]string
	warnings []string
}

type postgresVendor struct {
	aurora    bool
	alloydbFn bool
	rds       bool
	cloudsql  bool
	alloydb   bool
	azure     bool
	citus     bool
}

func parseOSRelease(data string) map[string]string {
	values := make(map[string]string)
	for line := range strings.SplitSeq(data, "\n") {
		line = strings.TrimSpace(line)
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		key, val, ok := strings.Cut(line, "=")
		if !ok {
			continue
		}
		values[key] = strings.Trim(val, `"'`)
	}
	return values
}

func osPrettyName(release, redhatRelease string) string {
	values := parseOSRelease(release)
	if pretty := values["PRETTY_NAME"]; pretty != "" {
		return pretty
	}
	name := values["NAME"]
	version := values["VERSION"]
	if version == "" {
		version = values["VERSION_ID"]
	}
	if name != "" && version != "" {
		return name + " " + version
	}
	if name != "" {
		return name
	}
	if line := strings.TrimSpace(redhatRelease); line != "" {
		return line
	}
	return "Linux"
}

func systemdVersion(output string) string {
	line, _, _ := strings.Cut(output, "\n")
	fields := strings.Fields(line)
	if len(fields) >= 2 && strings.EqualFold(fields[0], "systemd") {
		return fields[1]
	}
	return ""
}

func apparmorStatus(enabled, profiles string, profilesRead bool) (string, string) {
	switch strings.TrimSpace(enabled) {
	case "Y", "y", "1":
	default:
		return "not enabled", ""
	}
	if !profilesRead {
		return "enabled", ""
	}
	var enforcing []string
	var complaining []string
	for line := range strings.SplitSeq(profiles, "\n") {
		line = strings.TrimSpace(line)
		if line == "" || !strings.Contains(strings.ToLower(line), "mattermost") {
			continue
		}
		switch {
		case strings.Contains(line, "(enforce)"):
			enforcing = append(enforcing, apparmorProfileName(line))
		case strings.Contains(line, "(complain)"):
			complaining = append(complaining, apparmorProfileName(line))
		}
	}
	if len(enforcing) > 0 {
		return "enforcing " + strings.Join(enforcing, ", "), "AppArmor is enforcing a profile for Mattermost. That profile must allow the /var state directories."
	}
	if len(complaining) > 0 {
		return "complain " + strings.Join(complaining, ", "), ""
	}
	return "enabled, no Mattermost profile", ""
}

func apparmorProfileName(line string) string {
	name := strings.TrimSpace(strings.TrimSuffix(strings.TrimSuffix(line, "(enforce)"), "(complain)"))
	if name == "" {
		return line
	}
	return name
}

func selinuxStatus(enforceFile string, missing bool, label, binary string) (string, string) {
	if missing {
		return "disabled", ""
	}
	mode := "permissive"
	if strings.TrimSpace(enforceFile) == "1" {
		mode = "enforcing"
	}
	typ := selinuxType(label)
	if typ == "" {
		return mode, ""
	}
	status := mode + ", binary " + typ
	if mode != "enforcing" {
		return status, ""
	}
	switch typ {
	case "bin_t", "unconfined_t", "unconfined_exec_t", "unlabeled_t":
		return status, ""
	case "usr_t", "default_t":
		binDir := filepath.Dir(binaryOrDefault(binary))
		return status, fmt.Sprintf("SELinux is enforcing and the binary is labeled %s, not bin_t. Label it before starting: semanage fcontext -a -t bin_t '%s(/.*)?' && restorecon -RF '%s'", typ, binDir, binDir)
	default:
		if confinedSELinuxType(typ) {
			return status, fmt.Sprintf("SELinux is enforcing and the binary is labeled %s. That domain must be allowed to write /var/lib/mattermost and /var/log/mattermost.", typ)
		}
	}
	return status, ""
}

func binaryOrDefault(binary string) string {
	if binary == "" {
		return "/opt/mattermost/bin/mattermost"
	}
	return binary
}

func selinuxType(label string) string {
	label = strings.TrimRight(strings.TrimSpace(label), "\x00")
	parts := strings.Split(label, ":")
	if len(parts) < 3 {
		return ""
	}
	return parts[2]
}

func confinedSELinuxType(typ string) bool {
	switch typ {
	case "", "bin_t", "unconfined_t", "unconfined_exec_t", "unlabeled_t":
		return false
	default:
		return true
	}
}

func fapolicydStatus(installed, running bool, binary string) (string, string) {
	if running {
		return "running", fmt.Sprintf("fapolicyd is running. It must allow %s to execute files under /var/lib/mattermost.", binaryOrDefault(binary))
	}
	if installed {
		return "installed, not running", ""
	}
	return "not installed", ""
}

func formatPostgresVersion(num int) string {
	if num <= 0 {
		return ""
	}
	major := num / 10000
	if major >= 10 {
		return fmt.Sprintf("%d.%d", major, num%10000)
	}
	return fmt.Sprintf("%d.%d.%d", major, (num/100)%100, num%100)
}

func classifyPostgres(versionString string, vendor postgresVendor) string {
	lower := strings.ToLower(versionString)
	switch {
	case strings.Contains(lower, "enterprisedb"):
		return "EDB Postgres Advanced Server"
	case strings.Contains(lower, "cockroach"):
		return "CockroachDB"
	case strings.Contains(lower, "yugabyte"):
		return "YugabyteDB"
	case vendor.aurora || strings.Contains(lower, "aurora"):
		return "Amazon Aurora"
	case vendor.alloydb || vendor.alloydbFn:
		return "Google AlloyDB"
	case vendor.cloudsql:
		return "Google Cloud SQL"
	case vendor.azure:
		return "Azure Database for PostgreSQL"
	case vendor.rds:
		return "Amazon RDS"
	case vendor.citus:
		return "Citus"
	default:
		return "PostgreSQL"
	}
}

func formatInfoBox(title string, rows [][2]string) string {
	labelWidth := 0
	for _, row := range rows {
		if len(row[0]) > labelWidth {
			labelWidth = len(row[0])
		}
	}
	lines := make([]string, 0, len(rows))
	width := len(title) + 5
	for _, row := range rows {
		line := row[0] + strings.Repeat(" ", labelWidth-len(row[0])) + "  " + row[1]
		lines = append(lines, line)
		if n := len(line) + 4; n > width {
			width = n
		}
	}
	var b strings.Builder
	topFill := width - len(title) - 5
	if topFill < 1 {
		topFill = 1
		width = len(title) + 6
	}
	fmt.Fprintf(&b, "+- %s %s+\n", title, strings.Repeat("-", topFill))
	for _, line := range lines {
		pad := max(width-len(line)-4, 0)
		fmt.Fprintf(&b, "| %s%s |\n", line, strings.Repeat(" ", pad))
	}
	fmt.Fprintf(&b, "+%s+\n", strings.Repeat("-", width-2))
	return b.String()
}

func (e setupEnv) ensureServiceUser(opts Options) (int, int, error) {
	uid, gid, err := e.lookupUser(mattermostUser)
	if err == nil {
		if opts.UIDSet && uid != opts.UID {
			e.warnf("User %s already exists with uid %d. Leaving it unchanged.", mattermostUser, uid)
		}
		return uid, gid, nil
	}
	if _, missing := err.(user.UnknownUserError); !missing {
		return 0, 0, err
	}
	if opts.NoCreateUser {
		return 0, 0, errors.Errorf("user %s does not exist. Re-run without --no-create-user to create it", mattermostUser)
	}
	if e.tty && !opts.NonInteractive {
		e.ask("Create the system user and group 'mattermost'? [Y/n]: ")
		line, readErr := e.in.ReadString('\n')
		if readErr != nil && !errors.Is(readErr, io.EOF) {
			return 0, 0, readErr
		}
		if !affirmDefaultYes(line) {
			return 0, 0, errors.Errorf("user %s does not exist", mattermostUser)
		}
	}
	if e.createUser == nil {
		return 0, 0, errors.New("cannot create the mattermost user")
	}
	if err := e.createUser(mattermostUser, opts.UID); err != nil {
		return 0, 0, err
	}
	e.note("Created system user and group %s.", mattermostUser)
	return e.lookupUser(mattermostUser)
}

// serviceAccount returns the mattermost user and group, or nil when the user
// doesn't exist yet.
func (e setupEnv) serviceAccount() *serviceAccount {
	if e.lookupUser == nil {
		return nil
	}
	uid, gid, err := e.lookupUser(mattermostUser)
	if err != nil {
		return nil
	}
	return &serviceAccount{uid: uid, gid: gid}
}

func lookupServiceUser(name string) (int, int, error) {
	account, err := user.Lookup(name)
	if err != nil {
		return 0, 0, err
	}
	uid, err := strconv.Atoi(account.Uid)
	if err != nil {
		return 0, 0, err
	}
	gid, err := strconv.Atoi(account.Gid)
	if err != nil {
		return 0, 0, err
	}
	return uid, gid, nil
}

func createServiceUser(name string, uid int) error {
	args := []string{
		"--system",
		"--user-group",
		"--home-dir", mattermostHome,
		"--shell", nologinShell(),
	}
	if uid > 0 {
		args = append(args, "--uid", strconv.Itoa(uid))
	}
	args = append(args, name)
	out, err := exec.Command(useraddBinary(), args...).CombinedOutput()
	if err != nil {
		msg := strings.TrimSpace(string(out))
		if msg == "" {
			msg = err.Error()
		}
		return errors.Errorf("useradd %s: %s", name, msg)
	}
	return nil
}

func useraddBinary() string {
	for _, path := range []string{"/usr/sbin/useradd", "/sbin/useradd"} {
		if _, err := os.Stat(path); err == nil {
			return path
		}
	}
	return "useradd"
}

func nologinShell() string {
	for _, path := range []string{"/usr/sbin/nologin", "/sbin/nologin"} {
		if _, err := os.Stat(path); err == nil {
			return path
		}
	}
	return "/usr/sbin/nologin"
}
