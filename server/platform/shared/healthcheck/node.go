// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

package healthcheck

import (
	"cmp"
	"errors"
	"slices"
	"strings"

	"github.com/mattermost/mattermost/server/public/model"
)

// ErrNodeNoReply marks a node whose diagnostics were not collected in time.
var ErrNodeNoReply = errors.New("the node did not reply in time")

type NodeSnapshot struct {
	Hostname    string
	IsLeader    bool
	ClusterInfo *model.ClusterInfo
	Diagnostics *model.NodeDiagnostics
	// CollectErr is set when the node's diagnostics could not be collected, in which case
	// Diagnostics is nil. It is ErrNodeNoReply.
	CollectErr error
}

// CollectedNode is what a live check or a Support Packet knows about one node: its diagnostics,
// or the error that kept them from being collected.
type CollectedNode struct {
	// Hostname may be empty for a standalone node; it is then taken from the diagnostics.
	Hostname    string
	ClusterInfo *model.ClusterInfo
	Diagnostics *model.NodeDiagnostics
	CollectErr  error
	// Collector marks the node that collected: the local node of a live check, or the node that
	// generated a packet. Packets that do not record it have no collector.
	Collector bool
}

// NodeSet is the snapshot's nodes as BuildNodes returns them.
type NodeSet struct {
	// Nodes are sorted by hostname.
	Nodes []*NodeSnapshot
	// Leader is nil only when no node has diagnostics.
	Leader *NodeSnapshot
	// LeaderReported is false when no node's diagnostics report is_leader, so Leader stands in.
	LeaderReported bool
	// ConfigSource is the node whose configuration the snapshot reads: the collector, or the
	// leader when no collector is known.
	ConfigSource *NodeSnapshot
}

// BuildNodes turns what was collected from each node into the snapshot's nodes, with the same
// rules for live and offline snapshots. The leader is the node whose own diagnostics report
// is_leader, else the collector, else the first node by hostname with diagnostics. A node
// without diagnostics never leads.
func BuildNodes(collected []CollectedNode) NodeSet {
	set := NodeSet{Nodes: make([]*NodeSnapshot, 0, len(collected))}
	var collector *NodeSnapshot
	for _, c := range collected {
		node := &NodeSnapshot{
			Hostname:    c.Hostname,
			ClusterInfo: c.ClusterInfo,
			Diagnostics: c.Diagnostics,
			CollectErr:  c.CollectErr,
		}
		if diag, ok := node.Diag(); ok && node.Hostname == "" {
			node.Hostname = model.SafeDereference(diag.Server.Hostname)
		}
		if c.Collector {
			collector = node
		}
		set.Nodes = append(set.Nodes, node)
	}
	slices.SortStableFunc(set.Nodes, func(a, b *NodeSnapshot) int { return cmp.Compare(a.Hostname, b.Hostname) })

	set.Leader, set.LeaderReported = selectLeader(set.Nodes, collector)
	if set.Leader != nil {
		set.Leader.IsLeader = true
	}

	set.ConfigSource = cmp.Or(collector, set.Leader)
	// With no diagnostics anywhere, a packet's config file may still be readable.
	if set.ConfigSource == nil && len(set.Nodes) > 0 {
		set.ConfigSource = set.Nodes[0]
	}
	return set
}

func selectLeader(nodes []*NodeSnapshot, collector *NodeSnapshot) (leader *NodeSnapshot, reported bool) {
	for _, node := range nodes {
		if diag, ok := node.Diag(); ok && diag.Cluster.IsLeader {
			return node, true
		}
	}
	if _, ok := collector.Diag(); ok {
		return collector, false
	}
	for _, node := range nodes {
		if _, ok := node.Diag(); ok {
			return node, false
		}
	}
	return nil, false
}

func (n *NodeSnapshot) Diag() (*model.SupportPacketDiagnostics, bool) {
	if n == nil || n.Diagnostics == nil || n.Diagnostics.Diagnostics == nil {
		return nil, false
	}

	return n.Diagnostics.Diagnostics, true
}

// NodeVersion prefers cluster info so a live snapshot, where a node that did not reply has no
// diagnostics, reads every node's version from the same source. Gossip appends the build
// number, which packets lack, so it is dropped to keep live and offline results equal.
func (n *NodeSnapshot) NodeVersion() (string, bool) {
	if n != nil && n.ClusterInfo != nil && n.ClusterInfo.Version != "" {
		return releaseVersion(n.ClusterInfo.Version), true
	}
	if diag, ok := n.Diag(); ok && diag.Server.Version != "" && n.sectionOK(model.SectionServerSoftware) {
		return diag.Server.Version, true
	}

	return "", false
}

// releaseVersion cuts a gossip version like 11.1.0.12345 down to 11.1.0. Build numbers can
// contain dots, so it keeps the first three parts rather than trimming the last one.
func releaseVersion(gossip string) string {
	parts := strings.SplitN(gossip, ".", 4)
	if len(parts) < 4 {
		return gossip
	}

	return strings.Join(parts[:3], ".")
}

// SectionDiag returns the node's diagnostics, or ok=false when they were not collected or section recorded an error.
func (n *NodeSnapshot) SectionDiag(section model.NodeSection) (*model.SupportPacketDiagnostics, bool) {
	if !n.sectionOK(section) {
		return nil, false
	}

	return n.Diag()
}

// An absent section entry counts as clean; only a recorded error makes its data unusable.
func (n *NodeSnapshot) sectionOK(section model.NodeSection) bool {
	_, err := n.SectionErr(section)
	return err == nil
}

func (n *NodeSnapshot) Has(section model.NodeSection) bool {
	ok, err := n.SectionErr(section)
	return ok && err == nil
}

func (n *NodeSnapshot) SectionErr(section model.NodeSection) (bool, error) {
	if n == nil || n.Diagnostics == nil || n.Diagnostics.Errors == nil {
		return false, nil
	}

	err, ok := n.Diagnostics.Errors[section]
	return ok, err
}
