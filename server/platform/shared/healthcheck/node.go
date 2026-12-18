// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

package healthcheck

import (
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

// Unavailable is the unknown result of a rule that cannot use section's data. When the section
// recorded an error, the result says collection failed and carries the error as its error
// detail; otherwise, as for a missing field, it says the data was not reported.
func (n *NodeSnapshot) Unavailable(section model.NodeSection) Result {
	if _, err := n.SectionErr(section); err != nil {
		return Unknown(ReasonDiagnosticsFailed).WithDetail("error", err.Error())
	}
	return Unknown(ReasonDiagnosticsUnavailable)
}

// Plugins returns the plugins installed on the node. ok is false when the node did not report
// them: it did not reply, its build predates per-node plugin lists, its plugins are off, or
// collecting them, or in a Support Packet reading its plugins.json, failed.
func (n *NodeSnapshot) Plugins() (plugins []model.NodePlugin, ok bool) {
	if !n.Has(model.SectionNodePlugins) {
		return nil, false
	}

	return n.Diagnostics.Plugins, true
}

// Plugin returns the plugin with id from the node's plugin list. ok is false when the node did
// not report its plugins or does not have that plugin installed.
func (n *NodeSnapshot) Plugin(id string) (model.NodePlugin, bool) {
	plugins, _ := n.Plugins()
	i := slices.IndexFunc(plugins, func(p model.NodePlugin) bool { return p.ID == id })
	if i < 0 {
		return model.NodePlugin{}, false
	}
	return plugins[i], true
}

func (n *NodeSnapshot) SectionErr(section model.NodeSection) (bool, error) {
	if n == nil || n.Diagnostics == nil || n.Diagnostics.Errors == nil {
		return false, nil
	}

	err, ok := n.Diagnostics.Errors[section]
	return ok, err
}
