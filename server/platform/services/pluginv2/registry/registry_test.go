// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

package registry

import (
	"os"
	"path/filepath"
	"regexp"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

func TestSlugsAndWorstCaseLengths(t *testing.T) {
	pgSlugRe := regexp.MustCompile(`^[a-z][a-z0-9_]{0,19}$`)
	dnsSlugRe := regexp.MustCompile(`^[a-z0-9][a-z0-9-]{0,32}$`)
	saasNS := "id_aaaaaaaaaaaaaaaaaaaaaaaaaa" // 29 bytes

	ids := []string{
		"com.mattermost.plugin-legal-hold",
		"com.mattermost.boardsv2",
		"mattermost-ai",
		"playbooks",
		"github",
		"jira",
		"123.leading-digit",
		"trailing.dot.",
		"___underscores",
		"com.example.very-long-plugin-identifier-exceeding-all-normal-limits",
	}

	for _, id := range ids {
		dns := DNSSlug(id)
		pg := PGSlug(id)

		require.LessOrEqual(t, len(dns), MaxDNSSlugLen, "id=%s dns=%s", id, dns)
		require.Regexp(t, dnsSlugRe, dns, "id=%s", id)

		require.LessOrEqual(t, len(pg), MaxPGSlugLen, "id=%s pg=%s", id, pg)
		require.Regexp(t, pgSlugRe, pg, "id=%s pg=%s", id, pg)

		// Worst-case SaaS Postgres role name <ns>_p_<pgslug>_o must stay <= 63 bytes (NAMEDATALEN).
		ownerRole := saasNS + "_p_" + pg + "_o"
		require.LessOrEqual(t, len(ownerRole), 63, "ownerRole=%s", ownerRole)

		// K8s Service name mm-plugin-<dns_slug> <= 43 chars (inside 63-char DNS label limit).
		svc := "mm-plugin-" + dns
		require.LessOrEqual(t, len(svc), 63, "svc=%s", svc)
	}
}

func TestStaticFilterSkipRate(t *testing.T) {
	ghFilter := StaticFilter{
		MessageContains: []string{"github.com/"},
		ChannelTypes:    []string{"O", "P"},
	}

	matched := 0
	const total = 1000
	for i := range total {
		msg := "normal chat message without links"
		if i == 42 || i == 777 {
			msg = "please review https://github.com/mattermost/mattermost/pull/1234"
		}
		if ghFilter.Matches(FilterInput{ChannelType: "O", Message: msg}) {
			matched++
		}
	}
	require.Equal(t, 2, matched)
	skipRate := float64(total-matched) / float64(total)
	require.Greater(t, skipRate, 0.99, "expected >99%% filter skip rate")
}

func TestStaticYAMLRegistryAndLiveReload(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "registry.yaml")

	initial := `
plugins:
  - plugin_id: github
    placement: remote
    runtime: runner
    namespace: mattermost-prod
    endpoints: ["10.0.0.1:8443"]
    consent_approved: true
    static_filters:
      MessageWillBePosted:
        message_contains: ["github.com/"]
`
	require.NoError(t, os.WriteFile(path, []byte(initial), 0600))

	reg, err := NewStaticYAMLRegistry(path)
	require.NoError(t, err)
	defer func() { _ = reg.Close() }()

	entry, ok := reg.Get("github")
	require.True(t, ok)
	require.Equal(t, PlacementRemote, entry.Placement)
	require.Equal(t, RunnerPort, entry.Port)
	require.True(t, entry.ShouldDispatchHook("MessageWillBePosted", FilterInput{Message: "see github.com/a/b"}))
	require.False(t, entry.ShouldDispatchHook("MessageWillBePosted", FilterInput{Message: "plain message"}))

	bySAN, ok := reg.LookupBySAN(entry.SAN)
	require.True(t, ok)
	require.Equal(t, "github", bySAN.PluginID)
	_, ok = reg.LookupBySAN("mm-plugin-unknown.mattermost-prod.svc")
	require.False(t, ok)

	// Simulate K8s ConfigMap atomic symlink / rename swap in directory.
	updated := `
plugins:
  - plugin_id: github
    placement: remote
    runtime: runner
    namespace: mattermost-prod
    endpoints: ["10.0.0.2:8443"]
    consent_approved: true
  - plugin_id: jira
    placement: remote
    runtime: runner
    namespace: mattermost-prod
    endpoints: ["10.0.0.3:8443"]
    consent_approved: true
`
	tmp := filepath.Join(dir, "registry.yaml.tmp")
	require.NoError(t, os.WriteFile(tmp, []byte(updated), 0600))
	require.NoError(t, os.Rename(tmp, path))

	require.Eventually(t, func() bool {
		_, found := reg.Get("jira")
		return found
	}, 2*time.Second, 20*time.Millisecond, "expected fsnotify live reload to pick up jira")
}

func TestOperatorRegistryUpsertAndDelete(t *testing.T) {
	reg := NewOperatorRegistry()
	require.NoError(t, reg.Upsert(PluginEntry{
		PluginID:        "jira",
		Placement:       PlacementRemote,
		Runtime:         RuntimeRunner,
		Namespace:       "mm-ns",
		Endpoints:       []string{"10.1.0.5:8443"},
		ConsentApproved: true,
	}))

	e, ok := reg.Get("jira")
	require.True(t, ok)
	bySAN, ok := reg.LookupBySAN(SANForPlugin("jira", "mm-ns"))
	require.True(t, ok)
	require.Equal(t, e.PluginID, bySAN.PluginID)

	reg.Delete("jira")
	_, ok = reg.Get("jira")
	require.False(t, ok)
	_, ok = reg.LookupBySAN(e.SAN)
	require.False(t, ok)
}

func TestRemotePluginMustNameItsRuntime(t *testing.T) {
	for name, tc := range map[string]struct {
		entry      PluginEntry
		wantErr    string
		wantRunner bool
	}{
		"runner":                         {entry: PluginEntry{Placement: PlacementRemote, Runtime: RuntimeRunner}, wantRunner: true},
		"native":                         {entry: PluginEntry{Placement: PlacementRemote, Runtime: RuntimeNative}},
		"local without a runtime":        {entry: PluginEntry{}},
		"local runner":                   {entry: PluginEntry{Runtime: RuntimeRunner}},
		"remote without a runtime":       {entry: PluginEntry{Placement: PlacementRemote}, wantErr: "must set runtime"},
		"remote v2 without a runtime":    {entry: PluginEntry{Placement: PlacementRemote, ProtocolVersion: 2}, wantErr: "must set runtime"},
		"unknown runtime":                {entry: PluginEntry{Placement: PlacementRemote, Runtime: "Runner"}, wantErr: "invalid runtime"},
		"runner that claims protocol v2": {entry: PluginEntry{Placement: PlacementRemote, Runtime: RuntimeRunner, ProtocolVersion: 2}, wantErr: "protocol_version 2"},
		"native that claims protocol v1": {entry: PluginEntry{Placement: PlacementRemote, Runtime: RuntimeNative, ProtocolVersion: 1}, wantErr: "protocol_version 1"},
	} {
		t.Run(name, func(t *testing.T) {
			tc.entry.PluginID = "com.example.plugin"
			reg := NewOperatorRegistry()
			err := reg.Upsert(tc.entry)
			if tc.wantErr != "" {
				require.ErrorContains(t, err, tc.wantErr)
				return
			}
			require.NoError(t, err)
			e, ok := reg.Get("com.example.plugin")
			require.True(t, ok)
			require.Equal(t, tc.wantRunner, e.IsRunner())
		})
	}
}

func TestRegistryDatabaseAccess(t *testing.T) {
	for access, wantErr := range map[string]string{
		"":           "",
		"all_tables": "",
		"own_tables": "not supported yet",
		"dedicated":  "invalid database_access",
	} {
		reg := NewOperatorRegistry()
		err := reg.Upsert(PluginEntry{PluginID: "p1", Placement: PlacementRemote, Runtime: RuntimeNative, DatabaseAccess: access})
		if wantErr == "" {
			require.NoError(t, err, access)
			continue
		}
		require.ErrorContains(t, err, wantErr, access)
		_, found := reg.Get("p1")
		require.False(t, found)
	}
}

func TestRegistryEgressHosts(t *testing.T) {
	reg := NewOperatorRegistry()
	entry := PluginEntry{PluginID: "p1", Placement: PlacementRemote, Runtime: RuntimeNative, EgressHosts: []string{"api.example.com", "*"}, CoreMetrics: true}
	require.NoError(t, reg.Upsert(entry))

	entry.EgressHosts = []string{"10.0.0.0/8"}
	require.ErrorContains(t, reg.Upsert(entry), "egress_hosts")
	got, ok := reg.Get("p1")
	require.True(t, ok)
	require.Equal(t, []string{"api.example.com", "*"}, got.EgressHosts)
}
