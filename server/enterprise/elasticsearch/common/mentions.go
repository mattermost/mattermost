// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.enterprise for license information.

package common

import (
	"strings"
	"unicode"

	"github.com/elastic/go-elasticsearch/v8/typedapi/types"
	"github.com/mattermost/mattermost/server/public/model"
)

const (
	MentionsField        = "mentions"
	MentionsIndexedField = "mentions_indexed"

	// mentionTrailingPunctuation matches the characters the notification parser
	// strips from either end of a word before checking it as a mention.
	mentionTrailingPunctuation = ".-:_"

	maxMentionLength = max(model.UserNameMaxLength, model.GroupNameMaxLength)
)

// PostMentionsProperties are the post index mappings for @-mention search. They are
// part of the posts template and are also put on existing post indexes at startup.
func PostMentionsProperties() map[string]types.Property {
	return map[string]types.Property{
		MentionsField: types.KeywordProperty{
			Type:       "keyword",
			Normalizer: new("lowercase"),
		},
		MentionsIndexedField: types.BooleanProperty{
			Type: "boolean",
		},
	}
}

func isMentionWordChar(c rune) bool {
	return c == ':' || c == '.' || c == '-' || c == '_' || c == '@' || unicode.IsLetter(c) || unicode.IsNumber(c)
}

// ExtractMentions returns the lowercased names @-mentioned in texts, without the @. It
// splits words the way the notification parser does, and for a name ending in
// punctuation such as "@job." it also returns each form with that punctuation trimmed.
func ExtractMentions(texts []string) []string {
	var mentions []string
	var seen map[string]struct{}
	add := func(word string) {
		name, ok := strings.CutPrefix(word, "@")
		if !ok {
			return
		}
		name = strings.ToLower(name)
		for name != "" {
			if _, dup := seen[name]; !dup && len(name) <= maxMentionLength {
				if seen == nil {
					seen = make(map[string]struct{})
				}
				seen[name] = struct{}{}
				mentions = append(mentions, name)
			}
			if !strings.ContainsRune(mentionTrailingPunctuation, rune(name[len(name)-1])) {
				break
			}
			name = name[:len(name)-1]
		}
	}

	for _, text := range texts {
		// Most posts mention no one: skip the word split for them.
		if !strings.Contains(text, "@") {
			continue
		}

		for word := range strings.FieldsFuncSeq(text, func(c rune) bool { return !isMentionWordChar(c) }) {
			word = strings.TrimLeft(word, mentionTrailingPunctuation)
			if strings.HasPrefix(word, "@") {
				add(word)
				continue
			}

			// As in notifications, "end.@job" mentions job but "foo@job.com" does not.
			for part := range strings.FieldsFuncSeq(word, func(c rune) bool { return c == '.' || c == '-' || c == ':' }) {
				add(part)
			}
		}
	}

	return mentions
}

// SplitMentionTerms separates the terms of a search that start with @, such as "@job",
// "@job*" or a quoted "@job", from the rest, which are returned unchanged.
func SplitMentionTerms(terms string) (mentions []string, rest string) {
	var others []string
	fields := strings.Fields(terms)
	for i := 0; i < len(fields); i++ {
		field := fields[i]
		if strings.HasPrefix(field, `"`) && (len(field) == 1 || !strings.HasSuffix(field, `"`)) {
			// Keep a quoted phrase together.
			j := i + 1
			for j < len(fields) && !strings.HasSuffix(fields[j], `"`) {
				j++
			}
			j = min(j, len(fields)-1)
			others = append(others, strings.Join(fields[i:j+1], " "))
			i = j
			continue
		}

		if mentionName(field) != "" {
			mentions = append(mentions, field)
		} else {
			others = append(others, field)
		}
	}

	return mentions, strings.Join(others, " ")
}

// mentionName returns the lowercased name of a mention search term without the @
// and any trailing wildcard, or "" if term isn't a mention.
func mentionName(term string) string {
	if unquoted, ok := strings.CutPrefix(term, `"`); ok {
		var closed bool
		if term, closed = strings.CutSuffix(unquoted, `"`); !closed {
			return ""
		}
	}

	name, ok := strings.CutPrefix(term, "@")
	if !ok || strings.ContainsAny(name, `"@ `) {
		return ""
	}

	return strings.ToLower(strings.TrimSuffix(name, "*"))
}

// MentionQuery matches posts that @-mention the name in term, a mention search term
// returned by SplitMentionTerms. A term ending in * matches names starting with it.
// Posts indexed before the mentions field existed are matched with messageQuery instead,
// which receives the term without its @.
func MentionQuery(term string, messageQuery func(terms string) types.Query) types.Query {
	name := mentionName(term)

	mentionQuery := types.Query{Term: map[string]types.TermQuery{MentionsField: {Value: name}}}
	legacyTerms := name
	if strings.HasSuffix(term, "*") || strings.HasSuffix(term, `*"`) {
		mentionQuery = types.Query{Prefix: map[string]types.PrefixQuery{MentionsField: {Value: name}}}
		legacyTerms += "*"
	}
	if strings.HasPrefix(term, `"`) {
		// A quoted term was a phrase search before, where * isn't a wildcard.
		legacyTerms = `"` + name + `"`
	}

	return types.Query{
		Bool: &types.BoolQuery{
			Should: []types.Query{
				mentionQuery,
				{
					Bool: &types.BoolQuery{
						Must:    []types.Query{messageQuery(legacyTerms)},
						MustNot: []types.Query{{Exists: &types.ExistsQuery{Field: MentionsIndexedField}}},
					},
				},
			},
		},
	}
}

// TrimMentionPrefixes removes the leading @ that model.ParseSearchParams keeps on
// unquoted search terms. File search has no mentions, so it matches them as plain
// words, as the database file search does.
func TrimMentionPrefixes(terms string) string {
	if !strings.Contains(terms, "@") {
		return terms
	}

	words := strings.Split(terms, " ")
	inQuote := false
	for i, w := range words {
		if !inQuote {
			words[i] = strings.TrimPrefix(w, "@")
		}
		if strings.Count(w, `"`)%2 == 1 {
			inQuote = !inQuote
		}
	}
	return strings.Join(words, " ")
}
