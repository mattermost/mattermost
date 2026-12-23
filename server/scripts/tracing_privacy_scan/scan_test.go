// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

package main

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

const (
	cleanExport = `{"resourceSpans":[{"scopeSpans":[{"spans":[{"name":"GET /api","attributes":[{"key":"mattermost.span.site","value":{"stringValue":"http.api"}},{"key":"id","value":{"stringValue":"canary"}}]}]}]}]}`
	leakExport  = `{"resourceSpans":[{"scopeSpans":[{"spans":[{"name":"GET /api","attributes":[{"key":"mattermost.span.site","value":{"stringValue":"http.api"}},{"key":"text","value":{"stringValue":"a MARKER b"}}]}]}]}]}`
	nameExport  = `{"resourceSpans":[{"scopeSpans":[{"spans":[{"name":"GET /marker"}]}]}]}`
	idExport    = `{"resourceSpans":[{"scopeSpans":[{"spans":[{"name":"GET /api","attributes":[{"key":"mattermost.span.site","value":{"stringValue":"http.api"}},{"key":"id","value":{"stringValue":"canary"}},{"key":"user_id","value":{"stringValue":"the-user"}}]}]}]}]}`
	wrongExport = `{"resourceSpans":[{"scopeSpans":[{"spans":[{"name":"GET /api","attributes":[{"key":"user_id","value":{"stringValue":"the-user"}},{"key":"text","value":{"stringValue":"the-user"}}],"status":{"message":"the-user"}}]}]}]}`
	bothExport  = `{"resourceSpans":[{"resource":{"attributes":[{"key":"host","value":{"stringValue":"the-user"}}]},"scopeSpans":[{"spans":[{"name":"GET /api","attributes":[{"key":"user_id","value":{"stringValue":"the-user"}}]}]}]}]}`
	outerExport = `{"resourceSpans":[{"resource":{"attributes":[{"key":"host","value":{"stringValue":"marker"}}]}}]}`
)

func TestScan(t *testing.T) {
	secrets := []secret{{label: "the message", value: "marker"}, {label: "the password", value: "password"}}
	for name, tc := range map[string]struct {
		traces string
		leaks  []string
		err    string
	}{
		"clean":                {traces: cleanExport + "\n\n"},
		"empty":                {err: "the trace file has no spans"},
		"no canary":            {traces: nameExport, leaks: []string{"the message in the name of a unknown span"}, err: "the trace file doesn't have the ID of a request that the scan sent"},
		"leak in an attribute": {traces: cleanExport + "\n" + leakExport, leaks: []string{"the message in attribute text of a http.api span"}, err: "private data in traces: 1 leaks"},
		"leak outside a span":  {traces: cleanExport + "\n" + outerExport, leaks: []string{"the message outside a span"}, err: "private data in traces: 1 leaks"},
		"broken file":          {traces: "{", err: "failed to read the traces: unexpected end of JSON input"},
	} {
		t.Run(name, func(t *testing.T) {
			res, err := scan([]byte(tc.traces), secrets, "canary", []string{"http.api"})
			assert.Equal(t, tc.leaks, res.Leaks)
			if tc.err == "" {
				require.NoError(t, err)
				assert.Equal(t, 1, res.Sites["http.api"])
				return
			}
			require.EqualError(t, err, tc.err)
		})
	}
}

func TestScanCoverage(t *testing.T) {
	_, err := scan([]byte(cleanExport), nil, "", nil)
	require.EqualError(t, err, "no response had a trace ID")

	_, err = scan([]byte(cleanExport), nil, "canary", []string{"http.api", "plugin.hook", "job"})
	require.EqualError(t, err, "no spans of these kinds: plugin.hook, job")
}

func TestScanIDs(t *testing.T) {
	for name, tc := range map[string]struct {
		traces     string
		includeIDs bool
		leaks      []string
		missing    []string
		err        string
	}{
		"on, in its attribute":  {traces: idExport, includeIDs: true},
		"on, missing":           {traces: cleanExport, includeIDs: true, missing: []string{"the user in attribute user_id"}, err: "expected values not in traces: 1"},
		"on, also elsewhere":    {traces: idExport + "\n" + wrongExport, includeIDs: true, leaks: []string{"the user in attribute text of a unknown span", "the user in field status of a unknown span"}, err: "private data in traces: 2 leaks"},
		"on, also outside":      {traces: idExport + "\n" + bothExport, includeIDs: true, leaks: []string{"the user outside a span"}, err: "private data in traces: 1 leaks"},
		"off, absent":           {traces: cleanExport},
		"off, in its attribute": {traces: idExport, leaks: []string{"the user in attribute user_id of a http.api span"}, err: "private data in traces: 1 leaks"},
	} {
		t.Run(name, func(t *testing.T) {
			s := &seeder{includeIDs: tc.includeIDs}
			s.rememberID("the user", "the-user", "user_id")
			res, err := scan([]byte(tc.traces), s.secrets, "canary", nil)
			assert.Equal(t, tc.leaks, res.Leaks)
			assert.Equal(t, tc.missing, res.Missing)
			if tc.err == "" {
				require.NoError(t, err)
				return
			}
			require.EqualError(t, err, tc.err)
		})
	}
}

func TestReport(t *testing.T) {
	report := result{Spans: 1, Sites: map[string]int{"a": 1}}.report([]string{"a", "b"}, true, nil)
	assert.Contains(t, report, "Passed")
	assert.Contains(t, report, "`IncludeUserAndSessionIDs`: `true`")
	assert.Contains(t, report, "| `a` | 1 |")
	assert.Contains(t, report, "| `b` | **not exercised** |")
}
