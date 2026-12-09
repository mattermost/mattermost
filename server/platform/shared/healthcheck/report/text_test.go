// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

package report

import (
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestSplitText(t *testing.T) {
	text := func(s string) segment { return segment{segmentText, s} }
	code := func(s string) segment { return segment{segmentCode, s} }
	link := func(s string) segment { return segment{segmentURL, s} }

	for _, tc := range []struct {
		in   string
		want []segment
	}{
		{"", nil},
		{"plain text", []segment{text("plain text")}},
		{"Set `ClusterSettings.Enable` to false.", []segment{text("Set "), code("ClusterSettings.Enable"), text(" to false.")}},
		{"`a` and `b`", []segment{code("a"), text(" and "), code("b")}},
		{"run `mmctl config set ClusterSettings.Enable false`", []segment{text("run "), code("mmctl config set ClusterSettings.Enable false")}},

		{"a lone ` backtick", []segment{text("a lone ` backtick")}},
		{"`a` then a lone `", []segment{code("a"), text(" then a lone `")}},
		{"empty `` span", []segment{text("empty `` span")}},
		{"no span `across\nlines`", []segment{text("no span `across\nlines`")}},
		{"no span `across\r\nlines`", []segment{text("no span `across\r\nlines`")}},

		{"see https://docs.mattermost.com/a_b.html.", []segment{text("see "), link("https://docs.mattermost.com/a_b.html"), text(".")}},
		{"(http://push.example.com:8066/x?y=1&z=2), then", []segment{text("("), link("http://push.example.com:8066/x?y=1&z=2"), text("), then")}},
		{"see https://docs.example.com/guide_(Linux).", []segment{text("see "), link("https://docs.example.com/guide_(Linux)"), text(".")}},
		{"(see https://docs.example.com/guide_(Linux))", []segment{text("(see "), link("https://docs.example.com/guide_(Linux)"), text(")")}},
		{"listening on http://[::1]:8065.", []segment{text("listening on "), link("http://[::1]:8065"), text(".")}},
		{"at http://[::1]", []segment{text("at "), link("http://[::1]")}},
		{"uses http://, not https://.", []segment{text("uses http://, not https://.")}},
		{"https://a.example.com and https://b.example.com", []segment{link("https://a.example.com"), text(" and "), link("https://b.example.com")}},
		{"見る https://example.com/x。", []segment{text("見る "), link("https://example.com/x"), text("。")}},
		{"ftp://example.com and mailto:a@example.com", []segment{text("ftp://example.com and mailto:a@example.com")}},
		{"set `https://push.mattermost.com` here", []segment{text("set "), code("https://push.mattermost.com"), text(" here")}},
		{"<a href=\"https://x.example.com\">", []segment{text("<a href=\""), link("https://x.example.com"), text("\">")}},
	} {
		assert.Equal(t, tc.want, splitText(tc.in), tc.in)
	}
}

func TestMarkdownText(t *testing.T) {
	for in, want := range map[string]string{
		"plain text":                      "plain text",
		"Set `ClusterSettings.Enable`.":   "Set `ClusterSettings.Enable`.",
		"`*not bold*` but *escaped*":      "`*not bold*` but \\*escaped\\*",
		"a lone ` backtick":               "a lone \\` backtick",
		"`@all` is inert, and so is @all": "`@all` is inert, and so is `@all`",
		"- `x` is not a list":             "\\- `x` is not a list",
		"`- x` is code":                   "`- x` is code",
		"line one\n`code`\nline two":      "line one `code` line two",
		"see https://x.example.com/a_b.":  "see https://x.example.com/a_b.",
	} {
		assert.Equal(t, want, markdownText(in), in)
	}
}
