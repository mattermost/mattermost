// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

package report

import (
	"regexp"
	"strings"
)

type segmentKind string

const (
	segmentText segmentKind = "text"
	segmentCode segmentKind = "code"
	segmentURL  segmentKind = "url"
)

// segment is a run of finding text: plain text, the contents of a code span, or a bare URL.
type segment struct {
	Kind segmentKind
	Text string
}

var (
	// A code span is text between two backticks on one line. These patterns and the URL trimming
	// match splitFindingText in the webapp, so every surface splits a text the same way.
	codeSpanPattern = regexp.MustCompile("`[^`\r\n]+`")
	bareURLPattern  = regexp.MustCompile(`https?://[A-Za-z0-9\-._~:/?#\[\]@!$&'()*+,;=%]+`)
)

// urlTrailingPunctuation is punctuation that more likely ends the sentence than the URL.
const urlTrailingPunctuation = `.,:;!?'"*`

// trimURL removes trailing sentence punctuation and closing brackets that have no opening
// partner in the URL, so http://[::1] and https://example.com/a_(b) stay whole.
func trimURL(s string) string {
	for s != "" {
		last := s[len(s)-1]
		switch {
		case strings.IndexByte(urlTrailingPunctuation, last) >= 0:
		case last == ')' && strings.Count(s, ")") > strings.Count(s, "("):
		case last == ']' && strings.Count(s, "]") > strings.Count(s, "["):
		default:
			return s
		}
		s = s[:len(s)-1]
	}
	return s
}

// splitText splits a finding's message or remediation into plain text, code spans and bare
// URLs. A backtick without a partner on its line stays in the text, and a URL inside a code span
// is code. Titles are plain text and are never split.
func splitText(s string) []segment {
	var segments []segment
	last := 0
	for _, match := range codeSpanPattern.FindAllStringIndex(s, -1) {
		segments = appendTextAndURLs(segments, s[last:match[0]])
		segments = append(segments, segment{segmentCode, s[match[0]+1 : match[1]-1]})
		last = match[1]
	}
	return appendTextAndURLs(segments, s[last:])
}

func appendTextAndURLs(segments []segment, s string) []segment {
	last := 0
	for _, match := range bareURLPattern.FindAllStringIndex(s, -1) {
		link := trimURL(s[match[0]:match[1]])
		if strings.HasSuffix(link, "://") {
			continue
		}
		segments = appendText(segments, s[last:match[0]])
		segments = append(segments, segment{segmentURL, link})
		last = match[0] + len(link)
	}
	return appendText(segments, s[last:])
}

func appendText(segments []segment, s string) []segment {
	if s == "" {
		return segments
	}
	if n := len(segments); n > 0 && segments[n-1].Kind == segmentText {
		segments[n-1].Text += s
		return segments
	}
	return append(segments, segment{segmentText, s})
}
