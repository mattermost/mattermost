// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

package platform

import (
	"errors"
	"testing"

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

func TestEnvOSSupport(t *testing.T) {
	t.Parallel()

	notLinux := func(os string) want {
		return firing("health.rule.env_unsupported_os.message", map[string]string{"os": os})
	}
	belowMinimum := func(distro, minimum string) want {
		return firing("health.rule.env_unsupported_os.message.below_minimum", map[string]string{"distro": distro, "minimum": minimum})
	}
	dropped := func(distro, version string) want {
		return firing("health.rule.env_os_support_ending.message", map[string]string{"distro": distro, "version": version})
	}

	withOS := func(os string) *healthcheck.NodeSnapshot {
		return diagNode("app-1", false, func(diag *model.SupportPacketDiagnostics) {
			diag.Server.OS = os
		})
	}
	osReleaseFailed := osReleaseNode("app-1", "11.11.2", nil)
	osReleaseFailed.Diagnostics.Errors[model.SectionServerHost] = errors.New("error while reading os-release")
	hostnameFailed := osReleaseNode("app-1", "12.3.0", rhel9)
	hostnameFailed.Diagnostics.Errors[model.SectionServerHost] = errors.New("error while getting hostname")

	debian11 := &model.SupportPacketOSRelease{ID: "debian", VersionID: "11", PrettyName: "Debian GNU/Linux 11 (bullseye)"}
	debian12 := &model.SupportPacketOSRelease{ID: "debian", VersionID: "12", PrettyName: "Debian GNU/Linux 12 (bookworm)"}
	ubuntu := func(versionID string) *model.SupportPacketOSRelease {
		return &model.SupportPacketOSRelease{ID: "ubuntu", VersionID: versionID, PrettyName: "Ubuntu " + versionID + " LTS"}
	}
	// A table with a minimum for every release and two later drops, to cover what the shipped
	// table does not use yet.
	ubuntuDrops := map[string][]distroMinimum{"ubuntu": {
		{since: versions.Line{Major: 14, Minor: 0}, minimum: "26.04"},
		{since: versions.Line{Major: 13, Minor: 0}, minimum: "24.04"},
		{minimum: "22.04"},
	}}

	testCases := []struct {
		name    string
		node    *healthcheck.NodeSnapshot
		current string
		distros map[string][]distroMinimum
		// unsupported and ending are the ENV_UNSUPPORTED_OS and ENV_OS_SUPPORT_ENDING results.
		unsupported want
		ending      want
	}{
		{name: "windows", node: withOS("windows"), unsupported: notLinux("windows"), ending: resolved},
		{name: "darwin", node: withOS("darwin"), unsupported: notLinux("darwin"), ending: resolved},

		{name: "rhel 9", node: osReleaseNode("app-1", "12.3.0", rhel9), unsupported: resolved, ending: resolved},
		{name: "almalinux 9 matches rhel by platform", node: osReleaseNode("app-1", "12.3.0", &model.SupportPacketOSRelease{ID: "almalinux", VersionID: "9.5", PlatformID: "platform:el9", PrettyName: "AlmaLinux 9.5 (Teal Serval)"}), unsupported: resolved, ending: resolved},
		{name: "rhel 10", node: osReleaseNode("app-1", "12.3.0", &model.SupportPacketOSRelease{ID: "rhel", VersionID: "10.0", PlatformID: "platform:el10"}), unsupported: resolved, ending: resolved},

		{name: "ubuntu 22.04", node: osReleaseNode("app-1", "12.3.0", ubuntu("22.04")), unsupported: resolved, ending: resolved},
		{name: "ubuntu 24.04", node: osReleaseNode("app-1", "12.3.0", ubuntu("24.04")), unsupported: resolved, ending: resolved},
		{name: "debian 12", node: osReleaseNode("app-1", "12.3.0", debian12), unsupported: resolved, ending: resolved},
		{name: "ubuntu 20.04 running a release that dropped it", node: osReleaseNode("app-1", "12.3.0", ubuntu("20.04")), unsupported: belowMinimum("Ubuntu 20.04 LTS", "22.04"), ending: resolved},
		{name: "ubuntu 20.04 on the last release to support it", node: osReleaseNode("app-1", "11.11.2", ubuntu("20.04")), unsupported: resolved, ending: dropped("Ubuntu 20.04 LTS", "12.0")},
		{name: "debian 11 running a release that dropped it", node: osReleaseNode("app-1", "12.3.0", debian11), unsupported: belowMinimum("Debian GNU/Linux 11 (bullseye)", "12"), ending: resolved},
		{name: "debian 11 on an ESR", node: osReleaseNode("app-1", "11.7.6", debian11), unsupported: resolved, ending: dropped("Debian GNU/Linux 11 (bullseye)", "12.0")},

		// Only distributions with a documented minimum are judged.
		{name: "fedora", node: osReleaseNode("app-1", "12.3.0", &model.SupportPacketOSRelease{ID: "fedora", VersionID: "40", PlatformID: "platform:f40", PrettyName: "Fedora Linux 40 (Server Edition)"}), unsupported: resolved, ending: resolved},
		{name: "arch without a version", node: osReleaseNode("app-1", "12.3.0", &model.SupportPacketOSRelease{ID: "arch", PrettyName: "Arch Linux"}), unsupported: resolved, ending: resolved},

		{name: "rhel 8 running a release that dropped it", node: osReleaseNode("app-1", "12.1.0", rocky8), unsupported: belowMinimum("Rocky Linux 8.10 (Green Obsidian)", "9"), ending: resolved},
		{name: "rhel 8 on the last release to support it", node: osReleaseNode("app-1", "11.11.2", rocky8), unsupported: resolved, ending: dropped("Rocky Linux 8.10 (Green Obsidian)", "12.0")},
		{name: "rhel 8 on an ESR", node: osReleaseNode("app-1", "10.11.9", rocky8), unsupported: resolved, ending: dropped("Rocky Linux 8.10 (Green Obsidian)", "12.0")},
		{name: "centos 7 shares rhel minimums by id", node: osReleaseNode("app-1", "11.7.6", &model.SupportPacketOSRelease{ID: "centos", VersionID: "7", PrettyName: "CentOS Linux 7 (Core)"}), unsupported: resolved, ending: dropped("CentOS Linux 7 (Core)", "12.0")},
		{name: "oracle linux 8 shares rhel minimums by platform", node: osReleaseNode("app-1", "11.7.6", &model.SupportPacketOSRelease{ID: "ol", VersionID: "8.10", PlatformID: "platform:el8", PrettyName: "Oracle Linux Server 8.10"}), unsupported: resolved, ending: dropped("Oracle Linux Server 8.10", "12.0")},
		{name: "node version missing falls back to the snapshot version", node: osReleaseNode("app-1", "", rocky8), current: "11.11.2", unsupported: resolved, ending: dropped("Rocky Linux 8.10 (Green Obsidian)", "12.0")},
		{name: "unknown version below a minimum", node: osReleaseNode("app-1", "", rocky8), unsupported: diagUnknown, ending: diagUnknown},
		{name: "unknown version above every minimum", node: osReleaseNode("app-1", "", rhel9), unsupported: resolved, ending: resolved},
		{name: "a release newer than every entry", node: osReleaseNode("app-1", "13.5.0", rocky8), unsupported: belowMinimum("Rocky Linux 8.10 (Green Obsidian)", "9"), ending: resolved},

		{name: "below the minimum of every release", node: osReleaseNode("app-1", "12.3.0", ubuntu("20.04")), distros: ubuntuDrops, unsupported: belowMinimum("Ubuntu 20.04 LTS", "22.04"), ending: resolved},
		{name: "the first later release that drops it", node: osReleaseNode("app-1", "12.3.0", ubuntu("22.04")), distros: ubuntuDrops, unsupported: resolved, ending: dropped("Ubuntu 22.04 LTS", "13.0")},
		{name: "dropped by a later release only", node: osReleaseNode("app-1", "13.1.0", ubuntu("24.04")), distros: ubuntuDrops, unsupported: resolved, ending: dropped("Ubuntu 24.04 LTS", "14.0")},
		{name: "below the running release's minimum", node: osReleaseNode("app-1", "13.1.0", ubuntu("22.04")), distros: ubuntuDrops, unsupported: belowMinimum("Ubuntu 22.04 LTS", "24.04"), ending: resolved},
		{name: "supported by every release", node: osReleaseNode("app-1", "12.3.0", ubuntu("26.04")), distros: ubuntuDrops, unsupported: resolved, ending: resolved},

		// A node without os-release runs, so its OS supports its release; only a later minimum
		// is in question.
		{name: "os-release not collected before any minimum", node: osReleaseNode("app-1", "11.11.2", nil), unsupported: resolved, ending: diagUnknown},
		{name: "os-release not collected after every minimum", node: osReleaseNode("app-1", "12.1.0", nil), unsupported: resolved, ending: resolved},
		{name: "os-release not collected and version unknown", node: osReleaseNode("app-1", "", nil), unsupported: resolved, ending: diagUnknown},
		{name: "os-release failed", node: osReleaseFailed, unsupported: resolved, ending: diagError("error while reading os-release")},
		{name: "a failed hostname lookup does not hide os-release", node: hostnameFailed, unsupported: resolved, ending: resolved},
		{name: "default linux id", node: osReleaseNode("app-1", "12.3.0", &model.SupportPacketOSRelease{ID: "linux"}), unsupported: diagUnknown, ending: diagUnknown},
		{name: "empty id", node: osReleaseNode("app-1", "12.3.0", &model.SupportPacketOSRelease{}), unsupported: diagUnknown, ending: diagUnknown},
		{name: "listed distribution without a version", node: osReleaseNode("app-1", "12.3.0", &model.SupportPacketOSRelease{ID: "rhel", PrettyName: "Red Hat Enterprise Linux"}), unsupported: diagUnknown, ending: diagUnknown},
		{name: "server_host absent", node: withoutSection(withOS("windows"), model.SectionServerHost), unsupported: diagUnknown, ending: diagUnknown},
		{name: "empty OS", node: withOS(""), unsupported: diagUnknown, ending: diagUnknown},
		{name: "nil diagnostics", node: &healthcheck.NodeSnapshot{Hostname: "app-1"}, unsupported: diagUnknown, ending: diagUnknown},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			distros := distroMinimums
			if tc.distros != nil {
				distros = tc.distros
			}
			snapshot := healthcheck.NewSnapshot([]*healthcheck.NodeSnapshot{tc.node})
			snapshot.Version.Current = tc.current
			assertResult(t, tc.unsupported, healthcheck.SingleNode(evalEnvUnsupportedOS(distros))(snapshot, tc.node))
			assertResult(t, tc.ending, healthcheck.SingleNode(evalEnvOSSupportEnding(distros))(snapshot, tc.node))
		})
	}

	t.Run("every node is evaluated", func(t *testing.T) {
		t.Parallel()

		registry := healthcheck.NewRegistry()
		registry.Register(envUnsupportedOS, envOSSupportEnding)
		engine := healthcheck.NewEngine(healthcheck.EngineOpts{Registry: registry})

		leader := osReleaseNode("app-1", "11.7.6", rhel9)
		leader.IsLeader = true
		snapshot := healthcheck.NewSnapshot([]*healthcheck.NodeSnapshot{
			leader,
			osReleaseNode("app-2", "11.7.6", rocky8),
			osReleaseNode("app-3", "11.7.6", nil),
			osReleaseNode("app-4", "12.3.0", rocky8),
		})

		results := map[string]healthcheck.Result{}
		for _, evaluation := range engine.Evaluate(snapshot) {
			results[evaluation.Code+" "+evaluation.Result.Scope] = evaluation.Result
		}
		require.Len(t, results, 8)
		for _, code := range []string{"ENV_UNSUPPORTED_OS", "ENV_OS_SUPPORT_ENDING"} {
			assert.Equal(t, healthcheck.StateResolved, results[code+" app-1"].State, code)
		}
		// app-3 predates os-release: it runs 11.7, so only the coming drop is unknown.
		assert.Equal(t, healthcheck.StateResolved, results["ENV_UNSUPPORTED_OS app-3"].State)
		assert.Equal(t, healthcheck.StateUnknown, results["ENV_OS_SUPPORT_ENDING app-3"].State)
		// app-2 runs a release that supports RHEL 8 and app-4 one that dropped it: each node
		// fires under one code only.
		assert.Equal(t, healthcheck.StateResolved, results["ENV_UNSUPPORTED_OS app-2"].State)
		assert.Equal(t, healthcheck.StateFiring, results["ENV_OS_SUPPORT_ENDING app-2"].State)
		assert.Equal(t, map[string]string{"distro": "Rocky Linux 8.10 (Green Obsidian)", "version": "12.0"}, results["ENV_OS_SUPPORT_ENDING app-2"].Details)
		assert.Equal(t, healthcheck.StateFiring, results["ENV_UNSUPPORTED_OS app-4"].State)
		assert.Equal(t, map[string]string{"distro": "Rocky Linux 8.10 (Green Obsidian)", "minimum": "9"}, results["ENV_UNSUPPORTED_OS app-4"].Details)
		assert.Equal(t, healthcheck.StateResolved, results["ENV_OS_SUPPORT_ENDING app-4"].State)
	})

	t.Run("entries run newest release first and every minimum parses", func(t *testing.T) {
		t.Parallel()

		for id, minimums := range distroMinimums {
			require.NotEmpty(t, minimums, id)
			for i, entry := range minimums {
				version, ok := parseDistroVersion(entry.minimum)
				require.True(t, ok, "%s minimum %q", id, entry.minimum)
				if i == 0 {
					continue
				}
				prev := minimums[i-1]
				prevVersion, _ := parseDistroVersion(prev.minimum)
				assert.Positive(t, prev.since.Compare(entry.since), "%s entry %d", id, i)
				assert.Positive(t, prevVersion.Compare(version), "%s entry %d", id, i)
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
