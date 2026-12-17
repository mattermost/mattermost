// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

package app

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/mattermost/mattermost/server/public/model"
	"github.com/mattermost/mattermost/server/v8/channels/app/entities"
)

func testMapPreviews(title string) []model.MapPreviewEmbedData {
	return []model.MapPreviewEmbedData{{Title: title, Kind: "cot", EntityTypeID: "cot", EntityValue: "uid-1"}}
}

func TestEntityMapPreviewsProp(t *testing.T) {
	mainHelper.Parallel(t)
	th := Setup(t).InitBasic(t)

	newPost := func(props model.StringInterface) *model.Post {
		return &model.Post{
			ChannelId: th.BasicChannel.Id,
			UserId:    th.BasicUser.Id,
			Message:   "track " + model.NewId(),
			Props:     props,
		}
	}
	previewCount := func(p *model.Post) int {
		return len(model.ParsePostEntityMapPreviews(p.GetProp(model.PostPropsEntityMapPreviews), p.Id))
	}

	t.Run("a client-created post cannot carry the prop", func(t *testing.T) {
		created, _, err := th.App.CreatePost(th.Context, newPost(model.StringInterface{
			model.PostPropsEntityMapPreviews: testMapPreviews("forged"),
		}), th.BasicChannel, model.CreatePostFlags{})
		require.Nil(t, err)
		assert.Nil(t, created.GetProp(model.PostPropsEntityMapPreviews))
	})

	t.Run("a plugin-created post keeps it and emits a map_preview embed", func(t *testing.T) {
		created, _, err := th.App.CreatePost(th.Context, newPost(nil), th.BasicChannel, model.CreatePostFlags{
			FromPlugin:        true,
			EntityMapPreviews: testMapPreviews("Track"),
		})
		require.Nil(t, err)
		require.Equal(t, 1, previewCount(created))
		assert.IsType(t, []any{}, created.GetProp(model.PostPropsEntityMapPreviews), "plugins cannot decode the typed slice")

		withMeta := created
		var found bool
		for _, embed := range withMeta.Metadata.Embeds {
			if embed.Type == model.PostEmbedMapPreview {
				found = true
				data, ok := embed.Data.(*model.MapPreviewEmbedData)
				require.True(t, ok)
				assert.Equal(t, created.Id, data.PostID)
			}
		}
		assert.True(t, found, "map_preview embed missing")
	})

	t.Run("a client edit preserves the prop only while the content is unchanged", func(t *testing.T) {
		created, _, err := th.App.CreatePost(th.Context, newPost(nil), th.BasicChannel, model.CreatePostFlags{
			FromPlugin:        true,
			EntityMapPreviews: testMapPreviews("Track"),
		})
		require.Nil(t, err)

		pin := created.Clone()
		pin.IsPinned = true
		pin.Props = model.StringInterface{model.PostPropsEntityMapPreviews: testMapPreviews("forged")}
		pinned, _, err := th.App.UpdatePost(th.Context, pin, &model.UpdatePostOptions{})
		require.Nil(t, err)
		require.Equal(t, 1, previewCount(pinned))
		assert.Equal(t, "Track", model.ParsePostEntityMapPreviews(pinned.GetProp(model.PostPropsEntityMapPreviews), pinned.Id)[0].Title)

		edit := pinned.Clone()
		edit.Message = "edited " + model.NewId()
		edited, _, err := th.App.UpdatePost(th.Context, edit, &model.UpdatePostOptions{})
		require.Nil(t, err)
		assert.Zero(t, previewCount(edited))
	})

	t.Run("a plugin update can replace or clear the prop", func(t *testing.T) {
		created, _, err := th.App.CreatePost(th.Context, newPost(nil), th.BasicChannel, model.CreatePostFlags{
			FromPlugin:        true,
			EntityMapPreviews: testMapPreviews("Track"),
		})
		require.Nil(t, err)

		replace := created.Clone()
		replace.Message = "edited " + model.NewId()
		replace.Props = model.StringInterface{model.PostPropsEntityMapPreviews: testMapPreviews("Track v2")}
		updated, _, err := th.App.UpdatePost(th.Context, replace, &model.UpdatePostOptions{AllowEntityMapPreviewsUpdate: true})
		require.Nil(t, err)
		require.Equal(t, 1, previewCount(updated))
		assert.IsType(t, []any{}, updated.GetProp(model.PostPropsEntityMapPreviews), "plugins cannot decode the typed slice")
		assert.Equal(t, "Track v2", model.ParsePostEntityMapPreviews(updated.GetProp(model.PostPropsEntityMapPreviews), updated.Id)[0].Title)

		cleared := updated.Clone()
		cleared.Message = "again " + model.NewId()
		cleared.Props = model.StringInterface{}
		cleared, _, err = th.App.UpdatePost(th.Context, cleared, &model.UpdatePostOptions{AllowEntityMapPreviewsUpdate: true})
		require.Nil(t, err)
		assert.Zero(t, previewCount(cleared))
	})
}

func TestLookupRemoteNeedsNoMatcher(t *testing.T) {
	const pluginID = "com.example.mapcard"
	typeID := pluginID + ":track"
	t.Cleanup(func() { entities.RemoveOwner(pluginID) })
	require.NoError(t, entities.AddType(pluginID, &model.EntityType{Name: "track", DisplayName: "Track"}))
	require.NoError(t, entities.AddProvider(pluginID, &model.EntityProvider{
		Name:    "card",
		Types:   []string{typeID},
		HasCard: true,
	}))

	require.NotNil(t, entities.LookupRemote(typeID))
	require.Nil(t, entities.LookupRemote(pluginID+":unknown"))
}
