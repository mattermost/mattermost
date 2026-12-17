// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.enterprise for license information.

package common

import (
	"strings"
	"testing"

	"github.com/elastic/go-elasticsearch/v8/typedapi/types"
	"github.com/stretchr/testify/assert"

	"github.com/mattermost/mattermost/server/public/model"
)

func TestExtractMentions(t *testing.T) {
	for _, tc := range []struct {
		name     string
		texts    []string
		expected []string
	}{
		{name: "no mentions", texts: []string{"The job has completed", "two jobs failed"}},
		{name: "mention", texts: []string{"@job can you review this?"}, expected: []string{"job"}},
		{name: "lowercases names", texts: []string{"thanks @JOB"}, expected: []string{"job"}},
		{name: "trailing punctuation", texts: []string{"Thanks @job."}, expected: []string{"job.", "job"}},
		{name: "trailing run of punctuation", texts: []string{"see @job.-"}, expected: []string{"job.-", "job.", "job"}},
		{name: "names with dashes and dots", texts: []string{"ask @jobs-bot or @john.smith"}, expected: []string{"jobs-bot", "john.smith"}},
		{name: "surrounding markup", texts: []string{"**@job**, (@ann) _@bob_"}, expected: []string{"job", "ann", "bob_", "bob"}},
		{name: "email address", texts: []string{"mail foo@job.com"}},
		{name: "mention after a sentence", texts: []string{"done.@job"}, expected: []string{"job"}},
		{name: "duplicates", texts: []string{"@job @Job", "@job"}, expected: []string{"job"}},
		{name: "every text", texts: []string{"message for @ann", "attachment for @bob"}, expected: []string{"ann", "bob"}},
		{name: "lone at sign", texts: []string{"meet @ 5"}},
		{name: "too long", texts: []string{"@" + strings.Repeat("a", model.UserNameMaxLength+1)}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			assert.Equal(t, tc.expected, ExtractMentions(tc.texts))
		})
	}
}

func TestSplitMentionTerms(t *testing.T) {
	for _, tc := range []struct {
		name     string
		terms    string
		mentions []string
		rest     string
	}{
		{name: "empty"},
		{name: "plain words", terms: "deploy job*", rest: "deploy job*"},
		{name: "mention", terms: "@job", mentions: []string{"@job"}},
		{name: "mentions and words", terms: "@job deploy @channel", mentions: []string{"@job", "@channel"}, rest: "deploy"},
		{name: "wildcard mention", terms: "@job*", mentions: []string{"@job*"}},
		{name: "quoted mention", terms: `"@job" deploy`, mentions: []string{`"@job"`}, rest: "deploy"},
		{name: "quoted phrase", terms: `"hello @job" @ann`, mentions: []string{"@ann"}, rest: `"hello @job"`},
		{name: "unterminated quote", terms: `"hello @job`, rest: `"hello @job`},
		{name: "email address", terms: `"foo@job.com"`, rest: `"foo@job.com"`},
		{name: "lone at sign", terms: "@ @*", rest: "@ @*"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			mentions, rest := SplitMentionTerms(tc.terms)
			assert.Equal(t, tc.mentions, mentions)
			assert.Equal(t, tc.rest, rest)
		})
	}
}

func TestTrimMentionPrefixes(t *testing.T) {
	for _, tc := range []struct {
		name  string
		terms string
		want  string
	}{
		{name: "empty", terms: "", want: ""},
		{name: "no mentions", terms: `deploy "release notes" job*`, want: `deploy "release notes" job*`},
		{name: "mention", terms: "@job", want: "job"},
		{name: "mentions among words", terms: "@job @channel review", want: "job channel review"},
		{name: "wildcard mention", terms: "@job*", want: "job*"},
		{name: "email address", terms: "foo@job.com", want: "foo@job.com"},
		{name: "quoted mention", terms: `"@job"`, want: `"@job"`},
		{name: "mention inside a quoted phrase", terms: `"hello @job" @job`, want: `"hello @job" job`},
	} {
		t.Run(tc.name, func(t *testing.T) {
			assert.Equal(t, tc.want, TrimMentionPrefixes(tc.terms))
		})
	}
}

func TestMentionQueryLegacyTerms(t *testing.T) {
	for _, tc := range []struct {
		term string
		want string
	}{
		{term: "@job", want: "job"},
		{term: "@job*", want: "job*"},
		{term: `"@jobs-bot"`, want: `"jobs-bot"`},
		{term: `"@job*"`, want: `"job"`},
	} {
		t.Run(tc.term, func(t *testing.T) {
			var got string
			MentionQuery(tc.term, func(terms string) types.Query {
				got = terms
				return types.Query{}
			})
			assert.Equal(t, tc.want, got)
		})
	}
}
