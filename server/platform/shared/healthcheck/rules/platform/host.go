// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

package platform

import (
	"cmp"
	"net"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/mattermost/mattermost/server/public/model"
	"github.com/mattermost/mattermost/server/v8/platform/shared/healthcheck"
	"github.com/mattermost/mattermost/server/v8/platform/shared/healthcheck/rules/internal/versions"
)

func init() {
	healthcheck.Register(envUnsupportedOS, bindPrivilegedPort, nodeFDExhaustion, processRunsAsRoot)
}

const fdExhaustionRatio = 0.90

var envUnsupportedOS = healthcheck.Rule{
	Code:          "ENV_UNSUPPORTED_OS",
	Area:          model.AreaPlatform,
	Severity:      healthcheck.SeverityWarning,
	TitleID:       healthcheck.TranslationId("health.rule.env_unsupported_os.title"),
	RemediationID: healthcheck.TranslationId("health.rule.env_unsupported_os.remediation"),
	DocsURL:       softwareRequirementsURL,
	Surface:       healthcheck.SurfaceProduct,
	Volatility:    healthcheck.VolatilityStable,
	Subject:       "Server.OS",
	EvalNode:      healthcheck.SingleNode(evalEnvUnsupportedOS(supportedDistros, model.ReleaseLifecycles(), time.Now)),
}

const softwareRequirementsURL = "https://docs.mattermost.com/deployment-guide/software-hardware-requirements.html"

// distroFloor is the oldest distribution version a Mattermost line supports. from is the first
// line that requires it, or empty when every supported line does.
type distroFloor struct {
	minimum string
	from    string
}

// supportedDistros holds the floors of each production distribution, oldest from first, keyed
// by os-release ID. Keep it in sync with the software requirements page, and add a floor in the
// release that announces it: a server whose glibc is too old cannot start, so the rule can only
// warn while the running version still supports the OS.
var supportedDistros = map[string][]distroFloor{
	"rhel":   {{minimum: "9", from: "12.0"}},
	"ubuntu": {{minimum: "22.04"}},
	"debian": {{minimum: "12"}},
}

// rhelRebuilds share RHEL's floors; PLATFORM_ID "platform:elN" also marks one.
var rhelRebuilds = []string{"rhel", "rocky", "almalinux", "ol", "centos"}

var bindPrivilegedPort = healthcheck.Rule{
	Code:          "BIND_PRIVILEGED_PORT",
	Area:          model.AreaPlatform,
	Severity:      healthcheck.SeverityWarning,
	TitleID:       healthcheck.TranslationId("health.rule.bind_privileged_port.title"),
	RemediationID: healthcheck.TranslationId("health.rule.bind_privileged_port.remediation"),
	ConsolePath:   "/admin_console/environment/web_server",
	Surface:       healthcheck.SurfaceProduct,
	Volatility:    healthcheck.VolatilityStable,
	Subject:       "ServiceSettings.ListenAddress",
	Eval:          healthcheck.Single(evalBindPrivilegedPort),
}

var nodeFDExhaustion = healthcheck.Rule{
	Code:          "NODE_FD_EXHAUSTION",
	Area:          model.AreaPlatform,
	Severity:      healthcheck.SeverityCritical,
	TitleID:       healthcheck.TranslationId("health.rule.node_fd_exhaustion.title"),
	RemediationID: healthcheck.TranslationId("health.rule.node_fd_exhaustion.remediation"),
	Surface:       healthcheck.SurfaceProduct,
	Volatility:    healthcheck.VolatilityThreshold,
	Subject:       "Server.FileDescriptors",
	EvalNode:      healthcheck.SingleNode(evalNodeFDExhaustion),
}

var processRunsAsRoot = healthcheck.Rule{
	Code:          "PROCESS_RUNS_AS_ROOT",
	Area:          model.AreaPlatform,
	Severity:      healthcheck.SeverityWarning,
	TitleID:       healthcheck.TranslationId("health.rule.process_runs_as_root.title"),
	RemediationID: healthcheck.TranslationId("health.rule.process_runs_as_root.remediation"),
	Surface:       healthcheck.SurfaceProduct,
	Volatility:    healthcheck.VolatilityStable,
	Subject:       "Server.RunningAsRoot",
	EvalNode:      healthcheck.SingleNode(evalProcessRunsAsRoot),
}

// The OS is always collected, so a server_host error recorded for another value does not hide it.
func leaderOS(s *healthcheck.Snapshot) (string, bool) {
	leader, ok := s.Leader()
	if !ok {
		return "", false
	}

	diag, ok := leader.Diag()
	if !ok {
		return "", false
	}
	if present, _ := leader.SectionErr(model.SectionServerHost); !present || diag.Server.OS == "" {
		return "", false
	}

	return diag.Server.OS, true
}

// evalEnvUnsupportedOS judges support at now, like VERSION_EOL, so an old packet reports whether
// its OS would survive the upgrade an admin would make today.
func evalEnvUnsupportedOS(distros map[string][]distroFloor, table []model.ReleaseLifecycle, now func() time.Time) func(*healthcheck.Snapshot, *healthcheck.NodeSnapshot) healthcheck.Result {
	return func(s *healthcheck.Snapshot, n *healthcheck.NodeSnapshot) healthcheck.Result {
		diag, ok := n.Diag()
		if present, _ := n.SectionErr(model.SectionServerHost); !ok || !present || diag.Server.OS == "" {
			return healthcheck.Unknown(healthcheck.ReasonDiagnosticsUnavailable)
		}
		if diag.Server.OS != "linux" {
			return healthcheck.Firing(healthcheck.TranslationId("health.rule.env_unsupported_os.message")).WithDetail("os", diag.Server.OS)
		}

		release := diag.Server.OSRelease
		if release == nil {
			return n.Unavailable(model.SectionServerHost)
		}

		// os-release(5) defaults ID to "linux", which names no distribution.
		id, versionID := distroOf(release)
		if id == "" || id == "linux" {
			return healthcheck.Unknown(healthcheck.ReasonDiagnosticsUnavailable)
		}

		distro := cmp.Or(release.PrettyName, strings.TrimSpace(release.ID+" "+release.VersionID))
		floors, listed := distros[id]
		if !listed {
			return healthcheck.Firing(healthcheck.TranslationId("health.rule.env_unsupported_os.message.distro")).WithDetail("distro", distro)
		}

		version, ok := parseDistroVersion(versionID)
		if !ok {
			return healthcheck.Unknown(healthcheck.ReasonDiagnosticsUnavailable)
		}

		current, _ := n.NodeVersion()
		upgrade, hasUpgrade := upgradeLine(table, cmp.Or(current, s.Version.Current), now())
		for _, floor := range floors {
			if minimum, _ := parseDistroVersion(floor.minimum); version.Compare(minimum) >= 0 {
				continue
			}
			if floor.from == "" {
				return healthcheck.Firing(healthcheck.TranslationId("health.rule.env_unsupported_os.message.below_minimum")).
					WithDetail("distro", distro).
					WithDetail("minimum", floor.minimum)
			}
			if from, _ := versions.ParseLine(floor.from); hasUpgrade && upgrade.Compare(from) >= 0 {
				return healthcheck.Firing(healthcheck.TranslationId("health.rule.env_unsupported_os.message.dropped")).
					WithDetail("distro", distro).
					WithDetail("version", floor.from)
			}
		}
		return healthcheck.Resolved()
	}
}

// distroOf returns the supportedDistros key and VERSION_ID of release.
func distroOf(release *model.SupportPacketOSRelease) (id, versionID string) {
	if major, ok := strings.CutPrefix(release.PlatformID, "platform:el"); ok {
		return "rhel", cmp.Or(release.VersionID, major)
	}
	if slices.Contains(rhelRebuilds, release.ID) {
		return "rhel", release.VersionID
	}
	return release.ID, release.VersionID
}

// parseDistroVersion reads a VERSION_ID such as "9", "8.10" or "22.04"; a bare major has minor 0.
func parseDistroVersion(versionID string) (versions.Line, bool) {
	if line, ok := versions.ParseLine(versionID); ok {
		return line, true
	}
	major, err := strconv.ParseInt(versionID, 10, 64)
	return versions.Line{Major: major}, err == nil
}

// upgradeLine is the newest line a node runs or would upgrade to, the way VERSION_EOL points
// admins: the next supported ESR from an ESR that has one, otherwise the latest release.
func upgradeLine(table []model.ReleaseLifecycle, current string, at time.Time) (versions.Line, bool) {
	var target versions.Line
	hasTarget := false
	if len(table) > 0 {
		target, hasTarget = versions.ParseLine(table[0].MajorMinor)
	}

	running, ok := versions.ParseLine(current)
	if !ok {
		return target, hasTarget
	}
	onESR := slices.ContainsFunc(table, func(entry model.ReleaseLifecycle) bool {
		return entry.ESR && entry.MajorMinor == running.String()
	})
	if next, found := versions.NextESR(table, running, at); onESR && found {
		target, hasTarget = versions.ParseLine(next)
	}
	if !hasTarget || running.Compare(target) > 0 {
		return running, true
	}
	return target, true
}

// listenPort resolves ServiceSettings.ListenAddress to a port the way the server does when it starts listening.
func listenPort(s *healthcheck.Snapshot) (int, bool) {
	address, ok := s.ConfigString(func(cfg *model.Config) *string { return cfg.ServiceSettings.ListenAddress })
	if !ok {
		return 0, false
	}

	if address == "" {
		security, ok := s.ConfigString(func(cfg *model.Config) *string { return cfg.ServiceSettings.ConnectionSecurity })
		if !ok {
			return 0, false
		}
		if security == model.ConnSecurityTLS {
			return 443, true
		}
		return 80, true
	}

	_, port, err := net.SplitHostPort(address)
	if err != nil {
		return 0, false
	}
	number, err := net.LookupPort("tcp", port)
	return number, err == nil
}

// Only Linux needs a capability to bind a low port, so an unknown OS counts as Linux; port 0 is ephemeral.
func evalBindPrivilegedPort(s *healthcheck.Snapshot) healthcheck.Result {
	port, ok := listenPort(s)
	if !ok {
		return healthcheck.Unknown(healthcheck.ReasonConfigUnavailable)
	}

	if hostOS, known := leaderOS(s); known && hostOS != "linux" {
		return healthcheck.Resolved()
	}

	if port > 0 && port < 1024 {
		return healthcheck.Firing(healthcheck.TranslationId("health.rule.bind_privileged_port.message")).WithDetail("port", strconv.Itoa(port))
	}
	return healthcheck.Resolved()
}

// A negative count means the OS does not report file descriptors.
func evalNodeFDExhaustion(_ *healthcheck.Snapshot, n *healthcheck.NodeSnapshot) healthcheck.Result {
	diag, ok := n.Diag()
	if !ok || !n.Has(model.SectionServerFDs) {
		return n.Unavailable(model.SectionServerFDs)
	}

	open, limit := diag.Server.OpenFileDescriptors, diag.Server.MaxFileDescriptors
	if open == nil || limit == nil || *open < 0 || *limit <= 0 {
		return healthcheck.Unknown(healthcheck.ReasonDiagnosticsUnavailable)
	}

	ratio := float64(*open) / float64(*limit)
	if ratio >= fdExhaustionRatio {
		return healthcheck.Firing(healthcheck.TranslationId("health.rule.node_fd_exhaustion.message")).
			WithDetail("open", strconv.FormatInt(*open, 10)).
			WithDetail("max", strconv.FormatInt(*limit, 10)).
			WithValue(ratio)
	}
	return healthcheck.Resolved().WithValue(ratio)
}

// The field is always collected with server_host, so only its absence, as in packets from older
// servers or Windows, makes the result unknown; a failed hostname or memory lookup does not.
func evalProcessRunsAsRoot(_ *healthcheck.Snapshot, n *healthcheck.NodeSnapshot) healthcheck.Result {
	diag, ok := n.Diag()
	if !ok || diag.Server.RunningAsRoot == nil {
		return healthcheck.Unknown(healthcheck.ReasonDiagnosticsUnavailable)
	}

	if *diag.Server.RunningAsRoot {
		return healthcheck.Firing(healthcheck.TranslationId("health.rule.process_runs_as_root.message"))
	}
	return healthcheck.Resolved()
}
