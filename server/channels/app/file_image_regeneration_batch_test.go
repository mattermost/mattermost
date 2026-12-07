// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

package app

import (
	"bytes"
	"image"
	"image/png"
	"sync"
	"sync/atomic"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/mattermost/mattermost/server/public/model"
)

func TestRegenerateFileImagesForIds(t *testing.T) {
	mainHelper.Parallel(t)
	th := Setup(t).InitBasic(t)

	var pngData bytes.Buffer
	require.NoError(t, png.Encode(&pngData, image.NewRGBA(image.Rect(0, 0, 200, 100))))

	// saveFile stores a FileInfo whose preview and thumbnail are missing from
	// the file store. If original is not nil, it is written as the original.
	saveFile := func(t *testing.T, mimeType string, original []byte) *model.FileInfo {
		t.Helper()
		id := model.NewId()
		info := &model.FileInfo{
			Id:              id,
			CreatorId:       th.BasicUser.Id,
			PostId:          th.BasicPost.Id,
			ChannelId:       th.BasicChannel.Id,
			Name:            "image.png",
			MimeType:        mimeType,
			Path:            id + "/image.png",
			PreviewPath:     id + "/image_preview.png",
			ThumbnailPath:   id + "/image_thumb.png",
			HasPreviewImage: true,
		}
		if !info.IsImage() {
			info.Name = "notes.txt"
			info.Path = id + "/notes.txt"
			info.PreviewPath = ""
			info.ThumbnailPath = ""
			info.HasPreviewImage = false
		}
		info, err := th.App.Srv().Store().FileInfo().Save(th.Context, info)
		require.NoError(t, err)

		if original != nil {
			_, appErr := th.App.WriteFile(bytes.NewReader(original), info.Path)
			require.Nil(t, appErr)
		}
		t.Cleanup(func() {
			for _, path := range []string{info.Path, info.PreviewPath, info.ThumbnailPath} {
				if path != "" {
					_ = th.App.RemoveFile(path)
				}
			}
		})
		return info
	}

	getInfo := func(t *testing.T, id string) *model.FileInfo {
		t.Helper()
		info, err := th.App.Srv().Store().FileInfo().GetFromMaster(id)
		require.NoError(t, err)
		return info
	}

	requireExists := func(t *testing.T, path string) {
		t.Helper()
		exists, appErr := th.App.FileExists(path)
		require.Nil(t, appErr)
		require.True(t, exists, "expected %s to exist", path)
	}

	t.Run("regenerates the images of a file whose original exists", func(t *testing.T) {
		info := saveFile(t, "image/png", pngData.Bytes())

		results := th.App.RegenerateFileImagesForIds(th.Context, []string{info.Id})

		require.Equal(t, []*model.RegenerateFileImagesResult{
			{FileId: info.Id, Status: model.RegenerateFileImagesStatusOK},
		}, results)
		requireExists(t, info.PreviewPath)
		requireExists(t, info.ThumbnailPath)
		assert.True(t, getInfo(t, info.Id).HasPreviewImage)
	})

	t.Run("reports an unknown file id as not found", func(t *testing.T) {
		id := model.NewId()

		results := th.App.RegenerateFileImagesForIds(th.Context, []string{id})

		require.Equal(t, []*model.RegenerateFileImagesResult{
			{FileId: id, Status: model.RegenerateFileImagesStatusNotFound},
		}, results)
	})

	t.Run("disables the images of a file whose original is missing", func(t *testing.T) {
		info := saveFile(t, "image/png", nil)

		results := th.App.RegenerateFileImagesForIds(th.Context, []string{info.Id})

		require.Len(t, results, 1)
		assert.Equal(t, model.RegenerateFileImagesStatusDisabled, results[0].Status)
		assert.Equal(t, "original file is missing", results[0].Error)

		updated := getInfo(t, info.Id)
		assert.False(t, updated.HasPreviewImage)
		assert.Empty(t, updated.PreviewPath)
		assert.Empty(t, updated.ThumbnailPath)
		assert.Greater(t, updated.UpdateAt, info.UpdateAt)
	})

	t.Run("skips a file that is not an image and leaves it unchanged", func(t *testing.T) {
		info := saveFile(t, "text/plain", []byte("hello"))

		results := th.App.RegenerateFileImagesForIds(th.Context, []string{info.Id})

		require.Equal(t, []*model.RegenerateFileImagesResult{
			{FileId: info.Id, Status: model.RegenerateFileImagesStatusSkipped},
		}, results)
		assert.Equal(t, info.UpdateAt, getInfo(t, info.Id).UpdateAt)
	})

	t.Run("leaves a file unchanged when its original cannot be decoded", func(t *testing.T) {
		info := saveFile(t, "image/png", []byte("not a png"))

		results := th.App.RegenerateFileImagesForIds(th.Context, []string{info.Id})

		require.Len(t, results, 1)
		assert.Equal(t, model.RegenerateFileImagesStatusFailed, results[0].Status)
		assert.NotEmpty(t, results[0].Error)

		unchanged := getInfo(t, info.Id)
		assert.True(t, unchanged.HasPreviewImage)
		assert.Equal(t, info.PreviewPath, unchanged.PreviewPath)
		assert.Equal(t, info.ThumbnailPath, unchanged.ThumbnailPath)
	})

	t.Run("reports each file of a mixed list in the order given", func(t *testing.T) {
		good := saveFile(t, "image/png", pngData.Bytes())
		lost := saveFile(t, "image/png", nil)
		text := saveFile(t, "text/plain", []byte("hello"))
		unknown := model.NewId()

		results := th.App.RegenerateFileImagesForIds(th.Context, []string{good.Id, lost.Id, text.Id, unknown})

		require.Len(t, results, 4)
		statuses := make([]model.RegenerateFileImagesStatus, len(results))
		for i, result := range results {
			statuses[i] = result.Status
		}
		assert.Equal(t, []model.RegenerateFileImagesStatus{
			model.RegenerateFileImagesStatusOK,
			model.RegenerateFileImagesStatusDisabled,
			model.RegenerateFileImagesStatusSkipped,
			model.RegenerateFileImagesStatusNotFound,
		}, statuses)
		assert.Equal(t, []string{good.Id, lost.Id, text.Id, unknown},
			[]string{results[0].FileId, results[1].FileId, results[2].FileId, results[3].FileId})
	})

	t.Run("processes a repeated file id only once", func(t *testing.T) {
		info := saveFile(t, "image/png", pngData.Bytes())
		other := saveFile(t, "image/png", pngData.Bytes())

		results := th.App.RegenerateFileImagesForIds(th.Context, []string{info.Id, other.Id, info.Id, info.Id})

		require.Len(t, results, 2)
		assert.Equal(t, info.Id, results[0].FileId)
		assert.Equal(t, other.Id, results[1].FileId)
	})
}

func TestForEachWithLimit(t *testing.T) {
	mainHelper.Parallel(t)

	t.Run("never runs more than limit calls at once", func(t *testing.T) {
		const n, limit = 20, 3
		var running, maxRunning atomic.Int32
		// Hold every call until limit calls are running, so the test fails
		// if the cap lets more through rather than passing by luck.
		var reached sync.Once
		allStarted := make(chan struct{})

		var mut sync.Mutex
		seen := make([]int, 0, n)

		forEachWithLimit(n, limit, func(i int) {
			now := running.Add(1)
			defer running.Add(-1)
			for {
				old := maxRunning.Load()
				if now <= old || maxRunning.CompareAndSwap(old, now) {
					break
				}
			}
			if now == limit {
				reached.Do(func() { close(allStarted) })
			}
			<-allStarted

			mut.Lock()
			seen = append(seen, i)
			mut.Unlock()
		})

		assert.Equal(t, int32(limit), maxRunning.Load())
		assert.ElementsMatch(t, []int{0, 1, 2, 3, 4, 5, 6, 7, 8, 9, 10, 11, 12, 13, 14, 15, 16, 17, 18, 19}, seen)
	})

	t.Run("does nothing for an empty list", func(t *testing.T) {
		called := false
		forEachWithLimit(0, 3, func(int) { called = true })
		assert.False(t, called)
	})
}
