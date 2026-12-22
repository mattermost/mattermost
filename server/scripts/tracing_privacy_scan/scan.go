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
}

type result struct {
	Spans int
	Sites map[string]int
	Leaks []string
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
func scan(traces []byte, secrets []secret, canary string) (result, error) {
	res := result{Sites: map[string]int{}}
	leaks := map[string]bool{}

	for line := range bytes.Lines(traces) {
		if len(bytes.TrimSpace(line)) == 0 {
			continue
		}
		var export otlpExport
		if err := json.Unmarshal(line, &export); err != nil {
			return res, fmt.Errorf("failed to read the traces: %w", err)
		}

		inSpans := map[string]bool{}
		for _, resource := range export.ResourceSpans {
			for _, scope := range resource.ScopeSpans {
				for _, raw := range scope.Spans {
					res.Spans++
					site, err := scanSpan(raw, secrets, leaks, inSpans)
					if err != nil {
						return res, err
					}
					res.Sites[site]++
				}
			}
		}
		for _, s := range secrets {
			if !inSpans[s.label] && contains(line, s) {
				leaks[s.label+" outside a span"] = true
			}
		}
	}
	res.Leaks = slices.Sorted(maps.Keys(leaks))

	switch {
	case res.Spans == 0:
		return res, errors.New("the trace file has no spans")
	case !contains(traces, secret{value: canary}):
		return res, errors.New("the trace file doesn't have the ID of a request that the scan sent")
	case len(res.Leaks) > 0:
		return res, fmt.Errorf("private data in traces: %d leaks", len(res.Leaks))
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

	for _, s := range secrets {
		if !contains(raw, s) {
			continue
		}
		found[s.label] = true
		place := "another field"
		if contains([]byte(span.Name), s) {
			place = "the name"
		}
		for _, attribute := range span.Attributes {
			if contains(attribute.Value, s) {
				place = "attribute " + attribute.Key
			}
		}
		leaks[fmt.Sprintf("%s in %s of a %s span", s.label, place, site)] = true
	}
	return site, nil
}

func contains(data []byte, s secret) bool {
	return bytes.Contains(bytes.ToLower(data), []byte(strings.ToLower(s.value)))
}

// report describes the result in Markdown.
func (res result) report(allSites []string, err error) string {
	var b strings.Builder
	b.WriteString("# Tracing privacy scan\n\n")
	if err != nil {
		fmt.Fprintf(&b, "**Failed:** %s\n\n", err)
	} else {
		b.WriteString("**Passed.** No private data found.\n\n")
	}
	for _, leak := range res.Leaks {
		fmt.Fprintf(&b, "- Leak: %s\n", leak)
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
