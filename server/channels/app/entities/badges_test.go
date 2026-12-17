// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

package entities

import (
	"fmt"
	"slices"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/mattermost/mattermost/server/public/model"
)

func registerBadgedMark(t *testing.T, owner string, badge *model.EntityBadge) {
	t.Helper()
	t.Cleanup(func() { RemoveOwner(owner) })
	require.NoError(t, AddType(owner, &model.EntityType{Name: "mark", DisplayName: "Mark", Badge: badge}))
	require.NoError(t, AddMatcher(owner, &model.EntityMatcher{
		Name:    "mark.scan",
		Type:    "mark",
		Pattern: `MARK-[0-9]{4}`,
	}))
}

func presentedMark(t *testing.T) *model.PostEntity {
	t.Helper()
	found, _ := Detect("see MARK-1001")
	require.Len(t, found, 1)
	shown := Present(found, ReadContext{})
	require.Len(t, shown, 1)
	return shown[0]
}

func TestStaticTypeBadgeIsStampedOnMentions(t *testing.T) {
	tests := []struct {
		name  string
		badge *model.EntityBadge
	}{
		{name: "text with color", badge: &model.EntityBadge{Text: "CVE", Color: model.EntityBadgeColorCritical}},
		{name: "text without color", badge: &model.EntityBadge{Text: "T"}},
		{name: "text with a dot", badge: &model.EntityBadge{Text: "9.8", Color: model.EntityBadgeColorHigh}},
		{name: "icon with color", badge: &model.EntityBadge{Icon: "shield-alert-outline", Color: model.EntityBadgeColorHigh}},
		{name: "icon without color", badge: &model.EntityBadge{Icon: "shield-outline"}},
		{name: "color none", badge: &model.EntityBadge{Text: "N", Color: model.EntityBadgeColorNone}},
		{name: "color low", badge: &model.EntityBadge{Text: "L", Color: model.EntityBadgeColorLow}},
		{name: "color medium", badge: &model.EntityBadge{Text: "M", Color: model.EntityBadgeColorMedium}},
		{name: "color high", badge: &model.EntityBadge{Text: "H", Color: model.EntityBadgeColorHigh}},
		{name: "color critical", badge: &model.EntityBadge{Text: "C", Color: model.EntityBadgeColorCritical}},
	}
	for i, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			registerBadgedMark(t, fmt.Sprintf("com.example.badges.stamp%d", i), tc.badge)
			assert.Equal(t, tc.badge, presentedMark(t).Badge)
		})
	}

	for i, icon := range allowedBadgeIcons() {
		t.Run("allowed icon "+icon, func(t *testing.T) {
			registerBadgedMark(t, fmt.Sprintf("com.example.badges.icon%d", i), &model.EntityBadge{Icon: icon, Color: model.EntityBadgeColorMedium})
			badge := presentedMark(t).Badge
			require.NotNil(t, badge)
			assert.Equal(t, icon, badge.Icon)
			assert.Empty(t, badge.Text)
			assert.Equal(t, model.EntityBadgeColorMedium, badge.Color)
		})
	}

	t.Run("no badge on the type", func(t *testing.T) {
		registerBadgedMark(t, "com.example.badges.none", nil)
		assert.Nil(t, presentedMark(t).Badge)
	})
}

// allowedBadgeIcons lists the allowlist so a new icon is covered automatically.
func allowedBadgeIcons() []string {
	icons := make([]string, 0, len(model.EntityBadgeIcons))
	for icon := range model.EntityBadgeIcons {
		icons = append(icons, icon)
	}
	slices.Sort(icons)
	return icons
}

func TestStampedBadgeIsACopy(t *testing.T) {
	registerBadgedMark(t, "com.example.badges.copy", &model.EntityBadge{Text: "C", Color: model.EntityBadgeColorCritical})

	first := presentedMark(t)
	first.Badge.Text = "X"
	first.Badge.Color = model.EntityBadgeColorLow

	again := presentedMark(t)
	assert.Equal(t, &model.EntityBadge{Text: "C", Color: model.EntityBadgeColorCritical}, again.Badge)
}

func TestFirstTypeWithABadgeSuppliesTheMentionBadge(t *testing.T) {
	const owner = "com.example.badges.order"
	t.Cleanup(func() { RemoveOwner(owner) })
	require.NoError(t, AddType(owner, &model.EntityType{Name: "plain", DisplayName: "Plain"}))
	require.NoError(t, AddType(owner, &model.EntityType{Name: "badged", DisplayName: "Badged", Badge: &model.EntityBadge{Icon: "lock-outline", Color: model.EntityBadgeColorLow}}))
	require.NoError(t, AddMatcher(owner, &model.EntityMatcher{Name: "badged.scan", Type: "badged", Pattern: `ORDER-[0-9]{4}`}))

	list := []*model.PostEntity{{
		MatcherID: owner + ":badged.scan",
		TypeIDs:   []string{owner + ":plain", owner + ":badged"},
		Value:     "ORDER-1001",
	}}
	shown := Present(list, ReadContext{})
	require.Len(t, shown, 1)
	assert.Equal(t, &model.EntityBadge{Icon: "lock-outline", Color: model.EntityBadgeColorLow}, shown[0].Badge)
	assert.Nil(t, list[0].Badge, "the stored entity is not modified")
}

func TestInvalidTypeBadgeIsRejected(t *testing.T) {
	tests := []struct {
		name  string
		badge *model.EntityBadge
	}{
		{name: "empty", badge: &model.EntityBadge{}},
		{name: "text and icon", badge: &model.EntityBadge{Text: "9.8", Icon: "shield-outline"}},
		{name: "unknown icon", badge: &model.EntityBadge{Icon: "not-a-glyph"}},
		{name: "css color", badge: &model.EntityBadge{Text: "H", Color: "#cc0500"}},
		{name: "unknown color", badge: &model.EntityBadge{Text: "H", Color: "purple"}},
		{name: "text too long", badge: &model.EntityBadge{Text: "12345"}},
		{name: "text with a symbol", badge: &model.EntityBadge{Text: "9/8"}},
	}
	for i, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			owner := fmt.Sprintf("com.example.badges.bad%d", i)
			t.Cleanup(func() { RemoveOwner(owner) })
			require.Error(t, AddType(owner, &model.EntityType{Name: "mark", DisplayName: "Mark", Badge: tc.badge}))
		})
	}
}

func TestChangingATypeBadgeChangesTheGeneration(t *testing.T) {
	const owner = "com.example.badges.generation"
	registerBadgedMark(t, owner, &model.EntityBadge{Text: "A", Color: model.EntityBadgeColorLow})
	before := PatternGeneration()

	require.NoError(t, AddType(owner, &model.EntityType{Name: "mark", DisplayName: "Mark", Badge: &model.EntityBadge{Text: "A", Color: model.EntityBadgeColorHigh}}))
	colorChanged := PatternGeneration()
	assert.NotEqual(t, before, colorChanged)

	require.NoError(t, AddType(owner, &model.EntityType{Name: "mark", DisplayName: "Mark", Badge: &model.EntityBadge{Icon: "shield-outline", Color: model.EntityBadgeColorHigh}}))
	assert.NotEqual(t, colorChanged, PatternGeneration())
}
