// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

package platform

import (
	"cmp"
	"net"
	"slices"
	"strconv"
	"strings"

	"github.com/mattermost/mattermost/server/public/model"
	"github.com/mattermost/mattermost/server/v8/platform/shared/healthcheck"
	"github.com/mattermost/mattermost/server/v8/platform/shared/healthcheck/rules/internal/versions"
)

func init() {
	healthcheck.Register(envUnsupportedOS, envOSSupportEnding, bindPrivilegedPort, nodeFDExhaustion, processRunsAsRoot)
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
	EvalNode:      healthcheck.SingleNode(evalEnvUnsupportedOS(distroMinimums)),
}

// envOSSupportEnding is the coming half of ENV_UNSUPPORTED_OS. It has its own code so a mute of
// a coming drop does not hide the OS once the server runs a release that no longer supports it.
var envOSSupportEnding = healthcheck.Rule{
	Code:          "ENV_OS_SUPPORT_ENDING",
	Area:          model.AreaPlatform,
	Severity:      healthcheck.SeverityWarning,
	TitleID:       healthcheck.TranslationId("health.rule.env_os_support_ending.title"),
	RemediationID: healthcheck.TranslationId("health.rule.env_os_support_ending.remediation"),
	DocsURL:       softwareRequirementsURL,
	Surface:       healthcheck.SurfaceProduct,
	Volatility:    healthcheck.VolatilityStable,
	Subject:       "Server.OS",
	EvalNode:      healthcheck.SingleNode(evalEnvOSSupportEnding(distroMinimums)),
}

const softwareRequirementsURL = "https://docs.mattermost.com/deployment-guide/software-hardware-requirements.html"

// distroMinimum is the oldest version of a distribution that Mattermost supports from release
// since on. A zero since covers every release.
type distroMinimum struct {
	since   versions.Line
	minimum string
}

// distroMinimums lists, newest release first, the oldest version of each production
// distribution a Mattermost release supports, keyed by os-release ID. Like postgresMinimums, it
// mirrors the documented requirements at each release tag; releases older than the last entry
// have no minimum. Add an entry in the release that announces a drop, and to the release
// branches still supported, so servers warn before the upgrade: a server whose glibc is too old
// for its binary cannot start, so the rule can only warn while the running version supports the OS.
//
// From 12.0 the server is built on Debian Bookworm and needs glibc 2.34, so RHEL 7 and 8, Ubuntu
// 20.04 and Debian 11 cannot run it; 11.11 is the last release to support them. The deprecation
// notice names RHEL 9, Ubuntu 22.04/24.04 and Debian Bookworm as the supported versions.
var distroMinimums = map[string][]distroMinimum{
	"rhel":   {{since: versions.Line{Major: 12, Minor: 0}, minimum: "9"}},
	"ubuntu": {{since: versions.Line{Major: 12, Minor: 0}, minimum: "22.04"}},
	"debian": {{since: versions.Line{Major: 12, Minor: 0}, minimum: "12"}},
}

// rhelRebuilds share RHEL's minimums; PLATFORM_ID "platform:elN" also marks one.
var rhelRebuilds = []string{"rocky", "almalinux", "ol", "centos"}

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

func leaderOS(s *healthcheck.Snapshot) (string, bool) {
	leader, ok := s.Leader()
	if !ok {
		return "", false
	}
	diag, ok := nodeOS(leader)
	if !ok {
		return "", false
	}
	return diag.Server.OS, true
}

// nodeOS returns n's diagnostics when they report its OS. The OS is always collected, so a
// server_host error recorded for another value does not hide it.
func nodeOS(n *healthcheck.NodeSnapshot) (*model.SupportPacketDiagnostics, bool) {
	diag, ok := n.Diag()
	if present, _ := n.SectionErr(model.SectionServerHost); !ok || !present || diag.Server.OS == "" {
		return nil, false
	}
	return diag, true
}

// assessOS returns the ENV_UNSUPPORTED_OS and ENV_OS_SUPPORT_ENDING results for a node together,
// so they agree on what is unknown and at most one of them fires. It judges the node by the
// Mattermost version it runs, so a packet gives the same result whenever it is read. Only listed
// distributions are judged: an unlisted one has no known minimum, and a finding about it would
// be noise no admin can act on.
func assessOS(distros map[string][]distroMinimum, s *healthcheck.Snapshot, n *healthcheck.NodeSnapshot) (unsupported, ending healthcheck.Result) {
	unknown := healthcheck.Unknown(healthcheck.ReasonDiagnosticsUnavailable)
	resolved := healthcheck.Resolved()

	diag, ok := nodeOS(n)
	if !ok {
		return unknown, unknown
	}
	if diag.Server.OS != "linux" {
		return healthcheck.Firing(healthcheck.TranslationId("health.rule.env_unsupported_os.message")).WithDetail("os", diag.Server.OS), resolved
	}

	current, _ := n.NodeVersion()
	running, known := versions.ParseLine(cmp.Or(current, s.Version.Current))

	// Packets from before os_release was collected lack it. The node runs, so its OS can run the
	// release it runs; only a later release's minimum is in question.
	release := diag.Server.OSRelease
	if release == nil {
		if !known || laterMinimum(distros, running) {
			return resolved, n.Unavailable(model.SectionServerHost)
		}
		return resolved, resolved
	}

	// os-release(5) defaults ID to "linux", which names no distribution.
	id, versionID := distroOf(release)
	if id == "" || id == "linux" {
		return unknown, unknown
	}

	minimums := distros[id]
	if len(minimums) == 0 {
		return resolved, resolved
	}

	version, ok := parseDistroVersion(versionID)
	if !ok {
		return unknown, unknown
	}

	// Without the running release, a version below a minimum may be unsupported already or only
	// later, so neither rule says which.
	if !known {
		if slices.ContainsFunc(minimums, func(entry distroMinimum) bool { return below(version, entry.minimum) }) {
			return unknown, unknown
		}
		return resolved, resolved
	}

	// Newest release first: the running release's entry decides whether the version is supported
	// now, and the last newer entry it is below is the first release that drops it.
	distro := cmp.Or(release.PrettyName, strings.TrimSpace(release.ID+" "+release.VersionID))
	var droppedIn string
	for _, entry := range minimums {
		if entry.since.Compare(running) <= 0 {
			if below(version, entry.minimum) {
				return healthcheck.Firing(healthcheck.TranslationId("health.rule.env_unsupported_os.message.below_minimum")).
					WithDetail("distro", distro).
					WithDetail("minimum", entry.minimum), resolved
			}
			break
		}
		if below(version, entry.minimum) {
			droppedIn = entry.since.String()
		}
	}
	if droppedIn != "" {
		return resolved, healthcheck.Firing(healthcheck.TranslationId("health.rule.env_os_support_ending.message")).
			WithDetail("distro", distro).
			WithDetail("version", droppedIn)
	}
	return resolved, resolved
}

// laterMinimum reports whether a release newer than running sets a minimum for any distribution.
func laterMinimum(distros map[string][]distroMinimum, running versions.Line) bool {
	for _, minimums := range distros {
		if len(minimums) > 0 && minimums[0].since.Compare(running) > 0 {
			return true
		}
	}
	return false
}

func evalEnvUnsupportedOS(distros map[string][]distroMinimum) func(*healthcheck.Snapshot, *healthcheck.NodeSnapshot) healthcheck.Result {
	return func(s *healthcheck.Snapshot, n *healthcheck.NodeSnapshot) healthcheck.Result {
		unsupported, _ := assessOS(distros, s, n)
		return unsupported
	}
}

func evalEnvOSSupportEnding(distros map[string][]distroMinimum) func(*healthcheck.Snapshot, *healthcheck.NodeSnapshot) healthcheck.Result {
	return func(s *healthcheck.Snapshot, n *healthcheck.NodeSnapshot) healthcheck.Result {
		_, ending := assessOS(distros, s, n)
		return ending
	}
}

// below reports whether version is older than minimum, a VERSION_ID such as "9" or "22.04".
func below(version versions.Line, minimum string) bool {
	m, _ := parseDistroVersion(minimum)
	return version.Compare(m) < 0
}

// distroOf returns the distroMinimums key and VERSION_ID of release.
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
	major, ok := versions.Major(versionID)
	return versions.Line{Major: int64(major)}, ok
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
