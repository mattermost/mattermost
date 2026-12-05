// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

package app

import (
	"bytes"
	"image"
	"image/png"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/mattermost/mattermost/server/public/model"
)

func TestRegenerateFileImages(t *testing.T) {
	mainHelper.Parallel(t)
	th := Setup(t)
	original := image.NewRGBA(image.Rect(0, 0, 200, 100))
	var encoded bytes.Buffer
	require.NoError(t, png.Encode(&encoded, original))

	newFile := func(t *testing.T) *model.FileInfo {
		t.Helper()
		id := model.NewId()
		info := &model.FileInfo{
			Id:            id,
			MimeType:      "image/png",
			Path:          id + "/image.png",
			PreviewPath:   id + "/image_preview.png",
			ThumbnailPath: id + "/image_thumb.png",
		}
		t.Cleanup(func() {
			for _, path := range []string{info.Path, info.PreviewPath, info.ThumbnailPath} {
				_ = th.App.RemoveFile(path)
			}
		})
		return info
	}

	t.Run("restores both missing files and preserves existing objects on retry", func(t *testing.T) {
		info := newFile(t)
		_, appErr := th.App.WriteFile(bytes.NewReader(encoded.Bytes()), info.Path)
		require.Nil(t, appErr)

		require.NoError(t, th.App.RegenerateFileImages(th.Context, info))

		preview, appErr := th.App.ReadFile(info.PreviewPath)
		require.Nil(t, appErr)
		previewImage, err := png.Decode(bytes.NewReader(preview))
		require.NoError(t, err)
		require.Equal(t, original.Bounds().Size(), previewImage.Bounds().Size())

		thumb, appErr := th.App.ReadFile(info.ThumbnailPath)
		require.Nil(t, appErr)
		thumbImage, err := png.Decode(bytes.NewReader(thumb))
		require.NoError(t, err)
		require.Equal(t, image.Pt(120, 60), thumbImage.Bounds().Size())

		// Use a valid, different preview so a rewrite is detectable.
		_, appErr = th.App.WriteFile(bytes.NewReader(thumb), info.PreviewPath)
		require.Nil(t, appErr)
		require.Nil(t, th.App.RemoveFile(info.ThumbnailPath))
		require.NoError(t, th.App.RegenerateFileImages(th.Context, info))

		gotPreview, appErr := th.App.ReadFile(info.PreviewPath)
		require.Nil(t, appErr)
		require.Equal(t, thumb, gotPreview)
		gotThumb, appErr := th.App.ReadFile(info.ThumbnailPath)
		require.Nil(t, appErr)
		require.Equal(t, thumb, gotThumb)
	})

	t.Run("reports a missing original without creating derivatives", func(t *testing.T) {
		info := newFile(t)
		require.ErrorContains(t, th.App.RegenerateFileImages(th.Context, info), "open original")

		for _, path := range []string{info.PreviewPath, info.ThumbnailPath} {
			exists, appErr := th.App.FileExists(path)
			require.Nil(t, appErr)
			require.False(t, exists)
		}
	})
}
