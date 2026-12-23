// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

package main

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"slices"
	"strings"
)

// secret is a value that must not be in a trace. The report prints only its label.
type secret struct {
	label string
	value string
	// attribute is the one span attribute that may have the value, and that must have it at least once.
	attribute string
}

type result struct {
	Spans int
	Sites map[string]int
	Leaks []string
	// Missing are the expected values that no span has.
	Missing []string
}

type otlpAttribute struct {
	Key   string          `json:"key"`
	Value json.RawMessage `json:"value"`
}

type otlpExport struct {
	ResourceSpans []struct {
		ScopeSpans []struct {
			Spans []json.RawMessage `json:"spans"`
		} `json:"scopeSpans"`
	} `json:"resourceSpans"`
}

// scan reads the file that the collector's file exporter wrote, which has one export per line.
// canary is a value that the traces must have, which proves that the scan can find things.
// sites are the kinds of span that the traces must have.
func scan(traces []byte, secrets []secret, canary string, sites []string) (result, error) {
	res := result{Sites: map[string]int{}}
	leaks := map[string]bool{}
	found := map[string]bool{}

	for line := range bytes.Lines(traces) {
		if len(bytes.TrimSpace(line)) == 0 {
			continue
		}
		var export otlpExport
		if err := json.Unmarshal(line, &export); err != nil {
			return res, fmt.Errorf("failed to read the traces: %w", err)
		}

		outside := line
		for _, resource := range export.ResourceSpans {
			for _, scope := range resource.ScopeSpans {
				for _, raw := range scope.Spans {
					res.Spans++
					outside = bytes.Replace(outside, raw, nil, 1)
					site, err := scanSpan(raw, secrets, leaks, found)
					if err != nil {
						return res, err
					}
					res.Sites[site]++
				}
			}
		}
		for _, s := range secrets {
			if contains(outside, s) {
				leaks[s.label+" outside a span"] = true
			}
		}
	}
	res.Leaks = slices.Sorted(maps.Keys(leaks))
	for _, s := range secrets {
		if s.attribute != "" && !found[s.label] {
			res.Missing = append(res.Missing, fmt.Sprintf("%s in attribute %s", s.label, s.attribute))
		}
	}

	var unused []string
	for _, site := range sites {
		if res.Sites[site] == 0 {
			unused = append(unused, site)
		}
	}

	switch {
	case res.Spans == 0:
		return res, errors.New("the trace file has no spans")
	case canary == "":
		return res, errors.New("no response had a trace ID")
	case !contains(traces, secret{value: canary}):
		return res, errors.New("the trace file doesn't have the ID of a request that the scan sent")
	case len(res.Leaks) > 0:
		return res, fmt.Errorf("private data in traces: %d leaks", len(res.Leaks))
	case len(res.Missing) > 0:
		return res, fmt.Errorf("expected values not in traces: %d", len(res.Missing))
	case len(unused) > 0:
		return res, fmt.Errorf("no spans of these kinds: %s", strings.Join(unused, ", "))
	}
	return res, nil
}

func scanSpan(raw json.RawMessage, secrets []secret, leaks, found map[string]bool) (string, error) {
	var span struct {
		Name       string          `json:"name"`
		Attributes []otlpAttribute `json:"attributes"`
	}
	if err := json.Unmarshal(raw, &span); err != nil {
		return "", fmt.Errorf("failed to read a span: %w", err)
	}

	site := "unknown"
	for _, attribute := range span.Attributes {
		if attribute.Key == "mattermost.span.site" {
			var value struct {
				StringValue string `json:"stringValue"`
			}
			if err := json.Unmarshal(attribute.Value, &value); err != nil {
				return "", fmt.Errorf("failed to read a span's site: %w", err)
			}
			site = value.StringValue
		}
	}

	var other map[string]json.RawMessage
	if err := json.Unmarshal(raw, &other); err != nil {
		return "", fmt.Errorf("failed to read a span: %w", err)
	}
	delete(other, "name")
	delete(other, "attributes")

	for _, s := range secrets {
		leak := func(place string) {
			leaks[fmt.Sprintf("%s in %s of a %s span", s.label, place, site)] = true
		}
		if contains([]byte(span.Name), s) {
			leak("the name")
		}
		for _, attribute := range span.Attributes {
			switch {
			case contains([]byte(attribute.Key), s):
				leak("an attribute's key")
			case !contains(attribute.Value, s):
			case attribute.Key == s.attribute:
				found[s.label] = true
			default:
				leak("attribute " + attribute.Key)
			}
		}
		for field, value := range other {
			if contains(value, s) {
				leak("field " + field)
			}
		}
	}
	return site, nil
}

func contains(data []byte, s secret) bool {
	return bytes.Contains(bytes.ToLower(data), []byte(strings.ToLower(s.value)))
}

// report describes the result in Markdown.
func (res result) report(allSites []string, includeIDs bool, err error) string {
	var b strings.Builder
	fmt.Fprintf(&b, "# Tracing privacy scan\n\n`IncludeUserAndSessionIDs`: `%t`\n\n", includeIDs)
	if err != nil {
		fmt.Fprintf(&b, "**Failed:** %s\n\n", err)
	} else {
		b.WriteString("**Passed.** No private data found.\n\n")
	}
	for _, leak := range res.Leaks {
		fmt.Fprintf(&b, "- Leak: %s\n", leak)
	}
	for _, missing := range res.Missing {
		fmt.Fprintf(&b, "- Missing: %s\n", missing)
	}

	fmt.Fprintf(&b, "\n%d spans.\n\n| Span site | Spans |\n|---|---|\n", res.Spans)
	for _, site := range allSites {
		count := "**not exercised**"
		if res.Sites[site] > 0 {
			count = fmt.Sprint(res.Sites[site])
		}
		fmt.Fprintf(&b, "| `%s` | %s |\n", site, count)
	}
	return b.String()
}
