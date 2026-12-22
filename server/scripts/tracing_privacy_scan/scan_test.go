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
	outerExport = `{"resourceSpans":[{"resource":{"attributes":[{"key":"host","value":{"stringValue":"marker"}}]}}]}`
)

func TestScan(t *testing.T) {
	secrets := []secret{{"the message", "marker"}, {"the password", "password"}}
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
			res, err := scan([]byte(tc.traces), secrets, "canary")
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

func TestReport(t *testing.T) {
	report := result{Spans: 1, Sites: map[string]int{"a": 1}}.report([]string{"a", "b"}, nil)
	assert.Contains(t, report, "Passed")
	assert.Contains(t, report, "| `a` | 1 |")
	assert.Contains(t, report, "| `b` | **not exercised** |")
}
