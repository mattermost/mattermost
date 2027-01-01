// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

// Package probes evaluates the probes of external services that every node runs.
package probes

import (
	"regexp"
	"slices"
	"strings"

	"github.com/mattermost/mattermost/server/public/model"
	"github.com/mattermost/mattermost/server/v8/platform/shared/healthcheck"
)

var urlCredentials = regexp.MustCompile(`([A-Za-z][A-Za-z0-9+.-]*://)[^\s/]+@`)

// Read returns one node's probe status and error. A status other than model.StatusOk or
// model.StatusFail means the node has no usable result, which leaves it out of the count.
type Read func(n *healthcheck.NodeSnapshot) (status, probeErr string)

// MaskURLCredentials removes URL userinfo from probe errors before they become finding details.
func MaskURLCredentials(s string) string {
	return urlCredentials.ReplaceAllString(s, "${1}****@")
}

// nodeErrors collects the nodes in one outcome and their errors.
type nodeErrors struct {
	hostnames, errs, nodeErrs []string
}

func (e *nodeErrors) add(hostname, err string) {
	e.hostnames = append(e.hostnames, hostname)
	e.errs = append(e.errs, err)
	e.nodeErrs = append(e.nodeErrs, hostname+": "+err)
}

// details names the nodes and their error, or each node's error when they differ.
func (e *nodeErrors) details(r healthcheck.Result) healthcheck.Result {
	err := e.errs[0]
	if len(slices.Compact(slices.Clone(e.errs))) > 1 {
		err = strings.Join(e.nodeErrs, "; ")
	}
	return r.WithDetail("nodes", strings.Join(e.hostnames, ", ")).WithDetail("error", err)
}

// Eval returns one cluster-wide result over every node that collected diagnostics. section is
// the probe's own diagnostics section: when it failed, the probe did not finish on that node.
// The result fires with messageID when every node that ran the probe fails and with partialID
// when only some do. Without a failure, a node whose probe did not finish makes the result
// unknown, naming those nodes and their error. Nodes that did not reply are left out; the
// cluster rules report them.
func Eval(s *healthcheck.Snapshot, section model.NodeSection, read Read, messageID, partialID string) healthcheck.Result {
	reported := 0
	var failed, notFinished nodeErrors
	for _, node := range s.Nodes() {
		if node.CollectErr != nil {
			continue
		}
		if _, err := node.SectionErr(section); err != nil {
			notFinished.add(node.Hostname, MaskURLCredentials(err.Error()))
			continue
		}

		status, probeErr := read(node)
		switch status {
		case model.StatusOk:
			reported++
		case model.StatusFail:
			reported++
			failed.add(node.Hostname, probeErr)
		}
	}

	switch {
	case len(failed.hostnames) > 0:
		id := messageID
		if len(failed.hostnames) < reported+len(notFinished.hostnames) {
			id = partialID
		}
		return failed.details(healthcheck.Firing(id))
	case len(notFinished.hostnames) > 0:
		return notFinished.details(healthcheck.Unknown(healthcheck.ReasonDiagnosticsFailed))
	case reported == 0:
		return healthcheck.Unknown(healthcheck.ReasonDiagnosticsUnavailable)
	}
	return healthcheck.Resolved()
}
