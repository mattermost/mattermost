// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

package healthcheck

import (
	"errors"
	"testing"

	"github.com/mattermost/mattermost/server/public/model"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestNodeVersionParityLiveAndPacket(t *testing.T) {
	t.Parallel()

	liveNode := &NodeSnapshot{
		ClusterInfo: &model.ClusterInfo{
			Version: "10.4.0",
		},
		Diagnostics: &model.NodeDiagnostics{
			Diagnostics: &model.SupportPacketDiagnostics{},
			Errors:      model.SectionErrors{model.SectionServerSoftware: nil},
		},
	}
	liveNode.Diagnostics.Diagnostics.Server.Version = "10.4.0"

	packetNode := &NodeSnapshot{
		Diagnostics: &model.NodeDiagnostics{
			Diagnostics: &model.SupportPacketDiagnostics{},
			Errors:      model.SectionErrors{model.SectionServerSoftware: nil},
		},
	}
	packetNode.Diagnostics.Diagnostics.Server.Version = "10.4.0"

	liveVersion, liveOK := liveNode.NodeVersion()
	packetVersion, packetOK := packetNode.NodeVersion()

	require.True(t, liveOK)
	require.True(t, packetOK)
	require.Equal(t, liveVersion, packetVersion)
}

func TestNodeVersion(t *testing.T) {
	t.Parallel()

	diagNode := func(clusterInfo *model.ClusterInfo, version string) *NodeSnapshot {
		node := &NodeSnapshot{
			ClusterInfo: clusterInfo,
			Diagnostics: &model.NodeDiagnostics{
				Diagnostics: &model.SupportPacketDiagnostics{},
				Errors:      model.SectionErrors{model.SectionServerSoftware: nil},
			},
		}
		node.Diagnostics.Diagnostics.Server.Version = version
		return node
	}

	t.Run("live cluster answers from cluster info for every node", func(t *testing.T) {
		leader := diagNode(&model.ClusterInfo{Hostname: "node-2", Version: "11.2.0.12345"}, "11.1.0")
		leader.IsLeader = true
		snapshot := NewSnapshot([]*NodeSnapshot{
			{ClusterInfo: &model.ClusterInfo{Hostname: "node-1", Version: "11.2.0.12345"}},
			leader,
			{ClusterInfo: &model.ClusterInfo{Hostname: "node-3", Version: "11.2.0.12345"}},
		})

		for _, node := range snapshot.Nodes() {
			version, ok := node.NodeVersion()
			require.True(t, ok, node.ClusterInfo.Hostname)
			assert.Equal(t, "11.2.0", version, node.ClusterInfo.Hostname)
		}
	})

	t.Run("cluster info drops the build number", func(t *testing.T) {
		for gossip, expected := range map[string]string{
			"11.1.0.12345":             "11.1.0",
			"11.1.0.":                  "11.1.0",
			"11.1.0.my.branch-1234567": "11.1.0",
			"11.1.0":                   "11.1.0",
		} {
			node := &NodeSnapshot{ClusterInfo: &model.ClusterInfo{Version: gossip}}

			version, ok := node.NodeVersion()
			require.True(t, ok, gossip)
			assert.Equal(t, expected, version, gossip)
		}
	})

	t.Run("packet node answers from diagnostics", func(t *testing.T) {
		version, ok := diagNode(nil, "11.1.0").NodeVersion()
		require.True(t, ok)
		assert.Equal(t, "11.1.0", version)
	})

	t.Run("live standalone leader answers from diagnostics", func(t *testing.T) {
		leader := diagNode(nil, "11.1.0")
		leader.IsLeader = true

		version, ok := leader.NodeVersion()
		require.True(t, ok)
		assert.Equal(t, "11.1.0", version)
	})

	t.Run("cluster info without a version falls back to diagnostics", func(t *testing.T) {
		version, ok := diagNode(&model.ClusterInfo{Hostname: "node-1"}, "11.1.0").NodeVersion()
		require.True(t, ok)
		assert.Equal(t, "11.1.0", version)
	})

	t.Run("db-only node reports nothing", func(t *testing.T) {
		node := &NodeSnapshot{ClusterInfo: &model.ClusterInfo{Id: "id-3", Hostname: "node-3"}}

		_, ok := node.NodeVersion()
		require.False(t, ok)
	})
}

func TestBuildNodes(t *testing.T) {
	t.Parallel()

	reporting := func(hostname string, isLeader bool) *model.NodeDiagnostics {
		var diag model.SupportPacketDiagnostics
		diag.Server.Hostname = model.NewPointer(hostname)
		diag.Cluster.IsLeader = isLeader
		return &model.NodeDiagnostics{Diagnostics: &diag, Errors: model.SectionErrors{}}
	}
	leaders := func(set NodeSet) []string {
		var hostnames []string
		for _, node := range set.Nodes {
			if node.IsLeader {
				hostnames = append(hostnames, node.Hostname)
			}
		}
		return hostnames
	}

	t.Run("the node that reports is_leader leads, whichever node collected", func(t *testing.T) {
		set := BuildNodes([]CollectedNode{
			{Hostname: "node-1", Diagnostics: reporting("node-1", false), Collector: true},
			{Hostname: "node-2", Diagnostics: reporting("node-2", true)},
			{Hostname: "node-3", Diagnostics: reporting("node-3", false)},
		})

		assert.Equal(t, []string{"node-2"}, leaders(set))
		assert.Equal(t, "node-2", set.Leader.Hostname)
		assert.True(t, set.LeaderReported)
		assert.Equal(t, "node-1", set.ConfigSource.Hostname)
	})

	t.Run("the collector leads when no node reports is_leader", func(t *testing.T) {
		set := BuildNodes([]CollectedNode{
			{Hostname: "node-1", Diagnostics: reporting("node-1", false)},
			{Hostname: "node-2", Diagnostics: reporting("node-2", false), Collector: true},
			{Hostname: "node-3", CollectErr: ErrNodeNoReply},
		})

		assert.Equal(t, []string{"node-2"}, leaders(set))
		assert.False(t, set.LeaderReported)
		assert.Equal(t, "node-2", set.ConfigSource.Hostname)
	})

	t.Run("without a collector, the first node by hostname with diagnostics leads", func(t *testing.T) {
		set := BuildNodes([]CollectedNode{
			{Hostname: "node-3", Diagnostics: reporting("node-3", false)},
			{Hostname: "node-1", CollectErr: ErrNodeNoReply},
			{Hostname: "node-2", Diagnostics: reporting("node-2", false)},
		})

		assert.Equal(t, []string{"node-2"}, leaders(set))
		assert.False(t, set.LeaderReported)
		assert.Equal(t, "node-2", set.ConfigSource.Hostname)
	})

	t.Run("a collector without diagnostics does not lead", func(t *testing.T) {
		set := BuildNodes([]CollectedNode{
			{Hostname: "node-1", Collector: true},
			{Hostname: "node-2", Diagnostics: reporting("node-2", false)},
		})

		assert.Equal(t, []string{"node-2"}, leaders(set))
		assert.Equal(t, "node-1", set.ConfigSource.Hostname)
	})

	t.Run("no node leads when none has diagnostics", func(t *testing.T) {
		set := BuildNodes([]CollectedNode{
			{Hostname: "node-2"},
			{Hostname: "node-1", CollectErr: ErrNodeNoReply},
		})

		assert.Empty(t, leaders(set))
		assert.Nil(t, set.Leader)
		assert.Equal(t, "node-1", set.ConfigSource.Hostname)
	})

	t.Run("a node that failed keeps its error and no diagnostics", func(t *testing.T) {
		info := &model.ClusterInfo{Id: "id-2", Hostname: "node-2"}
		set := BuildNodes([]CollectedNode{
			{Hostname: "node-1", Diagnostics: reporting("node-1", true)},
			{Hostname: "node-2", ClusterInfo: info, CollectErr: ErrNodeNoReply},
		})

		require.Len(t, set.Nodes, 2)
		failed := set.Nodes[1]
		assert.Equal(t, "node-2", failed.Hostname)
		assert.Same(t, info, failed.ClusterInfo)
		assert.ErrorIs(t, failed.CollectErr, ErrNodeNoReply)
		assert.Nil(t, failed.Diagnostics)
		assert.False(t, failed.IsLeader)
		assert.NoError(t, set.Nodes[0].CollectErr)
	})

	t.Run("a node without a hostname takes it from its diagnostics", func(t *testing.T) {
		set := BuildNodes([]CollectedNode{{Diagnostics: reporting("host-a", false)}})

		require.Len(t, set.Nodes, 1)
		assert.Equal(t, "host-a", set.Nodes[0].Hostname)
		assert.True(t, set.Nodes[0].IsLeader)
	})

	t.Run("a node's own hostname wins over its diagnostics", func(t *testing.T) {
		set := BuildNodes([]CollectedNode{{Hostname: "10.0.0.1", Diagnostics: reporting("node-1", false)}})

		require.Len(t, set.Nodes, 1)
		assert.Equal(t, "10.0.0.1", set.Nodes[0].Hostname)
	})
}

func TestNodeSectionAvailability(t *testing.T) {
	t.Parallel()

	nodeErr := errors.New("probe failed")
	node := &NodeSnapshot{
		Diagnostics: &model.NodeDiagnostics{
			Diagnostics: &model.SupportPacketDiagnostics{},
			Errors: model.SectionErrors{
				model.SectionLDAPProbe: nil,
				model.SectionSAMLProbe: nodeErr,
			},
		},
	}

	require.True(t, node.Has(model.SectionLDAPProbe))
	require.False(t, node.Has(model.SectionSAMLProbe))
	ok, err := node.SectionErr(model.SectionSAMLProbe)
	require.True(t, ok)
	require.Equal(t, nodeErr, err)

	_, ok = node.SectionDiag(model.SectionLDAPProbe)
	assert.True(t, ok)
	_, ok = node.SectionDiag(model.SectionSAMLProbe)
	assert.False(t, ok)
	_, ok = node.SectionDiag(model.SectionSMTPProbe)
	assert.True(t, ok, "an absent section entry counts as clean")
	_, ok = (&NodeSnapshot{CollectErr: ErrNodeNoReply}).SectionDiag(model.SectionLDAPProbe)
	assert.False(t, ok)
}

func TestNodeSectionErrUncoveredNodeReportsAbsent(t *testing.T) {
	t.Parallel()

	node := &NodeSnapshot{}

	ok, err := node.SectionErr(model.SectionLDAPProbe)
	require.False(t, ok)
	require.NoError(t, err)
	require.False(t, node.Has(model.SectionLDAPProbe))
}
