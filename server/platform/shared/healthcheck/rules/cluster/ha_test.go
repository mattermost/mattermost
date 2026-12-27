// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

package cluster

import (
	"errors"
	"strconv"
	"testing"

	"github.com/mattermost/mattermost/server/public/model"
	"github.com/mattermost/mattermost/server/v8/platform/shared/healthcheck"
	"github.com/stretchr/testify/assert"
)

const (
	gossipMessage          = "health.rule.cluster_gossip_unencrypted.message"
	lruMessage             = "health.rule.cluster_lru_cache.message"
	singleNodeMessage      = "health.rule.cluster_single_node.message"
	badAdvertiseMessage    = "health.rule.cluster_bad_advertise.message"
	configWritableMessage  = "health.rule.cluster_config_writable.message"
	notEnabledMessage      = "health.rule.cluster_not_enabled.message"
	notEnabledScaleMessage = "health.rule.cluster_not_enabled_at_scale.message"
	noNameMessage          = "health.rule.cluster_no_name.message"
	notLicensedMessage     = "health.rule.cluster_not_licensed.message"
)

func gossipOff(cfg *model.Config) { cfg.ClusterSettings.EnableGossipEncryption = new(false) }

func configWritable(cfg *model.Config) { cfg.ClusterSettings.ReadOnlyConfig = new(false) }

func advertise(address string) func(*model.Config) {
	return func(cfg *model.Config) { cfg.ClusterSettings.AdvertiseAddress = new(address) }
}

func fileSource(diag *model.SupportPacketDiagnostics) {
	diag.Config.Source = "file:///opt/mattermost/config/config.json"
}

func nodes(n int) func(*model.SupportPacketDiagnostics) {
	return func(diag *model.SupportPacketDiagnostics) {
		diag.Cluster.NumberOfNodes = new(n)
		diag.Cluster.NumberOfConnectedNodes = new(n)
	}
}

func TestHARules(t *testing.T) {
	t.Parallel()

	rules := []healthcheck.Rule{clusterGossipUnencrypted, clusterLRUCache, clusterSingleNode, clusterBadAdvertise, clusterConfigWritable, clusterNoName, clusterNotLicensed}
	everythingWrong := all(gossipOff, configWritable, advertise("127.0.0.1"))
	fileSingleNode := func(diag *model.SupportPacketDiagnostics) {
		fileSource(diag)
		nodes(1)(diag)
	}

	testCases := []struct {
		name     string
		snapshot *healthcheck.Snapshot
		want     map[string]want
	}{
		{
			name:     "config section absent",
			snapshot: healthcheck.NewSnapshot([]*healthcheck.NodeSnapshot{leaderNode(nil)}),
			want: map[string]want{
				"CLUSTER_GOSSIP_UNENCRYPTED": configUnknown,
				"CLUSTER_LRU_CACHE":          configUnknown,
				"CLUSTER_SINGLE_NODE":        configUnknown,
				"CLUSTER_BAD_ADVERTISE":      configUnknown,
				"CLUSTER_CONFIG_WRITABLE":    configUnknown,
				"CLUSTER_NO_NAME":            configUnknown,
				"CLUSTER_NOT_LICENSED":       configUnknown,
			},
		},
		{
			name: "config section failed",
			snapshot: func() *healthcheck.Snapshot {
				s := configSnapshot(all(haEnabled, everythingWrong), leaderNode(fileSingleNode))
				s.Sections[model.SectionConfig] = errors.New("boom")
				return s
			}(),
			want: map[string]want{
				"CLUSTER_GOSSIP_UNENCRYPTED": configUnknown,
				"CLUSTER_LRU_CACHE":          configUnknown,
				"CLUSTER_SINGLE_NODE":        configUnknown,
				"CLUSTER_BAD_ADVERTISE":      configUnknown,
				"CLUSTER_CONFIG_WRITABLE":    configUnknown,
				"CLUSTER_NO_NAME":            configUnknown,
				"CLUSTER_NOT_LICENSED":       configUnknown,
			},
		},
		{
			name:     "cluster disabled closes every gate",
			snapshot: withUsers(configSnapshot(everythingWrong, leaderNode(fileSingleNode)), 200_000),
			want: map[string]want{
				"CLUSTER_GOSSIP_UNENCRYPTED": resolved,
				"CLUSTER_LRU_CACHE":          resolved,
				"CLUSTER_SINGLE_NODE":        resolved,
				"CLUSTER_BAD_ADVERTISE":      resolved,
				"CLUSTER_CONFIG_WRITABLE":    resolved,
				"CLUSTER_NO_NAME":            resolved,
				"CLUSTER_NOT_LICENSED":       resolved,
			},
		},
		{
			name: "empty cluster name closes the HA gate and only reports the missing name",
			snapshot: withUsers(configSnapshot(all(everythingWrong, func(cfg *model.Config) {
				cfg.ClusterSettings.Enable = new(true)
			}), leaderNode(fileSingleNode)), 200_000),
			want: map[string]want{
				"CLUSTER_GOSSIP_UNENCRYPTED": resolved,
				"CLUSTER_LRU_CACHE":          resolved,
				"CLUSTER_SINGLE_NODE":        resolved,
				"CLUSTER_BAD_ADVERTISE":      resolved,
				"CLUSTER_CONFIG_WRITABLE":    resolved,
				"CLUSTER_NO_NAME":            firing(noNameMessage, nil),
				"CLUSTER_NOT_LICENSED":       resolved,
			},
		},
		{
			name:     "healthy cluster with defaults",
			snapshot: withUsers(configSnapshot(haEnabled, leaderNode(nil)), 312),
			want: map[string]want{
				"CLUSTER_GOSSIP_UNENCRYPTED": resolved,
				"CLUSTER_LRU_CACHE":          resolved.withValue(312),
				"CLUSTER_SINGLE_NODE":        resolved,
				"CLUSTER_BAD_ADVERTISE":      resolved,
				"CLUSTER_CONFIG_WRITABLE":    resolved,
				"CLUSTER_NO_NAME":            resolved,
				"CLUSTER_NOT_LICENSED":       resolved,
			},
		},
		{
			name:     "everything wrong on a running cluster",
			snapshot: withUsers(configSnapshot(all(haEnabled, everythingWrong), leaderNode(fileSingleNode)), 200_000),
			want: map[string]want{
				"CLUSTER_GOSSIP_UNENCRYPTED": firing(gossipMessage, nil),
				"CLUSTER_LRU_CACHE":          firing(lruMessage, map[string]string{"users": "200000"}).withValue(200_000),
				"CLUSTER_SINGLE_NODE":        firing(singleNodeMessage, nil),
				"CLUSTER_BAD_ADVERTISE":      firing(badAdvertiseMessage, map[string]string{"address": "127.0.0.1"}),
				"CLUSTER_CONFIG_WRITABLE":    firing(configWritableMessage, nil),
				"CLUSTER_NO_NAME":            resolved,
				"CLUSTER_NOT_LICENSED":       resolved,
			},
		},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			assertRules(t, rules, tc.snapshot, tc.want)
		})
	}
}

func TestClusterGossipUnencrypted(t *testing.T) {
	t.Parallel()

	testCases := []struct {
		name     string
		snapshot *healthcheck.Snapshot
		want     want
	}{
		{"encryption on", configSnapshot(haEnabled), resolved},
		{"encryption off", configSnapshot(all(haEnabled, gossipOff)), firing(gossipMessage, nil)},
		{"encryption unset", configSnapshot(all(haEnabled, func(cfg *model.Config) { cfg.ClusterSettings.EnableGossipEncryption = nil })), configUnknown},
		{"cluster name unset", configSnapshot(all(haEnabled, gossipOff, func(cfg *model.Config) { cfg.ClusterSettings.ClusterName = nil })), configUnknown},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			assertResult(t, tc.want, clusterGossipUnencrypted.Eval(tc.snapshot))
		})
	}
}

func TestClusterLRUCache(t *testing.T) {
	t.Parallel()

	redis := func(cfg *model.Config) { cfg.CacheSettings.CacheType = new(model.CacheTypeRedis) }

	testCases := []struct {
		name     string
		snapshot *healthcheck.Snapshot
		want     want
	}{
		{"redis without stats", configSnapshot(all(haEnabled, redis)), resolved},
		{"lru without stats", configSnapshot(haEnabled), statsUnknown},
		{"lru with the users stat missing", func() *healthcheck.Snapshot {
			s := configSnapshot(haEnabled)
			s.Stats = &model.SupportPacketStats{}
			return s
		}(), statsUnknown},
		{"lru below the threshold", withUsers(configSnapshot(haEnabled), 99_999), resolved.withValue(99_999)},
		{"lru at the threshold", withUsers(configSnapshot(haEnabled), 100_000), firing(lruMessage, map[string]string{"users": "100000"}).withValue(100_000)},
		{"cache type unset", withUsers(configSnapshot(all(haEnabled, func(cfg *model.Config) { cfg.CacheSettings.CacheType = nil })), 200_000), configUnknown},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			assertResult(t, tc.want, clusterLRUCache.Eval(tc.snapshot))
		})
	}
}

func TestClusterSingleNode(t *testing.T) {
	t.Parallel()

	enabled := func(cfg *model.Config) { cfg.ClusterSettings.Enable = new(true) }
	clusterFailed := func() *healthcheck.NodeSnapshot {
		node := leaderNode(nodes(1))
		node.Diagnostics.Errors[model.SectionCluster] = errors.New("error while getting cluster infos")
		return node
	}

	testCases := []struct {
		name     string
		snapshot *healthcheck.Snapshot
		want     want
	}{
		{"cluster disabled", configSnapshot(nil, leaderNode(nodes(1))), resolved},
		{"empty cluster name is left to CLUSTER_NO_NAME", configSnapshot(enabled, leaderNode(nodes(1))), resolved},
		{"cluster name unset", configSnapshot(all(haEnabled, func(cfg *model.Config) { cfg.ClusterSettings.ClusterName = nil }), leaderNode(nodes(1))), configUnknown},
		{"no cluster interface reports one node", configSnapshot(haEnabled, leaderNode(nodes(1))), firing(singleNodeMessage, nil)},
		{"two nodes", configSnapshot(haEnabled, leaderNode(nodes(2))), resolved},
		{"other nodes registered in the database but not in gossip", configSnapshot(haEnabled, leaderNode(func(diag *model.SupportPacketDiagnostics) {
			diag.Cluster.NumberOfNodes = new(3)
			diag.Cluster.NumberOfConnectedNodes = new(1)
		})), firing(singleNodeMessage, nil)},
		{"packet from before the connected node count", configSnapshot(haEnabled, leaderNode(func(diag *model.SupportPacketDiagnostics) {
			diag.Cluster.NumberOfNodes = new(3)
			diag.Cluster.NumberOfConnectedNodes = nil
		})), diagUnknown},
		{"cluster section failed", configSnapshot(haEnabled, clusterFailed()), want{
			state:     healthcheck.StateUnknown,
			messageID: healthcheck.ReasonDiagnosticsFailed,
			details:   map[string]string{"error": "error while getting cluster infos"},
		}},
		{"cluster section unrecorded in an older packet", configSnapshot(haEnabled, func() *healthcheck.NodeSnapshot {
			node := leaderNode(nodes(1))
			delete(node.Diagnostics.Errors, model.SectionCluster)
			return node
		}()), firing(singleNodeMessage, nil)},
		{"leader without cluster diagnostics", configSnapshot(haEnabled), diagUnknown},
		{"no leader", configSnapshot(haEnabled, diagNode("app-2.example.com", false, nodes(1))), licenseUnknown},
		{"leader without diagnostics", configSnapshot(haEnabled, &healthcheck.NodeSnapshot{IsLeader: true}), licenseUnknown},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			assertResult(t, tc.want, clusterSingleNode.Eval(tc.snapshot))
		})
	}
}

func TestClusterNotEnabled(t *testing.T) {
	t.Parallel()

	license := func(license model.SupportPacketLicense) *healthcheck.NodeSnapshot {
		return leaderNode(func(diag *model.SupportPacketDiagnostics) { diag.License = license })
	}
	licenseFailed := func() *healthcheck.NodeSnapshot {
		node := license(clusterLicense())
		node.Diagnostics.Errors[model.SectionLicense] = errors.New("boom")
		return node
	}
	users := func(n int64) map[string]string { return map[string]string{"users": strconv.FormatInt(n, 10)} }

	testCases := []struct {
		name     string
		snapshot *healthcheck.Snapshot
		info     want
		warning  want
	}{
		{"below the info threshold", withUsers(configSnapshot(nil), 199), resolved.withValue(199), resolved.withValue(199)},
		{"at the info threshold", withUsers(configSnapshot(nil), 200), firing(notEnabledMessage, users(200)).withValue(200), resolved.withValue(200)},
		{"below the warning threshold", withUsers(configSnapshot(nil), 1_999), firing(notEnabledMessage, users(1_999)).withValue(1_999), resolved.withValue(1_999)},
		{"at the warning threshold", withUsers(configSnapshot(nil), 2_000), resolved.withValue(2_000), firing(notEnabledScaleMessage, users(2_000)).withValue(2_000)},
		{"ha enabled", withUsers(configSnapshot(haEnabled), 200_000), resolved, resolved},
		{"ha enabled without a cluster name is left to CLUSTER_NO_NAME", withUsers(configSnapshot(func(cfg *model.Config) {
			cfg.ClusterSettings.Enable = new(true)
		}), 200_000), resolved, resolved},
		{"ha enable unset", withUsers(configSnapshot(func(cfg *model.Config) { cfg.ClusterSettings.Enable = nil }), 200_000), configUnknown, configUnknown},
		{"config section absent", func() *healthcheck.Snapshot {
			s := healthcheck.NewSnapshot([]*healthcheck.NodeSnapshot{licensedLeader()})
			s.Sections = map[model.WorkspaceSection]error{}
			return withUsers(s, 200_000)
		}(), configUnknown, configUnknown},
		{"stats section absent", configSnapshot(nil), statsUnknown, statsUnknown},
		{"users stat missing", func() *healthcheck.Snapshot {
			s := configSnapshot(nil)
			s.Stats = &model.SupportPacketStats{}
			s.Sections[model.SectionStats] = nil
			return s
		}(), statsUnknown, statsUnknown},
		{"unlicensed at scale", withUsers(configSnapshot(nil, license(model.SupportPacketLicense{})), 200_000), resolved.withValue(200_000), resolved},
		{"cluster feature off", withUsers(configSnapshot(nil, license(model.SupportPacketLicense{
			SkuShortName: model.LicenseShortSkuProfessional,
			Features:     &model.Features{Cluster: new(false)},
		})), 1_000), resolved, resolved.withValue(1_000)},
		{"license section failed", withUsers(configSnapshot(nil, licenseFailed()), 1_000), licenseUnknown, resolved.withValue(1_000)},
		{"license section failed at scale", withUsers(configSnapshot(nil, licenseFailed()), 2_000), resolved.withValue(2_000), licenseUnknown},
		{"below the threshold stays resolved without license data", withUsers(configSnapshot(nil, &healthcheck.NodeSnapshot{IsLeader: true}), 199), resolved.withValue(199), resolved.withValue(199)},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			assertResult(t, tc.info, clusterNotEnabled.Eval(tc.snapshot), "CLUSTER_NOT_ENABLED")
			assertResult(t, tc.warning, clusterNotEnabledAtScale.Eval(tc.snapshot), "CLUSTER_NOT_ENABLED_AT_SCALE")
		})
	}
}

func TestClusterBadAdvertise(t *testing.T) {
	t.Parallel()

	testCases := []struct {
		address string
		fires   bool
	}{
		{"", false},
		{"10.0.0.5", false},
		{"app-1.example.com", false},
		{"fd00::5", false},
		{"localhost.example.com", false},
		{"127.0.0.1", true},
		{"127.0.1.1", true},
		{"::1", true},
		{"0.0.0.0", true},
		{"::", true},
		{"localhost", true},
		{"LOCALHOST", true},
		{"localhost.", true},
		{"node.localhost", true},
		{"[::1]", true},
	}

	for _, tc := range testCases {
		t.Run(tc.address, func(t *testing.T) {
			t.Parallel()

			expected := resolved
			if tc.fires {
				expected = firing(badAdvertiseMessage, map[string]string{"address": tc.address})
			}
			assertResult(t, expected, clusterBadAdvertise.Eval(configSnapshot(all(haEnabled, advertise(tc.address)))))
		})
	}

	t.Run("address unset", func(t *testing.T) {
		t.Parallel()
		assertResult(t, configUnknown, clusterBadAdvertise.Eval(configSnapshot(all(haEnabled, func(cfg *model.Config) { cfg.ClusterSettings.AdvertiseAddress = nil }))))
	})
}

func TestClusterConfigWritable(t *testing.T) {
	t.Parallel()

	writable := all(haEnabled, configWritable)
	source := func(source string) func(*model.SupportPacketDiagnostics) {
		return func(diag *model.SupportPacketDiagnostics) { diag.Config.Source = source }
	}

	testCases := []struct {
		name     string
		snapshot *healthcheck.Snapshot
		want     want
	}{
		{"read-only does not read the source", configSnapshot(haEnabled), resolved},
		{"file store", configSnapshot(writable, leaderNode(fileSource)), firing(configWritableMessage, nil)},
		{"database store", configSnapshot(writable, leaderNode(nil)), resolved},
		{"config source unrecorded in an older packet", configSnapshot(writable, func() *healthcheck.NodeSnapshot {
			node := leaderNode(fileSource)
			delete(node.Diagnostics.Errors, model.SectionConfigSource)
			return node
		}()), firing(configWritableMessage, nil)},
		{"empty source from an older packet", configSnapshot(writable, leaderNode(source(""))), diagUnknown},
		{"leader without config source", configSnapshot(writable), diagUnknown},
		{"no leader", configSnapshot(writable, diagNode("app-2.example.com", false, fileSource)), licenseUnknown},
		{"read-only unset", configSnapshot(all(haEnabled, func(cfg *model.Config) { cfg.ClusterSettings.ReadOnlyConfig = nil }), leaderNode(fileSource)), configUnknown},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			assertResult(t, tc.want, clusterConfigWritable.Eval(tc.snapshot))
		})
	}
}

func entryLicense() model.SupportPacketLicense {
	return model.SupportPacketLicense{
		SkuShortName: model.LicenseShortSkuMattermostEntry,
		Features:     &model.Features{Cluster: new(false)},
	}
}

func licenseLeader(license model.SupportPacketLicense) *healthcheck.NodeSnapshot {
	return leaderNode(func(diag *model.SupportPacketDiagnostics) { diag.License = license })
}

func licenseFailedLeader() *healthcheck.NodeSnapshot {
	node := licenseLeader(clusterLicense())
	node.Diagnostics.Errors[model.SectionLicense] = errors.New("boom")
	return node
}

func noName(cfg *model.Config) { cfg.ClusterSettings.ClusterName = new("") }

func TestClusterNoName(t *testing.T) {
	t.Parallel()

	testCases := []struct {
		name     string
		snapshot *healthcheck.Snapshot
		want     want
	}{
		{"cluster disabled", configSnapshot(noName), resolved},
		{"cluster name set", configSnapshot(haEnabled), resolved},
		{"cluster name empty", configSnapshot(all(haEnabled, noName)), firing(noNameMessage, nil)},
		{"cluster name unset", configSnapshot(all(haEnabled, func(cfg *model.Config) { cfg.ClusterSettings.ClusterName = nil })), configUnknown},
		{"ha enable unset", configSnapshot(func(cfg *model.Config) { cfg.ClusterSettings.Enable = nil }), configUnknown},
		{"entry license is left to CLUSTER_NOT_LICENSED", configSnapshot(all(haEnabled, noName), licenseLeader(entryLicense())), resolved},
		{"unlicensed is left to CLUSTER_NOT_LICENSED", configSnapshot(all(haEnabled, noName), licenseLeader(model.SupportPacketLicense{})), resolved},
		{"license section failed", configSnapshot(all(haEnabled, noName), licenseFailedLeader()), licenseUnknown},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			assertResult(t, tc.want, clusterNoName.Eval(tc.snapshot))
		})
	}
}

func TestClusterNotLicensed(t *testing.T) {
	t.Parallel()

	testCases := []struct {
		name     string
		snapshot *healthcheck.Snapshot
		want     want
	}{
		{"cluster disabled on entry", configSnapshot(nil, licenseLeader(entryLicense())), resolved},
		{"cluster license", configSnapshot(haEnabled, licenseLeader(clusterLicense())), resolved},
		{"entry license", configSnapshot(haEnabled, licenseLeader(entryLicense())), firing(notLicensedMessage, nil)},
		{"entry license without a cluster name", configSnapshot(all(haEnabled, noName), licenseLeader(entryLicense())), firing(notLicensedMessage, nil)},
		{"unlicensed", configSnapshot(haEnabled, licenseLeader(model.SupportPacketLicense{})), firing(notLicensedMessage, nil)},
		{"licensed packet without features", configSnapshot(haEnabled, licenseLeader(model.SupportPacketLicense{SkuShortName: model.LicenseShortSkuEnterprise})), licenseUnknown},
		{"licensed packet without the cluster feature", configSnapshot(haEnabled, licenseLeader(model.SupportPacketLicense{
			SkuShortName: model.LicenseShortSkuEnterprise,
			Features:     &model.Features{},
		})), licenseUnknown},
		{"license section failed", configSnapshot(haEnabled, licenseFailedLeader()), licenseUnknown},
		{"no leader", configSnapshot(haEnabled, diagNode("app-2.example.com", false, nil)), licenseUnknown},
		{"ha enable unset", configSnapshot(func(cfg *model.Config) { cfg.ClusterSettings.Enable = nil }, licenseLeader(entryLicense())), configUnknown},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			assertResult(t, tc.want, clusterNotLicensed.Eval(tc.snapshot))
		})
	}
}

// TestHANotRunning evaluates every registered cluster rule, so a configuration that keeps HA from starting is
// reported by exactly one code.
func TestHANotRunning(t *testing.T) {
	t.Parallel()

	firingCodes := func(s *healthcheck.Snapshot) []string {
		var codes []string
		for _, rule := range healthcheck.Builtin().Rules() {
			if rule.Area != model.AreaCluster {
				continue
			}
			var results []healthcheck.Result
			if rule.Eval != nil {
				results = append(results, rule.Eval(s)...)
			}
			if rule.EvalNode != nil {
				for _, node := range s.Nodes() {
					results = append(results, rule.EvalNode(s, node)...)
				}
			}
			for _, result := range results {
				if result.State == healthcheck.StateFiring {
					codes = append(codes, rule.Code)
					break
				}
			}
		}
		return codes
	}

	singleNode := func(license model.SupportPacketLicense) *healthcheck.NodeSnapshot {
		return leaderNode(func(diag *model.SupportPacketDiagnostics) {
			nodes(1)(diag)
			fileSource(diag)
			diag.License = license
		})
	}

	testCases := []struct {
		name     string
		snapshot *healthcheck.Snapshot
		want     []string
	}{
		{"empty cluster name", configSnapshot(all(haEnabled, noName), singleNode(clusterLicense())), []string{"CLUSTER_NO_NAME"}},
		{"entry license", configSnapshot(haEnabled, singleNode(entryLicense())), []string{"CLUSTER_NOT_LICENSED"}},
		{"entry license without a cluster name", configSnapshot(all(haEnabled, noName), singleNode(entryLicense())), []string{"CLUSTER_NOT_LICENSED"}},
		{"running cluster on one node", configSnapshot(haEnabled, singleNode(clusterLicense())), []string{
			"CLUSTER_GOSSIP_UNENCRYPTED", "CLUSTER_LRU_CACHE", "CLUSTER_SINGLE_NODE", "CLUSTER_BAD_ADVERTISE", "CLUSTER_CONFIG_WRITABLE",
		}},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			s := withUsers(tc.snapshot, 200_000)
			s.Config.Config.ClusterSettings.EnableGossipEncryption = new(false)
			s.Config.Config.ClusterSettings.AdvertiseAddress = new("127.0.0.1")
			s.Config.Config.ClusterSettings.ReadOnlyConfig = new(false)
			assert.ElementsMatch(t, tc.want, firingCodes(s))
		})
	}
}
