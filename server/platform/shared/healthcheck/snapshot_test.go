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

func TestNodesStandaloneAndClusterShapes(t *testing.T) {
	t.Parallel()

	standalone := &Snapshot{
		nodes: []*NodeSnapshot{
			{
				Hostname:    "standalone",
				IsLeader:    true,
				ClusterInfo: nil,
				Diagnostics: &model.NodeDiagnostics{
					Diagnostics: &model.SupportPacketDiagnostics{},
					Errors:      model.SectionErrors{model.SectionServerSoftware: nil},
				},
			},
		},
	}

	nodes := standalone.Nodes()
	require.Len(t, nodes, 1)
	require.Nil(t, nodes[0].ClusterInfo)

	cluster := &Snapshot{
		nodes: []*NodeSnapshot{
			{Hostname: "node-1", IsLeader: true, ClusterInfo: &model.ClusterInfo{Hostname: "node-1"}, Diagnostics: &model.NodeDiagnostics{Diagnostics: &model.SupportPacketDiagnostics{}, Errors: model.SectionErrors{model.SectionServerSoftware: nil}}},
			{Hostname: "node-2", IsLeader: false, ClusterInfo: &model.ClusterInfo{Hostname: "node-2"}, Diagnostics: &model.NodeDiagnostics{Diagnostics: &model.SupportPacketDiagnostics{}, Errors: model.SectionErrors{model.SectionServerSoftware: nil}}},
			{Hostname: "node-3", IsLeader: false, ClusterInfo: &model.ClusterInfo{Hostname: "node-3"}, Diagnostics: &model.NodeDiagnostics{Diagnostics: &model.SupportPacketDiagnostics{}, Errors: model.SectionErrors{model.SectionServerSoftware: nil}}},
		},
	}

	clusterNodes := cluster.Nodes()
	require.Len(t, clusterNodes, 3)
	leaderCount := 0
	for _, node := range clusterNodes {
		if node.IsLeader {
			leaderCount++
		}
	}
	require.Equal(t, 1, leaderCount)
}

func TestSnapshotSectionAvailability(t *testing.T) {
	t.Parallel()

	workspaceErr := errors.New("jobs failed")
	snapshot := &Snapshot{
		Sections: map[model.WorkspaceSection]error{
			model.SectionConfig: nil,
			model.SectionJobs:   workspaceErr,
		},
	}

	require.True(t, snapshot.Has(model.SectionConfig))
	require.False(t, snapshot.Has(model.SectionJobs))
	ok, err := snapshot.SectionErr(model.SectionJobs)
	require.True(t, ok)
	require.Equal(t, workspaceErr, err)
}

func TestLeader(t *testing.T) {
	t.Parallel()

	t.Run("returns the leader node", func(t *testing.T) {
		leader := &NodeSnapshot{Hostname: "node-2", IsLeader: true}
		snapshot := &Snapshot{nodes: []*NodeSnapshot{
			{Hostname: "node-1"},
			leader,
			{Hostname: "node-3"},
		}}

		got, ok := snapshot.Leader()
		require.True(t, ok)
		require.Same(t, leader, got)
	})

	t.Run("no leader", func(t *testing.T) {
		snapshot := &Snapshot{nodes: []*NodeSnapshot{{Hostname: "node-1"}}}
		_, ok := snapshot.Leader()
		require.False(t, ok)
	})
}

func TestNewSnapshotCopiesNodes(t *testing.T) {
	t.Parallel()

	leader := &NodeSnapshot{Hostname: "node-1", IsLeader: true}
	original := []*NodeSnapshot{
		leader,
		{Hostname: "node-2"},
	}

	snapshot := NewSnapshot(original)
	nodes := snapshot.Nodes()
	require.Len(t, nodes, 2)
	gotLeader, ok := snapshot.Leader()
	require.True(t, ok)
	require.Same(t, leader, gotLeader)

	original[0] = &NodeSnapshot{Hostname: "mutated", IsLeader: false}

	nodes = snapshot.Nodes()
	require.Len(t, nodes, 2)
	require.Equal(t, "node-1", nodes[0].Hostname)
	gotLeader, ok = snapshot.Leader()
	require.True(t, ok)
	require.Equal(t, "node-1", gotLeader.Hostname)
}

func TestNewSnapshotSortsNodesByHostname(t *testing.T) {
	t.Parallel()

	original := []*NodeSnapshot{
		{Hostname: "node-3"},
		{Hostname: "node-1", IsLeader: true},
		{Hostname: "node-2"},
	}

	snapshot := NewSnapshot(original)
	hostnames := make([]string, 0, len(original))
	for _, node := range snapshot.Nodes() {
		hostnames = append(hostnames, node.Hostname)
	}
	require.Equal(t, []string{"node-1", "node-2", "node-3"}, hostnames)
	require.Equal(t, "node-3", original[0].Hostname, "the caller's slice is left as it was")

	leader, ok := snapshot.Leader()
	require.True(t, ok)
	require.Equal(t, "node-1", leader.Hostname)
}

func TestSnapshotHostnames(t *testing.T) {
	t.Parallel()

	replied := &model.NodeDiagnostics{Diagnostics: &model.SupportPacketDiagnostics{}}

	testCases := []struct {
		name      string
		config    *model.SupportPacketConfig
		configErr error
		nodes     []*NodeSnapshot
		expected  []string
	}{
		{
			name:     "standalone node",
			config:   clusterConfig(false),
			nodes:    []*NodeSnapshot{{Hostname: "mm.example.com", Diagnostics: replied}},
			expected: []string{"mm.example.com"},
		},
		{
			name:   "every cluster node replied",
			config: clusterConfig(true),
			nodes: []*NodeSnapshot{
				{Hostname: "app-2", ClusterInfo: &model.ClusterInfo{Hostname: "app-2"}, Diagnostics: replied},
				{Hostname: "app-1", ClusterInfo: &model.ClusterInfo{Hostname: "app-1"}, Diagnostics: replied},
			},
			expected: []string{"app-1", "app-2"},
		},
		{
			name:   "a node that did not reply may be listed by its discovery address",
			config: clusterConfig(true),
			nodes: []*NodeSnapshot{
				{Hostname: "app-1", ClusterInfo: &model.ClusterInfo{Hostname: "app-1"}, Diagnostics: replied},
				{Hostname: "10.0.0.5:8075", ClusterInfo: &model.ClusterInfo{Hostname: "10.0.0.5:8075"}, CollectErr: ErrNodeNoReply},
			},
		},
		{
			name:  "a node without a hostname",
			nodes: []*NodeSnapshot{{Diagnostics: replied}},
		},
		{
			name:   "clustering on but the cluster could not be listed",
			config: clusterConfig(true),
			nodes:  []*NodeSnapshot{{Hostname: "app-1", Diagnostics: replied}},
		},
		{
			name:   "clustering on and licensed but the cluster could not be listed",
			config: clusterConfig(true),
			nodes:  []*NodeSnapshot{{Hostname: "app-1", IsLeader: true, Diagnostics: licensedDiagnostics(true)}},
		},
		{
			name:     "clustering on without a Cluster license, so the cluster never starts",
			config:   clusterConfig(true),
			nodes:    []*NodeSnapshot{{Hostname: "mm.example.com", IsLeader: true, Diagnostics: licensedDiagnostics(false)}},
			expected: []string{"mm.example.com"},
		},
		{
			name:      "the config section failed so clustering is unknown",
			config:    clusterConfig(true),
			configErr: errors.New("config unavailable"),
			nodes:     []*NodeSnapshot{{Hostname: "app-1", Diagnostics: replied}},
		},
		{
			name:  "the config section is missing so clustering is unknown",
			nodes: []*NodeSnapshot{{Hostname: "app-1", Diagnostics: replied}},
		},
		{
			name:   "clustering is not set in the config",
			config: &model.SupportPacketConfig{Config: &model.Config{}},
			nodes:  []*NodeSnapshot{{Hostname: "app-1", Diagnostics: replied}},
		},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			s := NewSnapshot(tc.nodes)
			s.Config = tc.config
			s.Sections = map[model.WorkspaceSection]error{model.SectionConfig: tc.configErr}
			require.Equal(t, tc.expected, s.Hostnames())
		})
	}

	require.Empty(t, (*Snapshot)(nil).Hostnames())
}

func clusterConfig(enabled bool) *model.SupportPacketConfig {
	cfg := &model.Config{}
	cfg.ClusterSettings.Enable = model.NewPointer(enabled)
	return &model.SupportPacketConfig{Config: cfg}
}

func licensedDiagnostics(cluster bool) *model.NodeDiagnostics {
	return &model.NodeDiagnostics{Diagnostics: &model.SupportPacketDiagnostics{
		License: model.SupportPacketLicense{SkuShortName: model.LicenseShortSkuProfessional, Features: &model.Features{Cluster: model.NewPointer(cluster)}},
	}}
}

func TestNewCollectedSnapshot(t *testing.T) {
	t.Parallel()

	reporting := func(hostname string, isLeader bool) *model.NodeDiagnostics {
		var diag model.SupportPacketDiagnostics
		diag.Server.Hostname = model.NewPointer(hostname)
		diag.Cluster.IsLeader = isLeader
		return &model.NodeDiagnostics{Diagnostics: &diag, Errors: model.SectionErrors{}}
	}
	leaders := func(s *Snapshot) []string {
		var hostnames []string
		for _, node := range s.Nodes() {
			if node.IsLeader {
				hostnames = append(hostnames, node.Hostname)
			}
		}
		return hostnames
	}

	t.Run("the node that reports is_leader leads, whichever node collected", func(t *testing.T) {
		collector := &NodeSnapshot{Hostname: "node-1", Diagnostics: reporting("node-1", false)}
		s := NewCollectedSnapshot([]*NodeSnapshot{
			collector,
			{Hostname: "node-2", Diagnostics: reporting("node-2", true)},
			{Hostname: "node-3", Diagnostics: reporting("node-3", false)},
		}, collector)

		assert.Equal(t, []string{"node-2"}, leaders(s))
	})

	t.Run("the collector leads when no node reports is_leader", func(t *testing.T) {
		collector := &NodeSnapshot{Hostname: "node-2", Diagnostics: reporting("node-2", false)}
		s := NewCollectedSnapshot([]*NodeSnapshot{
			{Hostname: "node-1", Diagnostics: reporting("node-1", false)},
			collector,
			{Hostname: "node-3", CollectErr: ErrNodeNoReply},
		}, collector)

		assert.Equal(t, []string{"node-2"}, leaders(s))
	})

	t.Run("without a collector, the first node by hostname with diagnostics leads", func(t *testing.T) {
		s := NewCollectedSnapshot([]*NodeSnapshot{
			{Hostname: "node-3", Diagnostics: reporting("node-3", false)},
			{Hostname: "node-1", CollectErr: ErrNodeNoReply},
			{Hostname: "node-2", Diagnostics: reporting("node-2", false)},
		}, nil)

		assert.Equal(t, []string{"node-2"}, leaders(s))
	})

	t.Run("a collector without diagnostics does not lead", func(t *testing.T) {
		collector := &NodeSnapshot{Hostname: "node-1"}
		s := NewCollectedSnapshot([]*NodeSnapshot{
			collector,
			{Hostname: "node-2", Diagnostics: reporting("node-2", false)},
		}, collector)

		assert.Equal(t, []string{"node-2"}, leaders(s))
	})

	t.Run("no node leads when none has diagnostics", func(t *testing.T) {
		s := NewCollectedSnapshot([]*NodeSnapshot{
			{Hostname: "node-2"},
			{Hostname: "node-1", CollectErr: ErrNodeNoReply},
		}, nil)

		_, ok := s.Leader()
		assert.False(t, ok)
	})

	t.Run("a node that failed keeps its error and no diagnostics", func(t *testing.T) {
		info := &model.ClusterInfo{Id: "id-2", Hostname: "node-2"}
		s := NewCollectedSnapshot([]*NodeSnapshot{
			{Hostname: "node-1", Diagnostics: reporting("node-1", true)},
			{Hostname: "node-2", ClusterInfo: info, CollectErr: ErrNodeNoReply},
		}, nil)

		nodes := s.Nodes()
		require.Len(t, nodes, 2)
		failed := nodes[1]
		assert.Equal(t, "node-2", failed.Hostname)
		assert.Same(t, info, failed.ClusterInfo)
		assert.ErrorIs(t, failed.CollectErr, ErrNodeNoReply)
		assert.Nil(t, failed.Diagnostics)
		assert.False(t, failed.IsLeader)
		assert.NoError(t, nodes[0].CollectErr)
	})

	t.Run("a node without a hostname takes it from its diagnostics", func(t *testing.T) {
		s := NewCollectedSnapshot([]*NodeSnapshot{{Diagnostics: reporting("host-a", false)}}, nil)

		nodes := s.Nodes()
		require.Len(t, nodes, 1)
		assert.Equal(t, "host-a", nodes[0].Hostname)
		assert.True(t, nodes[0].IsLeader)
	})

	t.Run("a node's own hostname wins over its diagnostics", func(t *testing.T) {
		s := NewCollectedSnapshot([]*NodeSnapshot{{Hostname: "10.0.0.1", Diagnostics: reporting("node-1", false)}}, nil)

		nodes := s.Nodes()
		require.Len(t, nodes, 1)
		assert.Equal(t, "10.0.0.1", nodes[0].Hostname)
	})
}
