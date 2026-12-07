// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

package model

import (
	"strings"
	"testing"
	"text/template"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestHealthFindingRender(t *testing.T) {
	text := RuleText{
		TitleID:       "health.rule.title",
		RemediationID: "health.rule.remediation",
		DocsURL:       "https://mattermost.com/pl/health-doc",
		ConsolePath:   "/admin_console/environment/web_server",
	}

	t.Run("nil receiver returns nil", func(t *testing.T) {
		var f *HealthFinding
		require.Nil(t, f.Render(nil, text))
	})

	t.Run("populates rendered fields from a translate func", func(t *testing.T) {
		f := &HealthFinding{
			State:     "firing",
			MessageID: "health.rule.message",
			Details:   map[string]string{"host": "node-1"},
		}
		translate := func(id string, args ...any) string {
			if len(args) > 0 {
				return id + ":" + args[0].(map[string]any)["host"].(string)
			}
			return id + ":noargs"
		}

		rendered := f.Render(translate, text)

		require.NotNil(t, rendered)
		assert.Equal(t, "health.rule.title:node-1", rendered.Title)
		assert.Equal(t, "health.rule.remediation:node-1", rendered.Remediation)
		assert.Equal(t, "health.rule.message:node-1", rendered.Message)
		assert.Equal(t, "https://mattermost.com/pl/health-doc", rendered.DocsURL)
		assert.Equal(t, "/admin_console/environment/web_server", rendered.ConsolePath)
	})

	t.Run("links are copied untranslated even without a translate func", func(t *testing.T) {
		rendered := (&HealthFinding{State: "firing"}).Render(nil, text)

		assert.Equal(t, "https://mattermost.com/pl/health-doc", rendered.DocsURL)
		assert.Equal(t, "/admin_console/environment/web_server", rendered.ConsolePath)
	})

	t.Run("no details passes no args to the translate func", func(t *testing.T) {
		f := &HealthFinding{MessageID: "health.rule.message"}
		translate := func(id string, args ...any) string {
			if len(args) > 0 {
				return id + ":withargs"
			}
			return id + ":noargs"
		}

		rendered := f.Render(translate, text)

		assert.Equal(t, "health.rule.message:noargs", rendered.Message)
	})

	t.Run("nil translate func falls back to the raw ids", func(t *testing.T) {
		f := &HealthFinding{
			State:     "firing",
			MessageID: "health.rule.message",
			Details:   map[string]string{"host": "node-1"},
		}

		rendered := f.Render(nil, text)

		assert.Equal(t, "health.rule.title", rendered.Title)
		assert.Equal(t, "health.rule.remediation", rendered.Remediation)
		assert.Equal(t, "health.rule.message", rendered.Message)
	})

	t.Run("empty ids render as empty strings", func(t *testing.T) {
		f := &HealthFinding{State: "firing"}

		rendered := f.Render(func(id string, args ...any) string {
			return "translated"
		}, RuleText{})

		assert.Empty(t, rendered.Title)
		assert.Empty(t, rendered.Remediation)
		assert.Empty(t, rendered.Message)
		assert.Empty(t, rendered.DocsURL)
		assert.Empty(t, rendered.ConsolePath)
	})

	t.Run("does not mutate the receiver", func(t *testing.T) {
		f := &HealthFinding{State: "firing", MessageID: "health.rule.message"}

		f.Render(func(id string, args ...any) string {
			return "translated"
		}, text)

		assert.Empty(t, f.Title)
		assert.Empty(t, f.Remediation)
		assert.Empty(t, f.Message)
		assert.Empty(t, f.DocsURL)
		assert.Empty(t, f.ConsolePath)
	})

	t.Run("leaves out the fix guidance of a finding that is not firing", func(t *testing.T) {
		for _, state := range []string{"unknown", "resolved"} {
			f := &HealthFinding{
				State:     state,
				MessageID: "health.reason.message",
				Details:   map[string]string{"error": "failed to get vm.page_purgeable_count: cannot allocate memory"},
			}

			rendered := f.Render(nil, text)

			assert.Equal(t, "health.rule.title", rendered.Title, state)
			assert.Equal(t, "health.reason.message", rendered.Message, state)
			assert.Equal(t, f.Details, rendered.Details, state)
			assert.Empty(t, rendered.Remediation, state)
			assert.Empty(t, rendered.DocsURL, state)
			assert.Empty(t, rendered.ConsolePath, state)
		}
	})

	t.Run("moves the resolved reason out of the details", func(t *testing.T) {
		f := &HealthFinding{
			State:   "resolved",
			Details: map[string]string{"kills": "3", HealthFindingDetailResolvedReason: HealthFindingResolvedReasonNodeLeft},
		}

		rendered := f.Render(nil, text)

		assert.Equal(t, HealthFindingResolvedReasonNodeLeft, rendered.ResolvedReason)
		assert.Equal(t, map[string]string{"kills": "3"}, rendered.Details)
		assert.True(t, rendered.IsNodeLeft())
		assert.Equal(t, HealthFindingResolvedReasonNodeLeft, f.Details[HealthFindingDetailResolvedReason], "the stored finding keeps its details")
		assert.True(t, f.IsNodeLeft())
	})

	t.Run("a value cannot open or close a code span", func(t *testing.T) {
		sources := map[string]string{
			"health.rule.title":       "Node {{.host}} is down",
			"health.rule.message":     "Node `{{.host}}` stopped responding; reach it at {{.address}}.",
			"health.rule.remediation": "Run `mmctl system status` on {{.host}}.",
		}
		translate := func(id string, args ...any) string {
			var b strings.Builder
			require.NoError(t, template.Must(template.New(id).Parse(sources[id])).Execute(&b, args[0]))
			return b.String()
		}
		details := map[string]string{"host": "node`1` `x", "address": "`10.0.0.1"}
		f := &HealthFinding{State: "firing", MessageID: "health.rule.message", Details: details}

		rendered := f.Render(translate, text)

		assert.Equal(t, "Node node'1' 'x is down", rendered.Title)
		assert.Equal(t, "Node `node'1' 'x` stopped responding; reach it at '10.0.0.1.", rendered.Message)
		assert.Equal(t, "Run `mmctl system status` on node'1' 'x.", rendered.Remediation)
		assert.Equal(t, map[string]string{"host": "node`1` `x", "address": "`10.0.0.1"}, rendered.Details, "details keep the raw values")

		f.Details = map[string]string{"host": "node\n1\r\n2\r3", "address": "10.0.0.1"}

		rendered = f.Render(translate, text)

		assert.Equal(t, "Node `node 1 2 3` stopped responding; reach it at 10.0.0.1.", rendered.Message, "a line break cannot split a code span")
		assert.Equal(t, "node\n1\r\n2\r3", rendered.Details["host"])
	})

	t.Run("leaves details without a resolved reason alone", func(t *testing.T) {
		rendered := (&HealthFinding{Details: map[string]string{"kills": "3"}}).Render(nil, text)

		assert.Empty(t, rendered.ResolvedReason)
		assert.Equal(t, map[string]string{"kills": "3"}, rendered.Details)
	})
}

func TestMutedFilterIsValid(t *testing.T) {
	for _, muted := range []MutedFilter{MutedExcluded, MutedIncluded, MutedOnly} {
		assert.True(t, muted.IsValid(), "muted=%q", muted)
	}
	assert.False(t, MutedFilter("all").IsValid())
}

func TestMutedFilterMatches(t *testing.T) {
	muted := &HealthFinding{MutedAt: 1}
	unmuted := &HealthFinding{}

	assert.True(t, MutedExcluded.Matches(unmuted))
	assert.False(t, MutedExcluded.Matches(muted))
	assert.True(t, MutedIncluded.Matches(unmuted))
	assert.True(t, MutedIncluded.Matches(muted))
	assert.False(t, MutedOnly.Matches(unmuted))
	assert.True(t, MutedOnly.Matches(muted))
}
