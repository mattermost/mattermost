// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

package probes

import (
	"errors"
	"testing"

	"github.com/mattermost/mattermost/server/public/model"
	"github.com/mattermost/mattermost/server/v8/platform/shared/healthcheck"
	"github.com/stretchr/testify/assert"
)

func TestEval(t *testing.T) {
	t.Parallel()

	type outcome struct {
		status, err string
		// sectionErr fails the probe's section, as when the probe did not finish.
		sectionErr error
		noReply    bool
	}
	pass := outcome{status: model.StatusOk}
	fail := func(err string) outcome { return outcome{status: model.StatusFail, err: err} }
	missing := outcome{status: model.StatusDisabled}
	notFinished := func(err string) outcome { return outcome{sectionErr: errors.New(err)} }
	noReply := outcome{noReply: true}

	eval := func(outcomes map[string]outcome) healthcheck.Result {
		var nodes []*healthcheck.NodeSnapshot
		for _, hostname := range []string{"app-3", "app-2", "app-1"} {
			o, ok := outcomes[hostname]
			switch {
			case !ok:
				continue
			case o.noReply:
				nodes = append(nodes, &healthcheck.NodeSnapshot{Hostname: hostname, CollectErr: healthcheck.ErrNodeNoReply})
				continue
			}
			diag := &model.SupportPacketDiagnostics{}
			diag.LDAP.Status, diag.LDAP.Error = o.status, o.err
			// Another probe's failed section must not affect this one.
			errs := model.SectionErrors{model.SectionLDAPProbe: nil, model.SectionSearchProbe: errors.New("search probe did not complete")}
			if o.sectionErr != nil {
				errs[model.SectionLDAPProbe] = o.sectionErr
			}
			nodes = append(nodes, &healthcheck.NodeSnapshot{Hostname: hostname, Diagnostics: &model.NodeDiagnostics{Diagnostics: diag, Errors: errs}})
		}
		read := func(n *healthcheck.NodeSnapshot) (string, string) {
			diag, _ := n.Diag()
			return diag.LDAP.Status, diag.LDAP.Error
		}
		return Eval(healthcheck.NewSnapshot(nodes), model.SectionLDAPProbe, read, "msg", "msg.partial")
	}
	diagnosticsFailed := healthcheck.Unknown(healthcheck.ReasonDiagnosticsFailed)

	testCases := []struct {
		name     string
		outcomes map[string]outcome
		want     healthcheck.Result
	}{
		{
			name:     "every node fails with the same error",
			outcomes: map[string]outcome{"app-1": fail("refused"), "app-2": fail("refused"), "app-3": fail("refused")},
			want:     healthcheck.Firing("msg").WithDetail("nodes", "app-1, app-2, app-3").WithDetail("error", "refused"),
		},
		{
			name:     "every node fails with different errors",
			outcomes: map[string]outcome{"app-1": fail("refused"), "app-2": fail("timeout"), "app-3": fail("refused")},
			want:     healthcheck.Firing("msg").WithDetail("nodes", "app-1, app-2, app-3").WithDetail("error", "app-1: refused; app-2: timeout; app-3: refused"),
		},
		{
			name:     "one node of three fails",
			outcomes: map[string]outcome{"app-1": pass, "app-2": fail("timeout"), "app-3": pass},
			want:     healthcheck.Firing("msg.partial").WithDetail("nodes", "app-2").WithDetail("error", "timeout"),
		},
		{
			name:     "a node without a result is left out of the count",
			outcomes: map[string]outcome{"app-1": missing, "app-2": fail("timeout"), "app-3": fail("timeout")},
			want:     healthcheck.Firing("msg").WithDetail("nodes", "app-2, app-3").WithDetail("error", "timeout"),
		},
		{
			name:     "every node passes",
			outcomes: map[string]outcome{"app-1": pass, "app-2": pass, "app-3": missing},
			want:     healthcheck.Resolved(),
		},
		{
			name:     "no node has a result",
			outcomes: map[string]outcome{"app-1": missing, "app-2": missing},
			want:     healthcheck.Unknown(healthcheck.ReasonDiagnosticsUnavailable),
		},
		{
			name: "no nodes",
			want: healthcheck.Unknown(healthcheck.ReasonDiagnosticsUnavailable),
		},
		{
			name:     "a node whose probe did not finish makes passing nodes unknown",
			outcomes: map[string]outcome{"app-1": pass, "app-2": notFinished("ldap: probe did not complete: context deadline exceeded"), "app-3": pass},
			want: diagnosticsFailed.WithDetail("nodes", "app-2").
				WithDetail("error", "ldap: probe did not complete: context deadline exceeded"),
		},
		{
			name:     "nodes whose probe did not finish with different errors",
			outcomes: map[string]outcome{"app-1": notFinished("ldap: probe panicked: boom"), "app-2": notFinished("ldap: probe did not complete: context deadline exceeded")},
			want: diagnosticsFailed.WithDetail("nodes", "app-1, app-2").
				WithDetail("error", "app-1: ldap: probe panicked: boom; app-2: ldap: probe did not complete: context deadline exceeded"),
		},
		{
			name:     "a failing node fires over a node whose probe did not finish",
			outcomes: map[string]outcome{"app-1": fail("refused"), "app-2": notFinished("ldap: probe did not complete: context deadline exceeded")},
			want:     healthcheck.Firing("msg.partial").WithDetail("nodes", "app-1").WithDetail("error", "refused"),
		},
		{
			name:     "a failed section hides the status the node left behind",
			outcomes: map[string]outcome{"app-1": {status: model.StatusFail, err: "stale", sectionErr: errors.New("ldap: probe panicked: boom")}},
			want:     diagnosticsFailed.WithDetail("nodes", "app-1").WithDetail("error", "ldap: probe panicked: boom"),
		},
		{
			name:     "URL credentials in a section error are masked",
			outcomes: map[string]outcome{"app-1": notFinished("ldap: probe panicked: dial ldap://admin:secret@ldap.example.com")},
			want:     diagnosticsFailed.WithDetail("nodes", "app-1").WithDetail("error", "ldap: probe panicked: dial ldap://****@ldap.example.com"),
		},
		{
			name:     "a node that did not reply is left out",
			outcomes: map[string]outcome{"app-1": pass, "app-2": noReply},
			want:     healthcheck.Resolved(),
		},
		{
			name:     "a node that did not reply does not make a failure partial",
			outcomes: map[string]outcome{"app-1": fail("refused"), "app-2": noReply},
			want:     healthcheck.Firing("msg").WithDetail("nodes", "app-1").WithDetail("error", "refused"),
		},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			assert.Equal(t, tc.want, eval(tc.outcomes))
		})
	}
}

func TestMaskURLCredentials(t *testing.T) {
	t.Parallel()

	for in, want := range map[string]string{
		"http://search.example.com:9200":                 "http://search.example.com:9200",
		"http://user:pass@search.example.com:9200":       "http://****@search.example.com:9200",
		"https://token@search.example.com":               "https://****@search.example.com",
		"https://user:p@ss@search.example.com/x@y":       "https://****@search.example.com/x@y",
		"https://user:password@push.example.com/version": "https://****@push.example.com/version",
		"https://user:p@ss@push.example.com/version":     "https://****@push.example.com/version",
		"a http://u:p@one.example.com b ftp://x@two":     "a http://****@one.example.com b ftp://****@two",
		"no url here, user@example.com":                  "no url here, user@example.com",
	} {
		assert.Equal(t, want, MaskURLCredentials(in), in)
	}
}
