// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

package platform

import (
	"errors"
	"testing"
	"time"

	"github.com/mattermost/mattermost/server/public/model"
	"github.com/mattermost/mattermost/server/v8/platform/shared/healthcheck"
	"github.com/mattermost/mattermost/server/v8/platform/shared/healthcheck/rules/internal/versions"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func listenOn(address string) func(*model.Config) {
	return func(cfg *model.Config) {
		cfg.ServiceSettings.ListenAddress = new(address)
	}
}

func onOS(os string) *healthcheck.NodeSnapshot {
	return leaderNode(func(diag *model.SupportPacketDiagnostics) {
		diag.Server.OS = os
	})
}

func withoutSection(node *healthcheck.NodeSnapshot, section model.NodeSection) *healthcheck.NodeSnapshot {
	delete(node.Diagnostics.Errors, section)
	return node
}

func TestHostRules(t *testing.T) {
	t.Parallel()

	rules := []healthcheck.Rule{bindPrivilegedPort}
	privileged := func(port string) want {
		return firing("health.rule.bind_privileged_port.message", map[string]string{"port": port})
	}

	hostnameFailed := onOS("linux")
	hostnameFailed.Diagnostics.Errors[model.SectionServerHost] = errors.New("error while getting hostname")

	testCases := []struct {
		name     string
		snapshot *healthcheck.Snapshot
		want     map[string]want
	}{
		{
			name:     "linux on a high port",
			snapshot: configSnapshot(listenOn(":8065"), onOS("linux")),
			want:     map[string]want{"BIND_PRIVILEGED_PORT": resolved},
		},
		{
			name:     "linux on 443",
			snapshot: configSnapshot(listenOn(":443"), onOS("linux")),
			want:     map[string]want{"BIND_PRIVILEGED_PORT": privileged("443")},
		},
		{
			name:     "linux on 80 with a host",
			snapshot: configSnapshot(listenOn("0.0.0.0:80"), onOS("linux")),
			want:     map[string]want{"BIND_PRIVILEGED_PORT": privileged("80")},
		},
		{
			name:     "linux on 1023",
			snapshot: configSnapshot(listenOn("[::1]:1023"), onOS("linux")),
			want:     map[string]want{"BIND_PRIVILEGED_PORT": privileged("1023")},
		},
		{
			name:     "linux on 1024",
			snapshot: configSnapshot(listenOn("[::1]:1024"), onOS("linux")),
			want:     map[string]want{"BIND_PRIVILEGED_PORT": resolved},
		},
		{
			name:     "linux on an ephemeral port",
			snapshot: configSnapshot(listenOn("localhost:0"), onOS("linux")),
			want:     map[string]want{"BIND_PRIVILEGED_PORT": resolved},
		},
		{
			name:     "windows on 443",
			snapshot: configSnapshot(listenOn(":443"), onOS("windows")),
			want:     map[string]want{"BIND_PRIVILEGED_PORT": resolved},
		},
		{
			name:     "darwin",
			snapshot: configSnapshot(listenOn(":8065"), onOS("darwin")),
			want:     map[string]want{"BIND_PRIVILEGED_PORT": resolved},
		},
		{
			name:     "server_host absent still evaluates the port from config",
			snapshot: configSnapshot(listenOn(":443"), withoutSection(onOS("windows"), model.SectionServerHost)),
			want:     map[string]want{"BIND_PRIVILEGED_PORT": privileged("443")},
		},
		{
			name:     "a failed hostname lookup does not hide the OS",
			snapshot: configSnapshot(listenOn(":8065"), hostnameFailed),
			want:     map[string]want{"BIND_PRIVILEGED_PORT": resolved},
		},
		{
			name:     "empty OS",
			snapshot: configSnapshot(listenOn(":443"), onOS("")),
			want:     map[string]want{"BIND_PRIVILEGED_PORT": privileged("443")},
		},
		{
			name:     "no leader diagnostics",
			snapshot: configSnapshot(listenOn(":443"), &healthcheck.NodeSnapshot{IsLeader: true}),
			want:     map[string]want{"BIND_PRIVILEGED_PORT": privileged("443")},
		},
		{
			name:     "config absent",
			snapshot: healthcheck.NewSnapshot([]*healthcheck.NodeSnapshot{onOS("linux")}),
			want:     map[string]want{"BIND_PRIVILEGED_PORT": configUnknown},
		},
		{
			name: "listen address unreadable",
			snapshot: configSnapshot(func(cfg *model.Config) {
				cfg.ServiceSettings.ListenAddress = nil
			}, onOS("linux")),
			want: map[string]want{"BIND_PRIVILEGED_PORT": configUnknown},
		},
		{
			name:     "empty listen address without TLS resolves to 80",
			snapshot: configSnapshot(listenOn(""), onOS("linux")),
			want:     map[string]want{"BIND_PRIVILEGED_PORT": privileged("80")},
		},
		{
			name: "empty listen address with TLS resolves to 443",
			snapshot: configSnapshot(all(listenOn(""), func(cfg *model.Config) {
				cfg.ServiceSettings.ConnectionSecurity = new(model.ConnSecurityTLS)
			}), onOS("linux")),
			want: map[string]want{"BIND_PRIVILEGED_PORT": privileged("443")},
		},
		{
			name: "empty listen address with unreadable connection security",
			snapshot: configSnapshot(all(listenOn(""), func(cfg *model.Config) {
				cfg.ServiceSettings.ConnectionSecurity = nil
			}), onOS("linux")),
			want: map[string]want{"BIND_PRIVILEGED_PORT": configUnknown},
		},
		{
			name:     "https service name",
			snapshot: configSnapshot(listenOn(":https"), onOS("linux")),
			want:     map[string]want{"BIND_PRIVILEGED_PORT": privileged("443")},
		},
		{
			name:     "http service name",
			snapshot: configSnapshot(listenOn("localhost:http"), onOS("linux")),
			want:     map[string]want{"BIND_PRIVILEGED_PORT": privileged("80")},
		},
		{
			name:     "address without a port",
			snapshot: configSnapshot(listenOn("8065"), onOS("linux")),
			want:     map[string]want{"BIND_PRIVILEGED_PORT": configUnknown},
		},
		{
			name:     "non-numeric port",
			snapshot: configSnapshot(listenOn(":mattermost"), onOS("linux")),
			want:     map[string]want{"BIND_PRIVILEGED_PORT": configUnknown},
		},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			assertRules(t, rules, tc.snapshot, tc.want)
		})
	}
}

var (
	rocky8 = &model.SupportPacketOSRelease{ID: "rocky", VersionID: "8.10", PlatformID: "platform:el8", PrettyName: "Rocky Linux 8.10 (Green Obsidian)"}
	rhel9  = &model.SupportPacketOSRelease{ID: "rhel", VersionID: "9.4", PlatformID: "platform:el9", PrettyName: "Red Hat Enterprise Linux 9.4 (Plow)"}
)

func osReleaseNode(hostname, version string, release *model.SupportPacketOSRelease) *healthcheck.NodeSnapshot {
	return diagNode(hostname, false, func(diag *model.SupportPacketDiagnostics) {
		diag.Server.Version = version
		diag.Server.OSRelease = release
	})
}

func TestEnvUnsupportedOS(t *testing.T) {
	t.Parallel()

	now := time.Date(2026, time.June, 1, 0, 0, 0, 0, time.UTC)
	lifecycles := []model.ReleaseLifecycle{
		{MajorMinor: "12.3", EOLDate: time.Date(2027, time.April, 15, 0, 0, 0, 0, time.UTC)},
		{MajorMinor: "12.0", EOLDate: time.Date(2027, time.January, 15, 0, 0, 0, 0, time.UTC)},
		{MajorMinor: "11.11", EOLDate: time.Date(2026, time.December, 15, 0, 0, 0, 0, time.UTC)},
		{MajorMinor: "11.7", EOLDate: time.Date(2027, time.May, 15, 0, 0, 0, 0, time.UTC), ESR: true},
		{MajorMinor: "10.11", EOLDate: time.Date(2026, time.August, 15, 0, 0, 0, 0, time.UTC), ESR: true},
	}
	before12 := lifecycles[2:]

	notLinux := func(os string) want {
		return firing("health.rule.env_unsupported_os.message", map[string]string{"os": os})
	}
	notListed := func(distro string) want {
		return firing("health.rule.env_unsupported_os.message.distro", map[string]string{"distro": distro})
	}
	belowMinimum := func(distro, minimum string) want {
		return firing("health.rule.env_unsupported_os.message.below_minimum", map[string]string{"distro": distro, "minimum": minimum})
	}
	dropped := func(distro, version string) want {
		return firing("health.rule.env_unsupported_os.message.dropped", map[string]string{"distro": distro, "version": version})
	}

	withOS := func(os string) *healthcheck.NodeSnapshot {
		return diagNode("app-1", false, func(diag *model.SupportPacketDiagnostics) {
			diag.Server.OS = os
		})
	}
	osReleaseFailed := osReleaseNode("app-1", "12.3.0", nil)
	osReleaseFailed.Diagnostics.Errors[model.SectionServerHost] = errors.New("error while reading os-release")
	hostnameFailed := osReleaseNode("app-1", "12.3.0", rhel9)
	hostnameFailed.Diagnostics.Errors[model.SectionServerHost] = errors.New("error while getting hostname")

	testCases := []struct {
		name       string
		node       *healthcheck.NodeSnapshot
		current    string
		lifecycles []model.ReleaseLifecycle
		want       want
	}{
		{name: "windows", node: withOS("windows"), want: notLinux("windows")},
		{name: "darwin", node: withOS("darwin"), want: notLinux("darwin")},

		{name: "rhel 9", node: osReleaseNode("app-1", "12.3.0", rhel9), want: resolved},
		{name: "almalinux 9 matches rhel by platform", node: osReleaseNode("app-1", "12.3.0", &model.SupportPacketOSRelease{ID: "almalinux", VersionID: "9.5", PlatformID: "platform:el9", PrettyName: "AlmaLinux 9.5 (Teal Serval)"}), want: resolved},
		{name: "rhel 10", node: osReleaseNode("app-1", "12.3.0", &model.SupportPacketOSRelease{ID: "rhel", VersionID: "10.0", PlatformID: "platform:el10"}), want: resolved},
		{name: "ubuntu 22.04", node: osReleaseNode("app-1", "12.3.0", &model.SupportPacketOSRelease{ID: "ubuntu", VersionID: "22.04", PrettyName: "Ubuntu 22.04.5 LTS"}), want: resolved},
		{name: "ubuntu 24.04", node: osReleaseNode("app-1", "12.3.0", &model.SupportPacketOSRelease{ID: "ubuntu", VersionID: "24.04", PrettyName: "Ubuntu 24.04.1 LTS"}), want: resolved},
		{name: "debian 12", node: osReleaseNode("app-1", "12.3.0", &model.SupportPacketOSRelease{ID: "debian", VersionID: "12", PrettyName: "Debian GNU/Linux 12 (bookworm)"}), want: resolved},

		{name: "fedora", node: osReleaseNode("app-1", "12.3.0", &model.SupportPacketOSRelease{ID: "fedora", VersionID: "40", PlatformID: "platform:f40", PrettyName: "Fedora Linux 40 (Server Edition)"}), want: notListed("Fedora Linux 40 (Server Edition)")},
		{name: "arch without a version", node: osReleaseNode("app-1", "12.3.0", &model.SupportPacketOSRelease{ID: "arch", PrettyName: "Arch Linux"}), want: notListed("Arch Linux")},
		{name: "unlisted without a pretty name", node: osReleaseNode("app-1", "12.3.0", &model.SupportPacketOSRelease{ID: "opensuse-leap", VersionID: "15.6"}), want: notListed("opensuse-leap 15.6")},

		{name: "ubuntu 20.04", node: osReleaseNode("app-1", "12.3.0", &model.SupportPacketOSRelease{ID: "ubuntu", VersionID: "20.04", PrettyName: "Ubuntu 20.04.6 LTS"}), want: belowMinimum("Ubuntu 20.04.6 LTS", "22.04")},
		{name: "debian 11", node: osReleaseNode("app-1", "12.3.0", &model.SupportPacketOSRelease{ID: "debian", VersionID: "11", PrettyName: "Debian GNU/Linux 11 (bullseye)"}), want: belowMinimum("Debian GNU/Linux 11 (bullseye)", "12")},

		{name: "rhel 8 running a release that dropped it", node: osReleaseNode("app-1", "12.1.0", rocky8), want: dropped("Rocky Linux 8.10 (Green Obsidian)", "12.0")},
		{name: "rhel 8 on an ESR without a newer ESR is pointed at the latest release", node: osReleaseNode("app-1", "11.7.6", rocky8), want: dropped("Rocky Linux 8.10 (Green Obsidian)", "12.0")},
		{name: "rhel 8 on a regular release is pointed at the latest release", node: osReleaseNode("app-1", "11.11.2", rocky8), want: dropped("Rocky Linux 8.10 (Green Obsidian)", "12.0")},
		{name: "rhel 8 on an ESR whose next ESR still supports it", node: osReleaseNode("app-1", "10.11.9", rocky8), want: resolved},
		{name: "rhel 8 before the drop is released", node: osReleaseNode("app-1", "11.11.2", rocky8), lifecycles: before12, want: resolved},
		{name: "centos 7 shares rhel floors by id", node: osReleaseNode("app-1", "11.7.6", &model.SupportPacketOSRelease{ID: "centos", VersionID: "7", PrettyName: "CentOS Linux 7 (Core)"}), want: dropped("CentOS Linux 7 (Core)", "12.0")},
		{name: "oracle linux 8 shares rhel floors by platform", node: osReleaseNode("app-1", "11.7.6", &model.SupportPacketOSRelease{ID: "ol", VersionID: "8.10", PlatformID: "platform:el8", PrettyName: "Oracle Linux Server 8.10"}), want: dropped("Oracle Linux Server 8.10", "12.0")},
		{name: "node version missing falls back to the snapshot version", node: osReleaseNode("app-1", "", rocky8), current: "12.1.0", lifecycles: before12, want: dropped("Rocky Linux 8.10 (Green Obsidian)", "12.0")},
		{name: "a line newer than the lifecycle table", node: osReleaseNode("app-1", "12.5.0", rocky8), lifecycles: []model.ReleaseLifecycle{}, want: dropped("Rocky Linux 8.10 (Green Obsidian)", "12.0")},

		{name: "os-release not collected", node: osReleaseNode("app-1", "12.3.0", nil), want: diagUnknown},
		{name: "os-release failed", node: osReleaseFailed, want: diagError("error while reading os-release")},
		{name: "a failed hostname lookup does not hide os-release", node: hostnameFailed, want: resolved},
		{name: "default linux id", node: osReleaseNode("app-1", "12.3.0", &model.SupportPacketOSRelease{ID: "linux"}), want: diagUnknown},
		{name: "empty id", node: osReleaseNode("app-1", "12.3.0", &model.SupportPacketOSRelease{}), want: diagUnknown},
		{name: "listed distribution without a version", node: osReleaseNode("app-1", "12.3.0", &model.SupportPacketOSRelease{ID: "debian", PrettyName: "Debian GNU/Linux trixie/sid"}), want: diagUnknown},
		{name: "server_host absent", node: withoutSection(withOS("windows"), model.SectionServerHost), want: diagUnknown},
		{name: "empty OS", node: withOS(""), want: diagUnknown},
		{name: "nil diagnostics", node: &healthcheck.NodeSnapshot{Hostname: "app-1"}, want: diagUnknown},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			table := lifecycles
			if tc.lifecycles != nil {
				table = tc.lifecycles
			}
			snapshot := healthcheck.NewSnapshot([]*healthcheck.NodeSnapshot{tc.node})
			snapshot.Version.Current = tc.current
			eval := healthcheck.SingleNode(evalEnvUnsupportedOS(supportedDistros, table, func() time.Time { return now }))
			assertResult(t, tc.want, eval(snapshot, tc.node))
		})
	}

	t.Run("every node is evaluated", func(t *testing.T) {
		t.Parallel()

		rule := envUnsupportedOS
		rule.EvalNode = healthcheck.SingleNode(evalEnvUnsupportedOS(supportedDistros, lifecycles, func() time.Time { return now }))
		registry := healthcheck.NewRegistry()
		registry.Register(rule)
		engine := healthcheck.NewEngine(healthcheck.EngineOpts{Registry: registry})

		leader := osReleaseNode("app-1", "11.7.6", rhel9)
		leader.IsLeader = true
		snapshot := healthcheck.NewSnapshot([]*healthcheck.NodeSnapshot{leader, osReleaseNode("app-2", "11.7.6", rocky8), osReleaseNode("app-3", "11.7.6", nil)})

		results := map[string]healthcheck.Result{}
		for _, evaluation := range engine.Evaluate(snapshot) {
			results[evaluation.Result.Scope] = evaluation.Result
		}
		require.Len(t, results, 3)
		assert.Equal(t, healthcheck.StateResolved, results["app-1"].State)
		assert.Equal(t, healthcheck.StateFiring, results["app-2"].State)
		assert.Equal(t, map[string]string{"distro": "Rocky Linux 8.10 (Green Obsidian)", "version": "12.0"}, results["app-2"].Details)
		assert.Equal(t, healthcheck.StateUnknown, results["app-3"].State)
	})

	t.Run("every floor parses", func(t *testing.T) {
		t.Parallel()

		for id, floors := range supportedDistros {
			for _, floor := range floors {
				_, ok := parseDistroVersion(floor.minimum)
				assert.True(t, ok, "%s minimum %q", id, floor.minimum)
				if floor.from != "" {
					_, ok = versions.ParseLine(floor.from)
					assert.True(t, ok, "%s from %q", id, floor.from)
				}
			}
		}
	})
}

func fdNode(open, limit *int64) *healthcheck.NodeSnapshot {
	return leaderNode(func(diag *model.SupportPacketDiagnostics) {
		diag.Server.OpenFileDescriptors = open
		diag.Server.MaxFileDescriptors = limit
	})
}

func TestNodeFDExhaustion(t *testing.T) {
	t.Parallel()

	fdsFailed := fdNode(new(int64(950)), new(int64(1000)))
	fdsFailed.Diagnostics.Errors[model.SectionServerFDs] = errors.New("error while getting open file descriptor count")

	testCases := []struct {
		name string
		node *healthcheck.NodeSnapshot
		want want
	}{
		{"95 percent", fdNode(new(int64(950)), new(int64(1000))), firing("health.rule.node_fd_exhaustion.message", map[string]string{"open": "950", "max": "1000"}).withValue(0.95)},
		{"exactly 90 percent", fdNode(new(int64(90)), new(int64(100))), firing("health.rule.node_fd_exhaustion.message", map[string]string{"open": "90", "max": "100"}).withValue(0.90)},
		{"89 percent", fdNode(new(int64(89)), new(int64(100))), resolved.withValue(0.89)},
		{"max unsupported", fdNode(new(int64(100)), new(int64(-1))), diagUnknown},
		{"open unsupported", fdNode(new(int64(-1)), new(int64(1000))), diagUnknown},
		{"max zero", fdNode(new(int64(0)), new(int64(0))), diagUnknown},
		{"open not collected", fdNode(nil, new(int64(1000))), diagUnknown},
		{"max not collected", fdNode(new(int64(100)), nil), diagUnknown},
		{"server_fds absent", withoutSection(fdNode(new(int64(950)), new(int64(1000))), model.SectionServerFDs), diagUnknown},
		{"server_fds failed", fdsFailed, diagError("error while getting open file descriptor count")},
		{"nil diagnostics", &healthcheck.NodeSnapshot{Hostname: "app-1"}, diagUnknown},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			assertResult(t, tc.want, nodeFDExhaustion.EvalNode(healthcheck.NewSnapshot([]*healthcheck.NodeSnapshot{tc.node}), tc.node))
		})
	}
}

func rootNode(hostname string, runningAsRoot *bool) *healthcheck.NodeSnapshot {
	return diagNode(hostname, false, func(diag *model.SupportPacketDiagnostics) {
		diag.Server.RunningAsRoot = runningAsRoot
	})
}

func TestProcessRunsAsRoot(t *testing.T) {
	t.Parallel()

	runsAsRoot := firing("health.rule.process_runs_as_root.message", nil)

	withHostError := func(node *healthcheck.NodeSnapshot) *healthcheck.NodeSnapshot {
		node.Diagnostics.Errors[model.SectionServerHost] = errors.New("error while getting hostname")
		return node
	}

	testCases := []struct {
		name string
		node *healthcheck.NodeSnapshot
		want want
	}{
		{"root", rootNode("app-1", new(true)), runsAsRoot},
		{"not root", rootNode("app-1", new(false)), resolved},
		{"not collected", rootNode("app-1", nil), diagUnknown},
		{"a failed server_host lookup does not hide the field", withHostError(rootNode("app-1", new(true))), runsAsRoot},
		{"a failed server_host lookup is not the reason it is missing", withHostError(rootNode("app-1", nil)), diagUnknown},
		{"server_host absent from an older packet", withoutSection(rootNode("app-1", new(true)), model.SectionServerHost), runsAsRoot},
		{"nil diagnostics", &healthcheck.NodeSnapshot{Hostname: "app-1"}, diagUnknown},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			assertResult(t, tc.want, processRunsAsRoot.EvalNode(healthcheck.NewSnapshot([]*healthcheck.NodeSnapshot{tc.node}), tc.node))
		})
	}

	t.Run("one finding per server", func(t *testing.T) {
		t.Parallel()

		registry := healthcheck.NewRegistry()
		registry.Register(processRunsAsRoot)
		engine := healthcheck.NewEngine(healthcheck.EngineOpts{Registry: registry})
		snapshot := healthcheck.NewSnapshot([]*healthcheck.NodeSnapshot{rootNode("app-1", new(true)), rootNode("app-2", new(false)), rootNode("app-3", nil)})

		states := map[string]healthcheck.State{}
		for _, evaluation := range engine.Evaluate(snapshot) {
			states[evaluation.Result.Scope] = evaluation.Result.State
		}
		assert.Equal(t, map[string]healthcheck.State{
			"app-1": healthcheck.StateFiring,
			"app-2": healthcheck.StateResolved,
			"app-3": healthcheck.StateUnknown,
		}, states)
	})
}
