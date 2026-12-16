// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

package users

import (
	"bytes"
	"image"
	"image/color"
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/mattermost/mattermost/server/public/model"
)

func TestCreateProfileImage(t *testing.T) {
	b, err := createProfileImage("Corey Hulen", "eo1zkdr96pdj98pjmq8zy35wba", "nunito-bold.ttf")
	require.NoError(t, err)

	rdr := bytes.NewReader(b)
	img, _, err2 := image.Decode(rdr)
	require.NoError(t, err2)

	colorful := color.RGBA{155, 23, 107, 255}

	require.Equal(t, colorful, img.At(1, 1), "Failed to create correct color")
}

func TestGetProfileImageGeneratedDefault(t *testing.T) {
	user := &model.User{
		Id:                "eo1zkdr96pdj98pjmq8zy35wba",
		Username:          "coreyhulen",
		LastPictureUpdate: 0,
	}
	expectedColor := color.RGBA{155, 23, 107, 255}

	t.Run("empty file driver returns generated default with readFailed true", func(t *testing.T) {
		cfg := &model.Config{}
		cfg.SetDefaults()
		cfg.FileSettings.DriverName = model.NewPointer("")
		cfg.FileSettings.InitialFont = model.NewPointer("nunito-bold.ttf")

		us := &UserService{
			config:  func() *model.Config { return cfg },
			license: func() *model.License { return nil },
		}

		data, readFailed, err := us.GetProfileImage(user)
		require.NoError(t, err)
		require.True(t, readFailed)

		img, _, err := image.Decode(bytes.NewReader(data))
		require.NoError(t, err)
		require.Equal(t, expectedColor, img.At(1, 1))
	})

	t.Run("configured file driver skips stored copy and does not write when LastPictureUpdate is 0", func(t *testing.T) {
		dir := t.TempDir()
		cfg := &model.Config{}
		cfg.SetDefaults()
		cfg.FileSettings.DriverName = model.NewPointer(model.ImageDriverLocal)
		cfg.FileSettings.Directory = model.NewPointer(dir)
		cfg.FileSettings.InitialFont = model.NewPointer("nunito-bold.ttf")

		us := &UserService{
			config:  func() *model.Config { return cfg },
			license: func() *model.License { return nil },
		}

		storedPath := filepath.Join(dir, "users", user.Id, "profile.png")

		data, readFailed, err := us.GetProfileImage(user)
		require.NoError(t, err)
		require.True(t, readFailed)
		_, statErr := os.Stat(storedPath)
		require.True(t, os.IsNotExist(statErr), "default avatar must not be written to file storage")

		img, _, err := image.Decode(bytes.NewReader(data))
		require.NoError(t, err)
		require.Equal(t, expectedColor, img.At(1, 1))

		// Even if an older stored default exists on disk, LastPictureUpdate == 0 must ignore it.
		require.NoError(t, os.MkdirAll(filepath.Dir(storedPath), 0o755))
		require.NoError(t, os.WriteFile(storedPath, []byte("stale-legacy-image"), 0o644))

		data, readFailed, err = us.GetProfileImage(user)
		require.NoError(t, err)
		require.True(t, readFailed)
		img, _, err = image.Decode(bytes.NewReader(data))
		require.NoError(t, err)
		require.Equal(t, expectedColor, img.At(1, 1))
	})
}
