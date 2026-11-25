// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

package model

import (
	"encoding/json"
	"fmt"
	"math"
	"net/url"
	"slices"
	"strings"
	"unicode/utf8"
)

// EntityCard is the read-time detail for one entity. Pattern detection stays
// on the post. This is filled when a reader opens the entity.
type EntityCard struct {
	TypeID    string              `json:"type_id"`
	Value     string              `json:"value"`
	Title     string              `json:"title"`
	Summary   string              `json:"summary,omitempty"`
	Score     string              `json:"score,omitempty"`
	Severity  string              `json:"severity,omitempty"`
	Exploited bool                `json:"exploited,omitempty"`
	Rows      []EntityCardRow     `json:"rows,omitempty"`
	Vector    []EntityCardMetric  `json:"vector,omitempty"`
	Related   []EntityCardLink    `json:"related,omitempty"`
	Sections  []EntityCardSection `json:"sections,omitempty"`
	// Blocks is an optional Mattermost Blocks body (render-only). When set, the
	// client prefers it over Summary, Rows, Vector, and Sections. Title, value,
	// severity, Related, Map, and Instant stay outside the block tree.
	Blocks  json.RawMessage `json:"blocks,omitempty"`
	URL     string          `json:"url,omitempty"`
	Map     *EntityCardMap  `json:"map,omitempty"`
	Instant int64           `json:"instant,omitempty"`
}

// EntityCardFallbackSummary is the legacy English placeholder some clients may
// still receive. It does not count as card body.
const EntityCardFallbackSummary = "No additional information"

// EntityCardHasBody reports whether a card has something to show besides its title and URL.
func EntityCardHasBody(card *EntityCard) bool {
	if card == nil {
		return false
	}
	if card.Summary != "" && card.Summary != EntityCardFallbackSummary {
		return true
	}
	if card.Score != "" || card.Severity != "" || card.Exploited {
		return true
	}
	if len(card.Rows) > 0 || len(card.Vector) > 0 || len(card.Related) > 0 || len(card.Sections) > 0 {
		return true
	}
	if len(card.Blocks) > 0 && string(card.Blocks) != "null" && string(card.Blocks) != "[]" {
		return true
	}
	return card.Map != nil && (len(card.Map.Points) > 0 || len(card.Map.Overlays) > 0 || len(card.Map.GeoJSON) > 0)
}

const (
	entityMapMaxPoints          = 128
	entityMapMaxOverlays        = 64
	entityMapMaxOverlayVertices = 2048
	entityMapMaxOverlayProps    = 32
	entityMapMaxGeoJSON         = 128 * 1024
)

// NormalizeEntityCard caps a map a plugin returned and drops URLs that are not https, http, or a root-relative path.
// When Blocks is empty, Summary/Rows/Vector/Sections are migrated into Blocks (legacy fields are kept for one cycle).
func NormalizeEntityCard(card *EntityCard) {
	if card == nil {
		return
	}
	card.URL = entityCardURL(card.URL)
	for i := range card.Related {
		card.Related[i].URL = entityCardURL(card.Related[i].URL)
	}
	for i := range card.Sections {
		card.Sections[i].URL = entityCardURL(card.Sections[i].URL)
		for j := range card.Sections[i].Items {
			card.Sections[i].Items[j].URL = entityCardURL(card.Sections[i].Items[j].URL)
		}
	}
	if card.Map != nil {
		card.Map = normalizeEntityCardMap(card.Map)
	}
	card.Blocks = normalizeEntityCardBlocks(card.Blocks)
	if len(card.Blocks) == 0 {
		if migrated := migrateEntityCardBodyToBlocks(card); len(migrated) > 0 {
			card.Blocks = normalizeEntityCardBlocks(migrated)
		}
	}
}

func entityCardURL(raw string) string {
	if raw == "" || strings.ContainsAny(raw, " \t\r\n\\") {
		return ""
	}
	if strings.HasPrefix(raw, "/") && !strings.HasPrefix(raw, "//") && !strings.Contains(raw, "..") {
		return raw
	}
	parsed, err := url.Parse(raw)
	if err != nil || parsed.Host == "" || (parsed.Scheme != "https" && parsed.Scheme != "http") {
		return ""
	}
	return raw
}

func normalizeEntityCardMap(drawing *EntityCardMap) *EntityCardMap {
	switch drawing.Kind {
	case "point", "cell", "runway", "route", "overlay":
	default:
		return nil
	}
	limit := entityMapMaxPoints
	switch drawing.Kind {
	case "point":
		limit = 1
	case "runway":
		limit = 2
	}
	points := make([]EntityCardPin, 0, min(len(drawing.Points), limit))
	for _, rawPin := range drawing.Points {
		if len(points) >= limit {
			break
		}
		pin, ok := normalizeEntityCardPin(rawPin)
		if !ok {
			continue
		}
		points = append(points, pin)
	}

	var bounds *[4]float64
	if drawing.Bounds != nil && validGeoBounds(*drawing.Bounds) {
		b := *drawing.Bounds
		bounds = &b
	}

	var zoom float64
	if !math.IsNaN(drawing.Zoom) && !math.IsInf(drawing.Zoom, 0) && drawing.Zoom > 0 && drawing.Zoom <= 22 {
		zoom = drawing.Zoom
	}

	var geo json.RawMessage
	if len(drawing.GeoJSON) > 0 && len(drawing.GeoJSON) <= entityMapMaxGeoJSON && json.Valid(drawing.GeoJSON) {
		geo = drawing.GeoJSON
	}

	overlays := make([]EntityMapOverlay, 0, min(len(drawing.Overlays), entityMapMaxOverlays))
	vertexBudget := entityMapMaxOverlayVertices
	for _, rawOverlay := range drawing.Overlays {
		if len(overlays) >= entityMapMaxOverlays {
			break
		}
		overlay, usedVertices, ok := normalizeEntityMapOverlay(rawOverlay, vertexBudget, len(geo) > 0)
		if !ok {
			continue
		}
		vertexBudget -= usedVertices
		overlays = append(overlays, overlay)
	}

	if len(points) == 0 && len(overlays) == 0 && len(geo) == 0 {
		return nil
	}
	return &EntityCardMap{
		Kind:     drawing.Kind,
		Points:   points,
		Bounds:   bounds,
		Zoom:     zoom,
		Overlays: overlays,
		GeoJSON:  geo,
	}
}

func validGeoBounds(b [4]float64) bool {
	for _, v := range b {
		if math.IsNaN(v) || math.IsInf(v, 0) {
			return false
		}
	}
	return b[0] >= -180 && b[0] <= 180 &&
		b[2] >= -180 && b[2] <= 180 &&
		b[1] >= -90 && b[1] <= 90 &&
		b[3] >= -90 && b[3] <= 90 &&
		b[1] <= b[3]
}

func normalizeEntityCardPin(raw EntityCardPin) (EntityCardPin, bool) {
	if math.IsNaN(raw.Lat) || math.IsNaN(raw.Lon) || math.IsInf(raw.Lat, 0) || math.IsInf(raw.Lon, 0) {
		return EntityCardPin{}, false
	}
	if raw.Lat < -90 || raw.Lat > 90 || raw.Lon < -180 || raw.Lon > 180 {
		return EntityCardPin{}, false
	}
	pin := EntityCardPin{
		Lat:         raw.Lat,
		Lon:         raw.Lon,
		Label:       truncateUTF8(strings.TrimSpace(raw.Label), 256),
		Color:       normalizeHexColor(raw.Color),
		Size:        normalizePinSize(raw.Size),
		Affiliation: normalizeAffiliation(raw.Affiliation),
		Dimension:   normalizeDimension(raw.Dimension),
		Symbol:      normalizeSymbolToken(raw.Symbol),
	}
	if !math.IsNaN(raw.RadiusM) && !math.IsInf(raw.RadiusM, 0) && raw.RadiusM > 0 && raw.RadiusM <= 20_000_000 {
		pin.RadiusM = raw.RadiusM
	}
	return pin, true
}

func normalizeEntityMapOverlay(raw EntityMapOverlay, vertexBudget int, hasGeoJSON bool) (EntityMapOverlay, int, bool) {
	switch raw.Kind {
	case "polygon", "line", "circle", "ellipse", "runway", "cell", "route", "geojson":
	default:
		return EntityMapOverlay{}, 0, false
	}

	out := EntityMapOverlay{
		ID:            truncateUTF8(strings.TrimSpace(raw.ID), 64),
		Label:         truncateUTF8(strings.TrimSpace(raw.Label), 256),
		Kind:          raw.Kind,
		Visible:       raw.Visible,
		Color:         normalizeHexColor(raw.Color),
		StrokeOpacity: normalizeUnitFloat(raw.StrokeOpacity),
		FillOpacity:   normalizeUnitFloat(raw.FillOpacity),
		Dashed:        raw.Dashed,
	}
	if !math.IsNaN(raw.StrokeWidth) && !math.IsInf(raw.StrokeWidth, 0) && raw.StrokeWidth > 0 && raw.StrokeWidth <= 10 {
		out.StrokeWidth = raw.StrokeWidth
	}
	if !math.IsNaN(raw.RadiusM) && !math.IsInf(raw.RadiusM, 0) && raw.RadiusM > 0 && raw.RadiusM <= 20_000_000 {
		out.RadiusM = raw.RadiusM
	}
	if !math.IsNaN(raw.SemiMajorM) && !math.IsInf(raw.SemiMajorM, 0) && raw.SemiMajorM > 0 && raw.SemiMajorM <= 20_000_000 {
		out.SemiMajorM = raw.SemiMajorM
	}
	if !math.IsNaN(raw.SemiMinorM) && !math.IsInf(raw.SemiMinorM, 0) && raw.SemiMinorM > 0 && raw.SemiMinorM <= 20_000_000 {
		out.SemiMinorM = raw.SemiMinorM
	}
	if !math.IsNaN(raw.RotationDeg) && !math.IsInf(raw.RotationDeg, 0) && raw.RotationDeg >= -360 && raw.RotationDeg <= 360 {
		out.RotationDeg = raw.RotationDeg
	}

	used := 0
	if raw.Center != nil {
		if c, ok := normalizeEntityCardPin(*raw.Center); ok && vertexBudget > 0 {
			out.Center = &c
			used++
		}
	}
	if len(raw.Points) > 0 && vertexBudget-used > 0 {
		capPts := min(len(raw.Points), vertexBudget-used)
		pts := make([]EntityCardPin, 0, capPts)
		for _, rp := range raw.Points {
			if len(pts) >= capPts {
				break
			}
			if p, ok := normalizeEntityCardPin(rp); ok {
				pts = append(pts, p)
			}
		}
		if len(pts) > 0 {
			out.Points = pts
			used += len(pts)
		}
	}

	if len(raw.Properties) > 0 {
		props := make(map[string]string, min(len(raw.Properties), entityMapMaxOverlayProps))
		for k, v := range raw.Properties {
			if len(props) >= entityMapMaxOverlayProps {
				break
			}
			key := truncateUTF8(strings.TrimSpace(k), 64)
			if key == "" {
				continue
			}
			props[key] = truncateUTF8(v, 512)
		}
		if len(props) > 0 {
			out.Properties = props
		}
	}

	switch out.Kind {
	case "circle":
		if out.Center == nil && len(out.Points) == 0 {
			return EntityMapOverlay{}, 0, false
		}
		if out.RadiusM == 0 && (out.Center == nil || out.Center.RadiusM == 0) {
			return EntityMapOverlay{}, 0, false
		}
	case "ellipse":
		if out.Center == nil || (out.SemiMajorM == 0 && out.SemiMinorM == 0 && out.RadiusM == 0) {
			return EntityMapOverlay{}, 0, false
		}
	case "polygon", "cell":
		if len(out.Points) < 3 {
			return EntityMapOverlay{}, 0, false
		}
	case "line", "route", "runway":
		if len(out.Points) < 2 {
			return EntityMapOverlay{}, 0, false
		}
	case "geojson":
		if !hasGeoJSON && len(out.Points) == 0 && out.Center == nil {
			return EntityMapOverlay{}, 0, false
		}
	}

	return out, used, true
}

func normalizeUnitFloat(v *float64) *float64 {
	if v == nil || math.IsNaN(*v) || math.IsInf(*v, 0) || *v < 0 || *v > 1 {
		return nil
	}
	copyVal := *v
	return &copyVal
}

func normalizeHexColor(raw string) string {
	s := strings.TrimSpace(strings.ToLower(raw))
	if !strings.HasPrefix(s, "#") {
		return ""
	}
	hexPart := s[1:]
	if len(hexPart) != 3 && len(hexPart) != 6 {
		return ""
	}
	for _, c := range []byte(hexPart) {
		if !((c >= '0' && c <= '9') || (c >= 'a' && c <= 'f')) {
			return ""
		}
	}
	if len(hexPart) == 3 {
		return fmt.Sprintf("#%c%c%c%c%c%c", hexPart[0], hexPart[0], hexPart[1], hexPart[1], hexPart[2], hexPart[2])
	}
	return "#" + hexPart
}

func normalizePinSize(raw string) string {
	switch strings.ToLower(strings.TrimSpace(raw)) {
	case "small", "medium", "large":
		return strings.ToLower(strings.TrimSpace(raw))
	default:
		return ""
	}
}

func normalizeAffiliation(raw string) string {
	switch strings.ToLower(strings.TrimSpace(raw)) {
	case "friend", "hostile", "neutral", "unknown":
		return strings.ToLower(strings.TrimSpace(raw))
	default:
		return ""
	}
}

func normalizeDimension(raw string) string {
	switch strings.ToLower(strings.TrimSpace(raw)) {
	case "ground", "air", "sea", "subsurface", "space":
		return strings.ToLower(strings.TrimSpace(raw))
	default:
		return ""
	}
}

func normalizeSymbolToken(raw string) string {
	s := strings.TrimSpace(raw)
	if s == "" || len(s) > 32 {
		return ""
	}
	for _, c := range []byte(s) {
		if !((c >= 'a' && c <= 'z') || (c >= 'A' && c <= 'Z') || (c >= '0' && c <= '9') || c == '-' || c == '_' || c == ':') {
			return ""
		}
	}
	return s
}

func truncateUTF8(s string, maxRunes int) string {
	if !utf8.ValidString(s) {
		return ""
	}
	if utf8.RuneCountInString(s) <= maxRunes {
		return s
	}
	var count int
	for i := range s {
		if count == maxRunes {
			return s[:i]
		}
		count++
	}
	return s
}

const (
	entityCardMaxBlocks     = 100
	entityCardMaxBlockBytes = 32 * 1024
	// Sanitizing drops unknown props, so input may exceed the output cap. Larger input is not parsed.
	entityCardMaxRawBlockBytes = 4 * entityCardMaxBlockBytes
)

var entityBlockGaps = []string{"none", "small", "medium", "large", "xlarge"}

func normalizeEntityCardBlocks(raw json.RawMessage) json.RawMessage {
	if len(raw) == 0 || string(raw) == "null" {
		return nil
	}
	if len(raw) > entityCardMaxRawBlockBytes || !json.Valid(raw) {
		return nil
	}
	var blocks []any
	if err := json.Unmarshal(raw, &blocks); err != nil {
		return nil
	}
	budget := entityCardMaxBlocks
	cleaned := sanitizeEntityBlocks(blocks, 0, &budget)
	if len(cleaned) == 0 {
		return nil
	}
	return marshalEntityBlocksWithinCap(cleaned)
}

func marshalEntityBlocksWithinCap(blocks []any) json.RawMessage {
	for len(blocks) > 0 {
		out, err := json.Marshal(blocks)
		if err != nil {
			return nil
		}
		if len(out) <= entityCardMaxBlockBytes {
			return out
		}
		blocks = blocks[:len(blocks)-1]
	}
	return nil
}

func sanitizeEntityBlocks(blocks []any, depth int, budget *int) []any {
	if depth > 32 {
		return nil
	}
	out := make([]any, 0, len(blocks))
	for _, raw := range blocks {
		if *budget <= 0 {
			break
		}
		block, ok := raw.(map[string]any)
		if !ok {
			continue
		}
		typ, _ := block["type"].(string)
		switch typ {
		case "button", "static_select":
			continue
		case "text":
			text, _ := block["text"].(string)
			if text == "" {
				continue
			}
			*budget--
			next := map[string]any{"type": "text", "text": text}
			if subtle, _ := block["is_subtle"].(bool); subtle {
				next["is_subtle"] = true
			}
			copyEntityBlockEnum(block, next, "size", "small", "default")
			out = append(out, next)
		case "divider":
			*budget--
			out = append(out, map[string]any{"type": "divider"})
		case "image":
			src, _ := block["url"].(string)
			if src = entityCardURL(src); src == "" {
				continue
			}
			*budget--
			next := map[string]any{"type": "image", "url": src}
			copyEntityBlockString(block, next, "alt_text")
			copyEntityBlockString(block, next, "title")
			copyEntityBlockEnum(block, next, "size", "auto", "xsmall", "small", "medium", "large", "stretch")
			copyEntityBlockPixels(block, next, "max_width")
			copyEntityBlockPixels(block, next, "max_height")
			copyEntityBlockEnum(block, next, "image_style", "default", "person")
			copyEntityBlockEnum(block, next, "horizontal_alignment", "left", "center", "right")
			out = append(out, next)
		case "fields":
			if next := sanitizeEntityFieldsBlock(block, budget); next != nil {
				out = append(out, next)
			}
		case "container":
			*budget--
			content := sanitizeEntityChildBlocks(block, "content", depth, budget)
			if len(content) == 0 {
				continue
			}
			next := map[string]any{"type": "container", "content": content}
			if border, _ := block["border"].(bool); border {
				next["border"] = true
			}
			copyEntityBlockString(block, next, "accent_color")
			copyEntityBlockEnum(block, next, "flow", "horizontal", "vertical")
			copyEntityBlockEnum(block, next, "gap", entityBlockGaps...)
			copyEntityBlockEnum(block, next, "background", "none", "gray")
			copyEntityBlockEnum(block, next, "max_height", "none", "small", "medium", "large")
			out = append(out, next)
		case "collapsible":
			*budget--
			header := sanitizeEntityChildBlocks(block, "header", depth, budget)
			content := sanitizeEntityChildBlocks(block, "content", depth, budget)
			if len(header) == 0 || len(content) == 0 {
				continue
			}
			next := map[string]any{"type": "collapsible", "header": header, "content": content}
			if collapsed, ok := block["collapsed"].(bool); ok {
				next["collapsed"] = collapsed
			}
			out = append(out, next)
		case "column_set":
			*budget--
			cols, _ := block["columns"].([]any)
			cleanedCols := make([]any, 0, len(cols))
			for _, colRaw := range cols {
				if *budget <= 0 {
					break
				}
				col, ok := colRaw.(map[string]any)
				if !ok {
					continue
				}
				if colType, _ := col["type"].(string); colType != "" && colType != "column" {
					continue
				}
				if next := sanitizeEntityColumn(col, depth, budget); next != nil {
					cleanedCols = append(cleanedCols, next)
				}
			}
			if len(cleanedCols) == 0 {
				continue
			}
			next := map[string]any{"type": "column_set", "columns": cleanedCols}
			copyEntityBlockEnum(block, next, "gap", entityBlockGaps...)
			out = append(out, next)
		case "column":
			if next := sanitizeEntityColumn(block, depth, budget); next != nil {
				out = append(out, next)
			}
		}
	}
	return out
}

func sanitizeEntityChildBlocks(block map[string]any, key string, depth int, budget *int) []any {
	children, _ := block[key].([]any)
	return sanitizeEntityBlocks(children, depth+1, budget)
}

func sanitizeEntityColumn(col map[string]any, depth int, budget *int) map[string]any {
	*budget--
	items := sanitizeEntityChildBlocks(col, "items", depth, budget)
	if len(items) == 0 {
		return nil
	}
	next := map[string]any{"type": "column", "items": items}
	copyEntityBlockEnum(col, next, "width", "auto", "stretch")
	copyEntityBlockEnum(col, next, "gap", entityBlockGaps...)
	return next
}

func sanitizeEntityFieldsBlock(block map[string]any, budget *int) map[string]any {
	rawFields, ok := block["fields"].([]any)
	if !ok {
		return nil
	}
	*budget--
	fields := make([]any, 0, len(rawFields))
	for _, raw := range rawFields {
		if *budget <= 0 {
			break
		}
		fm, ok := raw.(map[string]any)
		if !ok {
			continue
		}
		label, _ := fm["label"].(string)
		value, _ := fm["value"].(string)
		if label == "" && value == "" {
			continue
		}
		*budget--
		field := map[string]any{"label": label, "value": value}
		if short, ok := fm["short"].(bool); ok && short {
			field["short"] = true
		}
		if url, ok := fm["url"].(string); ok {
			if cleaned := entityCardURL(url); cleaned != "" {
				field["url"] = cleaned
			}
		}
		if typeID, ok := fm["type_id"].(string); ok && typeID != "" {
			field["type_id"] = typeID
		}
		if tone, ok := fm["tone"].(string); ok && mmFieldToneOK(tone) {
			field["tone"] = tone
		}
		fields = append(fields, field)
	}
	if len(fields) == 0 {
		return nil
	}
	return map[string]any{"type": "fields", "fields": fields}
}

func copyEntityBlockString(src, dst map[string]any, key string) {
	if value, _ := src[key].(string); value != "" {
		dst[key] = value
	}
}

func copyEntityBlockEnum(src, dst map[string]any, key string, allowed ...string) {
	if value, _ := src[key].(string); slices.Contains(allowed, value) {
		dst[key] = value
	}
}

func copyEntityBlockPixels(src, dst map[string]any, key string) {
	if value, _ := src[key].(float64); value > 0 {
		dst[key] = value
	}
}

func migrateEntityCardBodyToBlocks(card *EntityCard) json.RawMessage {
	var parts []json.RawMessage
	if card.Summary != "" && card.Summary != EntityCardFallbackSummary {
		if text, err := MarshalMmTextBlock(card.Summary, false); err == nil && text != nil {
			parts = append(parts, text)
		}
	}
	if len(card.Rows) > 0 {
		fields := make([]MmField, 0, len(card.Rows))
		for _, row := range card.Rows {
			fields = append(fields, MmField{Label: row.Label, Value: row.Value, TypeID: row.TypeID, Short: row.Short})
		}
		if block, err := MarshalMmFieldsBlock(fields); err == nil && block != nil {
			parts = append(parts, block)
		}
	}
	if len(card.Vector) > 0 {
		fields := make([]MmField, 0, len(card.Vector))
		for _, metric := range card.Vector {
			tone := ""
			if metric.Severe {
				tone = MmFieldToneDanger
			} else {
				tone = MmFieldToneFromQualitative(metric.Value)
			}
			fields = append(fields, MmField{Label: metric.Metric, Value: metric.Value, Short: true, Tone: tone})
		}
		if block, err := MarshalMmFieldsBlock(fields); err == nil && block != nil {
			parts = append(parts, block)
		}
	}
	for _, section := range card.Sections {
		var content []json.RawMessage
		for _, item := range section.Items {
			line := sectionItemMarkdown(item)
			if line == "" {
				continue
			}
			if text, err := MarshalMmTextBlock(line, false); err == nil && text != nil {
				content = append(content, text)
			}
		}
		if len(content) == 0 && section.URL != "" {
			if text, err := MarshalMmTextBlock(fmt.Sprintf("[Open the full list](%s)", section.URL), false); err == nil && text != nil {
				content = append(content, text)
			}
		}
		header := section.Title
		if section.Count > 0 {
			header = fmt.Sprintf("%s (%d)", section.Title, section.Count)
		}
		if block, err := MarshalMmCollapsibleBlock(header, content, true); err == nil && block != nil {
			parts = append(parts, block)
		}
	}
	out, err := MarshalMmBlocks(parts...)
	if err != nil {
		return nil
	}
	return out
}

func sectionItemMarkdown(item EntityCardItem) string {
	label := item.Head
	if item.URL != "" {
		host := item.URL
		if parsed, err := url.Parse(item.URL); err == nil && parsed.Host != "" {
			host = parsed.Host
		}
		if label != "" {
			label = fmt.Sprintf("[%s — %s](%s)", item.Head, host, item.URL)
		} else {
			label = fmt.Sprintf("[%s](%s)", host, item.URL)
		}
	}
	switch {
	case label != "" && item.Text != "" && item.Text != item.URL:
		return label + "\n" + item.Text
	case label != "":
		return label
	case item.Text != "":
		return item.Text
	default:
		return ""
	}
}

// WalkEntityCardBlocks mutates each fields[].type_id through fn and returns the updated Blocks JSON.
func WalkEntityCardBlocks(raw json.RawMessage, fn func(typeID string) string) json.RawMessage {
	if len(raw) == 0 || fn == nil {
		return raw
	}
	var blocks []any
	if err := json.Unmarshal(raw, &blocks); err != nil {
		return raw
	}
	walkEntityBlocksTypeIDs(blocks, fn)
	out, err := json.Marshal(blocks)
	if err != nil {
		return raw
	}
	return out
}

func walkEntityBlocksTypeIDs(blocks []any, fn func(typeID string) string) {
	for _, raw := range blocks {
		block, ok := raw.(map[string]any)
		if !ok {
			continue
		}
		switch block["type"] {
		case "fields":
			fields, _ := block["fields"].([]any)
			for _, fieldRaw := range fields {
				field, ok := fieldRaw.(map[string]any)
				if !ok {
					continue
				}
				typeID, _ := field["type_id"].(string)
				if typeID == "" {
					continue
				}
				if next := fn(typeID); next == "" {
					delete(field, "type_id")
				} else {
					field["type_id"] = next
				}
			}
		case "container":
			if content, ok := block["content"].([]any); ok {
				walkEntityBlocksTypeIDs(content, fn)
			}
		case "collapsible":
			if header, ok := block["header"].([]any); ok {
				walkEntityBlocksTypeIDs(header, fn)
			}
			if content, ok := block["content"].([]any); ok {
				walkEntityBlocksTypeIDs(content, fn)
			}
		case "column_set":
			cols, _ := block["columns"].([]any)
			for _, colRaw := range cols {
				col, ok := colRaw.(map[string]any)
				if !ok {
					continue
				}
				if items, ok := col["items"].([]any); ok {
					walkEntityBlocksTypeIDs(items, fn)
				}
			}
		case "column":
			if items, ok := block["items"].([]any); ok {
				walkEntityBlocksTypeIDs(items, fn)
			}
		}
	}
}

// EntityCardMap is a drawing for the side panel. Core caps it. The plugin's webapp paints it.
type EntityCardMap struct {
	Kind     string             `json:"kind"`
	Points   []EntityCardPin    `json:"points,omitempty"`
	Bounds   *[4]float64        `json:"bounds,omitempty"`
	Zoom     float64            `json:"zoom,omitempty"`
	Overlays []EntityMapOverlay `json:"overlays,omitempty"`
	GeoJSON  json.RawMessage    `json:"geojson,omitempty"`
}

// EntityCardPin is one labeled position. A runway uses two. A cell or route uses its sequence in order.
type EntityCardPin struct {
	Lat         float64 `json:"lat"`
	Lon         float64 `json:"lon"`
	Label       string  `json:"label,omitempty"`
	Color       string  `json:"color,omitempty"`
	Size        string  `json:"size,omitempty"`
	Affiliation string  `json:"affiliation,omitempty"`
	Dimension   string  `json:"dimension,omitempty"`
	Symbol      string  `json:"symbol,omitempty"`
	RadiusM     float64 `json:"radius_m,omitempty"`
}

// EntityMapOverlay is a declarative vector shape or layer rendered identically on Web and mobile clients.
type EntityMapOverlay struct {
	ID            string            `json:"id,omitempty"`
	Label         string            `json:"label,omitempty"`
	Kind          string            `json:"kind"`
	Visible       *bool             `json:"visible,omitempty"`
	Color         string            `json:"color,omitempty"`
	StrokeWidth   float64           `json:"stroke_width,omitempty"`
	StrokeOpacity *float64          `json:"stroke_opacity,omitempty"`
	FillOpacity   *float64          `json:"fill_opacity,omitempty"`
	Dashed        bool              `json:"dashed,omitempty"`
	Points        []EntityCardPin   `json:"points,omitempty"`
	Center        *EntityCardPin    `json:"center,omitempty"`
	RadiusM       float64           `json:"radius_m,omitempty"`
	SemiMajorM    float64           `json:"semi_major_m,omitempty"`
	SemiMinorM    float64           `json:"semi_minor_m,omitempty"`
	RotationDeg   float64           `json:"rotation_deg,omitempty"`
	Properties    map[string]string `json:"properties,omitempty"`
}

type EntityCardRow struct {
	Label  string `json:"label"`
	Value  string `json:"value"`
	TypeID string `json:"type_id,omitempty"`
	Short  bool   `json:"short,omitempty"`
}

type EntityCardMetric struct {
	Metric string `json:"metric"`
	Value  string `json:"value"`
	Severe bool   `json:"severe,omitempty"`
}

type EntityCardLink struct {
	Label string `json:"label"`
	Text  string `json:"text,omitempty"`
	// Value is the hop identity when TypeID is set. Text stays the display label
	// (often id + name). When Value is empty, clients hop on Text.
	Value  string `json:"value,omitempty"`
	URL    string `json:"url,omitempty"`
	TypeID string `json:"type_id,omitempty"`
}

type EntityCardSection struct {
	Title string           `json:"title"`
	Count int              `json:"count"`
	URL   string           `json:"url,omitempty"`
	Items []EntityCardItem `json:"items,omitempty"`
}

type EntityCardItem struct {
	Head string `json:"head,omitempty"`
	Text string `json:"text,omitempty"`
	URL  string `json:"url,omitempty"`
}
