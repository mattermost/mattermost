// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

package model

import (
	"encoding/json"
	"strings"
	"testing"
)

func TestNormalizeEntityCardCapsTheDrawing(t *testing.T) {
	card := &EntityCard{Map: &EntityCardMap{
		Kind: "point",
		Points: []EntityCardPin{
			{Lat: 21.3, Lon: -157.9},
			{Lat: 1, Lon: 2},
			{Lat: 99, Lon: 0},
		},
		GeoJSON: []byte(`not json`),
	}}
	NormalizeEntityCard(card)
	if card.Map == nil || len(card.Map.Points) != 1 || card.Map.Points[0].Lat != 21.3 || len(card.Map.GeoJSON) != 0 {
		t.Fatalf("point map = %#v", card.Map)
	}

	runway := &EntityCard{Map: &EntityCardMap{Kind: "runway", Points: []EntityCardPin{{Lat: 1, Lon: 2}, {Lat: 3, Lon: 4}, {Lat: 5, Lon: 6}}}}
	NormalizeEntityCard(runway)
	if runway.Map == nil || len(runway.Map.Points) != 2 {
		t.Fatalf("runway map = %#v", runway.Map)
	}

	unknown := &EntityCard{Map: &EntityCardMap{Kind: "polyline", Points: []EntityCardPin{{Lat: 1, Lon: 2}}}}
	NormalizeEntityCard(unknown)
	if unknown.Map != nil {
		t.Fatalf("unknown kind kept %#v", unknown.Map)
	}

	route := &EntityCard{Map: &EntityCardMap{Kind: "route", Points: []EntityCardPin{{Lat: 1, Lon: 2}, {Lat: 3, Lon: 4}}}}
	NormalizeEntityCard(route)
	if route.Map == nil || len(route.Map.Points) != 2 {
		t.Fatalf("route map = %#v", route.Map)
	}
}

func TestNormalizeEntityCardMapOverlays(t *testing.T) {
	card := &EntityCard{Map: &EntityCardMap{
		Kind:   "overlay",
		Bounds: &[4]float64{-1, -1, 1, 1},
		Zoom:   99,
		Overlays: []EntityMapOverlay{
			{Kind: "polygon", Color: "#ABC", Points: []EntityCardPin{{Lat: 0, Lon: 0}, {Lat: 0, Lon: 1}, {Lat: 1, Lon: 1}}},
			{Kind: "polygon", Points: []EntityCardPin{{Lat: 0, Lon: 0}}},
			{Kind: "script", Points: []EntityCardPin{{Lat: 0, Lon: 0}, {Lat: 1, Lon: 1}}},
			{Kind: "circle", Center: &EntityCardPin{Lat: 10, Lon: 10}, RadiusM: 500, Color: "javascript:alert(1)"},
		},
	}}
	NormalizeEntityCard(card)
	if card.Map == nil || len(card.Map.Overlays) != 2 {
		t.Fatalf("overlays = %#v", card.Map)
	}
	if card.Map.Zoom != 0 {
		t.Fatalf("out-of-range zoom kept: %v", card.Map.Zoom)
	}
	if card.Map.Overlays[0].Color != "#aabbcc" {
		t.Fatalf("color = %q", card.Map.Overlays[0].Color)
	}
	if card.Map.Overlays[1].Color != "" {
		t.Fatalf("invalid color kept: %q", card.Map.Overlays[1].Color)
	}
}

func TestNormalizeEntityCardDropsUnsafeURLs(t *testing.T) {
	card := &EntityCard{
		URL: "javascript:alert(1)",
		Related: []EntityCardLink{{
			Label: "keep",
			URL:   "https://attack.mitre.org/techniques/T1059/001/",
		}, {
			Label: "drop",
			URL:   "data:text/html,hi",
		}},
		Sections: []EntityCardSection{{
			Title: "Notes",
			URL:   "/plugins/com.example/page",
			Items: []EntityCardItem{{URL: "javascript:alert(1)"}, {URL: "http://example.com/a"}},
		}},
	}
	NormalizeEntityCard(card)
	if card.URL != "" || card.Related[0].URL == "" || card.Related[1].URL != "" || card.Sections[0].URL == "" || card.Sections[0].Items[0].URL != "" || card.Sections[0].Items[1].URL == "" {
		t.Fatalf("card urls = %#v", card)
	}
}

func TestNormalizeEntityCardKeepsRenderOnlyBlocks(t *testing.T) {
	card := &EntityCard{Blocks: []byte(`[
		{"type":"text","text":"hello"},
		{"type":"button","label":"Go"},
		{"type":"static_select","options":[{"label":"a","value":"a"}]},
		{"type":"divider"}
	]`)}
	NormalizeEntityCard(card)
	if !EntityCardHasBody(card) {
		t.Fatalf("expected body after sanitize")
	}
	var blocks []map[string]any
	if err := json.Unmarshal(card.Blocks, &blocks); err != nil {
		t.Fatalf("unmarshal: %v", err)
	}
	if len(blocks) != 2 || blocks[0]["type"] != "text" || blocks[1]["type"] != "divider" {
		t.Fatalf("blocks = %#v", blocks)
	}
}

func canonicalBlocks(t *testing.T, raw []byte) string {
	t.Helper()
	var v any
	if err := json.Unmarshal(raw, &v); err != nil {
		t.Fatalf("unmarshal %s: %v", raw, err)
	}
	out, err := json.Marshal(v)
	if err != nil {
		t.Fatalf("marshal: %v", err)
	}
	return string(out)
}

func TestNormalizeEntityCardKeepsDocumentedBlockProps(t *testing.T) {
	card := &EntityCard{Blocks: []byte(`[
		{"type":"text","text":"hi","is_subtle":true,"size":"small","color":"red"},
		{"type":"image","url":"https://example.com/a.png","title":"A","size":"medium","max_width":400,"max_height":300,"image_style":"person","horizontal_alignment":"center","onclick":"x"},
		{"type":"image","url":"/static/b.png","alt_text":"B","size":"huge","max_width":-1,"image_style":"round","horizontal_alignment":"middle"},
		{"type":"container","content":[{"type":"divider"}],"border":true,"accent_color":"#439FE0","background":"gray","flow":"horizontal","gap":"small","max_height":"medium"},
		{"type":"container","content":[{"type":"divider"}],"background":"red","gap":"tiny","max_height":"huge"},
		{"type":"collapsible","collapsed":true,"header":[{"type":"text","text":"h"}],"content":[{"type":"text","text":"c"}]},
		{"type":"column_set","gap":"large","columns":[
			{"type":"column","width":"stretch","gap":"small","items":[{"type":"text","text":"l"}]},
			{"width":"wide","items":[{"type":"text","text":"r"}]}
		]},
		{"type":"column","width":"auto","gap":"xlarge","items":[{"type":"text","text":"solo"}]}
	]`)}
	NormalizeEntityCard(card)

	want := canonicalBlocks(t, []byte(`[
		{"type":"text","text":"hi","is_subtle":true,"size":"small"},
		{"type":"image","url":"https://example.com/a.png","title":"A","size":"medium","max_width":400,"max_height":300,"image_style":"person","horizontal_alignment":"center"},
		{"type":"image","url":"/static/b.png","alt_text":"B"},
		{"type":"container","content":[{"type":"divider"}],"border":true,"accent_color":"#439FE0","background":"gray","flow":"horizontal","gap":"small","max_height":"medium"},
		{"type":"container","content":[{"type":"divider"}]},
		{"type":"collapsible","collapsed":true,"header":[{"type":"text","text":"h"}],"content":[{"type":"text","text":"c"}]},
		{"type":"column_set","gap":"large","columns":[
			{"type":"column","width":"stretch","gap":"small","items":[{"type":"text","text":"l"}]},
			{"type":"column","items":[{"type":"text","text":"r"}]}
		]},
		{"type":"column","width":"auto","gap":"xlarge","items":[{"type":"text","text":"solo"}]}
	]`))
	if got := canonicalBlocks(t, card.Blocks); got != want {
		t.Fatalf("blocks\n got %s\nwant %s", got, want)
	}
}

func TestNormalizeEntityCardDropsUnsafeImageURLs(t *testing.T) {
	card := &EntityCard{Blocks: []byte(`[
		{"type":"image","url":"javascript:alert(1)"},
		{"type":"image","url":"data:image/png;base64,AAAA"},
		{"type":"image","url":"//evil.example/a.png"},
		{"type":"image","url":""},
		{"type":"image","url":"https://example.com/ok.png"}
	]`)}
	NormalizeEntityCard(card)
	want := canonicalBlocks(t, []byte(`[{"type":"image","url":"https://example.com/ok.png"}]`))
	if got := canonicalBlocks(t, card.Blocks); got != want {
		t.Fatalf("blocks\n got %s\nwant %s", got, want)
	}
}

func TestNormalizeEntityCardKeepsCollapsibleHeaderWhenContentExhaustsBudget(t *testing.T) {
	content := make([]map[string]any, entityCardMaxBlocks*2)
	for i := range content {
		content[i] = map[string]any{"type": "text", "text": "line"}
	}
	raw, err := json.Marshal([]map[string]any{{
		"type":    "collapsible",
		"header":  []map[string]any{{"type": "text", "text": "References"}},
		"content": content,
	}})
	if err != nil {
		t.Fatalf("marshal: %v", err)
	}
	card := &EntityCard{Blocks: raw}
	NormalizeEntityCard(card)

	var blocks []struct {
		Header  []map[string]any `json:"header"`
		Content []map[string]any `json:"content"`
	}
	if err := json.Unmarshal(card.Blocks, &blocks); err != nil {
		t.Fatalf("unmarshal %s: %v", card.Blocks, err)
	}
	if len(blocks) != 1 || len(blocks[0].Header) != 1 || blocks[0].Header[0]["text"] != "References" {
		t.Fatalf("collapsible header lost: %s", card.Blocks)
	}
	if got, want := len(blocks[0].Content), entityCardMaxBlocks-2; got != want {
		t.Fatalf("content blocks = %d, want %d", got, want)
	}
}

func TestNormalizeEntityCardBlocksInputSizeCap(t *testing.T) {
	block := func(junk int) []byte {
		raw, err := json.Marshal([]map[string]any{{"type": "text", "text": "kept", "junk": strings.Repeat("x", junk)}})
		if err != nil {
			t.Fatalf("marshal: %v", err)
		}
		return raw
	}

	overOutputCap := &EntityCard{Blocks: block(entityCardMaxBlockBytes)}
	NormalizeEntityCard(overOutputCap)
	if got, want := canonicalBlocks(t, overOutputCap.Blocks), `[{"text":"kept","type":"text"}]`; got != want {
		t.Fatalf("blocks over the output cap = %s, want %s", got, want)
	}

	overInputCap := &EntityCard{Blocks: block(entityCardMaxRawBlockBytes)}
	NormalizeEntityCard(overInputCap)
	if len(overInputCap.Blocks) != 0 {
		t.Fatalf("blocks over the input cap were parsed: %d bytes", len(overInputCap.Blocks))
	}
}

func TestNormalizeEntityCardMigratesLegacyBodyToBlocks(t *testing.T) {
	card := &EntityCard{
		Summary: "About this CVE",
		Rows: []EntityCardRow{
			{Label: "State", Value: "PUBLISHED"},
			{Label: "CVSS", Value: "CVSS:3.1/AV:N", TypeID: "cvss"},
		},
		Vector: []EntityCardMetric{
			{Metric: "Attack vector", Value: "Network"},
			{Metric: "Confidentiality", Value: "High", Severe: true},
		},
		Sections: []EntityCardSection{{
			Title: "References",
			Count: 1,
			Items: []EntityCardItem{{Head: "Advisory", URL: "https://example.com/a"}},
		}},
	}
	NormalizeEntityCard(card)
	if len(card.Blocks) == 0 {
		t.Fatalf("expected migrated blocks")
	}
	raw := string(card.Blocks)
	for _, needle := range []string{
		`"type":"text"`, "About this CVE",
		`"type":"fields"`, `"label":"State"`, `"type_id":"cvss"`,
		`"short":true`, `"tone":"danger"`,
		`"type":"collapsible"`, "References (1)",
	} {
		if !strings.Contains(raw, needle) {
			t.Fatalf("blocks missing %q: %s", needle, raw)
		}
	}
	if len(card.Rows) == 0 || card.Summary == "" {
		t.Fatalf("legacy fields should remain for dual-write: %#v", card)
	}
}
