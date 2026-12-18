// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

package model

import (
	"encoding/json"
	"strings"
)

const (
	PostEmbedImage             PostEmbedType = "image"
	PostEmbedMessageAttachment PostEmbedType = "message_attachment"
	PostEmbedOpengraph         PostEmbedType = "opengraph"
	PostEmbedLink              PostEmbedType = "link"
	PostEmbedPermalink         PostEmbedType = "permalink"
	PostEmbedBoards            PostEmbedType = "boards"
	PostEmbedMapPreview        PostEmbedType = "map_preview"
)

type PostEmbedType string

type PostEmbed struct {
	Type PostEmbedType `json:"type"`

	// The URL of the embedded content. Used for image and OpenGraph embeds.
	URL string `json:"url,omitempty"`

	// Any additional data for the embedded content. Only used for OpenGraph embeds.
	Data any `json:"data,omitempty"`
}

const (
	maxPostMapPreviews       = 2
	maxPostMapPreviewPoints  = 16
	maxPostMapPreviewRings   = 8
	maxPostMapPreviewRingPts = 64
)

// MapPreviewEmbedData holds sanitized metadata and compact wireframe geometry for a
// spatial preview embed (e.g. CoT, GeoJSON, route, TFR) shown in post timelines.
type MapPreviewEmbedData struct {
	Title          string            `json:"title"`
	Subtitle       string            `json:"subtitle,omitempty"`
	Kind           string            `json:"kind"`
	EntityTypeID   string            `json:"entity_type_id"`
	EntityValue    string            `json:"entity_value"`
	PostID         string            `json:"post_id,omitempty"`
	OccurrenceID   string            `json:"occurrence_id,omitempty"`
	StaticImageURL string            `json:"static_image_url,omitempty"`
	Bounds         *[4]float64       `json:"bounds,omitempty"`
	Points         []EntityCardPin   `json:"points,omitempty"`
	Rings          [][]EntityCardPin `json:"rings,omitempty"`
	Lines          [][]EntityCardPin `json:"lines,omitempty"`
	Summary          string            `json:"summary,omitempty"`
	FeatureCount     int               `json:"feature_count,omitempty"`
	SourceBlockIndex *int              `json:"source_block_index,omitempty"`
}

// NormalizeEntityMapPreviewsProp rewrites previews as plain JSON values, the form the prop has
// once stored. A typed slice in an in-flight post cannot be decoded by a plugin built against a
// server/public that does not register the preview types, which breaks its RPC connection.
func NormalizeEntityMapPreviewsProp(raw any) any {
	if raw == nil {
		return nil
	}
	encoded, err := json.Marshal(raw)
	if err != nil {
		return nil
	}
	var out any
	if err := json.Unmarshal(encoded, &out); err != nil {
		return nil
	}
	return out
}

// ParsePostEntityMapPreviews normalizes the core-protected entity_map_previews prop into
// validated MapPreviewEmbedData entries ready for Post.Metadata.Embeds.
func ParsePostEntityMapPreviews(raw any, postID string) []*MapPreviewEmbedData {
	if raw == nil {
		return nil
	}
	var items []MapPreviewEmbedData
	switch v := raw.(type) {
	case []*MapPreviewEmbedData:
		for _, item := range v {
			if item != nil {
				items = append(items, *item)
			}
		}
	case []MapPreviewEmbedData:
		items = v
	case string:
		if v == "" {
			return nil
		}
		if err := json.Unmarshal([]byte(v), &items); err != nil {
			return nil
		}
	case json.RawMessage:
		if len(v) == 0 {
			return nil
		}
		if err := json.Unmarshal(v, &items); err != nil {
			return nil
		}
	default:
		encoded, err := json.Marshal(v)
		if err != nil {
			return nil
		}
		if err := json.Unmarshal(encoded, &items); err != nil {
			return nil
		}
	}

	out := make([]*MapPreviewEmbedData, 0, min(len(items), maxPostMapPreviews))
	for _, rawItem := range items {
		if len(out) >= maxPostMapPreviews {
			break
		}
		norm := normalizeMapPreviewEmbedData(rawItem, postID)
		if norm != nil {
			out = append(out, norm)
		}
	}
	return out
}

// normalizeMapPreviewPaths keeps at most maxPostMapPreviewRings paths of at most
// maxPostMapPreviewRingPts valid positions each, and drops paths under two positions.
func normalizeMapPreviewPaths(raw [][]EntityCardPin) [][]EntityCardPin {
	var paths [][]EntityCardPin
	for _, rawPath := range raw {
		if len(paths) >= maxPostMapPreviewRings {
			break
		}
		path := make([]EntityCardPin, 0, min(len(rawPath), maxPostMapPreviewRingPts))
		for _, rp := range rawPath {
			if len(path) >= maxPostMapPreviewRingPts {
				break
			}
			if p, ok := normalizeEntityCardPin(rp); ok {
				path = append(path, p)
			}
		}
		if len(path) >= 2 {
			paths = append(paths, path)
		}
	}
	return paths
}

func normalizeMapPreviewEmbedData(raw MapPreviewEmbedData, postID string) *MapPreviewEmbedData {
	switch raw.Kind {
	case "cot", "geojson", "route", "tfr", "location", "airfield":
	default:
		return nil
	}
	typeID := truncateUTF8(strings.TrimSpace(raw.EntityTypeID), 128)
	value := truncateUTF8(strings.TrimSpace(raw.EntityValue), 256)
	title := truncateUTF8(strings.TrimSpace(raw.Title), 256)
	if typeID == "" || value == "" || title == "" {
		return nil
	}

	out := &MapPreviewEmbedData{
		Title:          title,
		Subtitle:       truncateUTF8(strings.TrimSpace(raw.Subtitle), 256),
		Kind:           raw.Kind,
		EntityTypeID:   typeID,
		EntityValue:    value,
		PostID:         postID,
		OccurrenceID:   truncateUTF8(strings.TrimSpace(raw.OccurrenceID), 64),
		StaticImageURL: entityCardURL(raw.StaticImageURL),
		Summary:        truncateUTF8(strings.TrimSpace(raw.Summary), 512),
	}
	if out.PostID == "" {
		out.PostID = truncateUTF8(strings.TrimSpace(raw.PostID), 64)
	}
	if raw.SourceBlockIndex != nil && *raw.SourceBlockIndex >= 0 {
		idx := *raw.SourceBlockIndex
		out.SourceBlockIndex = &idx
	}
	if raw.FeatureCount > 0 {
		out.FeatureCount = raw.FeatureCount
	}
	if raw.Bounds != nil && validGeoBounds(*raw.Bounds) {
		b := *raw.Bounds
		out.Bounds = &b
	}
	if len(raw.Points) > 0 {
		pts := make([]EntityCardPin, 0, min(len(raw.Points), maxPostMapPreviewPoints))
		for _, rp := range raw.Points {
			if len(pts) >= maxPostMapPreviewPoints {
				break
			}
			if p, ok := normalizeEntityCardPin(rp); ok {
				pts = append(pts, p)
			}
		}
		if len(pts) > 0 {
			out.Points = pts
		}
	}
	out.Rings = normalizeMapPreviewPaths(raw.Rings)
	out.Lines = normalizeMapPreviewPaths(raw.Lines)
	return out
}

func (pe *PostEmbed) Auditable() map[string]any {
	// filter out embedded content.
	return map[string]any{
		"type": pe.Type,
		"url":  pe.URL,
	}
}
