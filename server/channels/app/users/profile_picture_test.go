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

func TestProfileInitials(t *testing.T) {
	tests := []struct {
		name      string
		firstName string
		lastName  string
		username  string
		expected  string
	}{
		{"first and last name", "Jordan", "Lee", "jlee", "JL"},
		{"first name only", "Jordan", "", "jlee", "JO"},
		{"username fallback", "", "", "jlee", "JL"},
		{"single-letter first name", "J", "", "jlee", "J"},
		{"single-letter username", "", "", "x", "X"},
		{"whitespace and unicode", "  Élodie ", " Dupont ", "ed", "ÉD"},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			require.Equal(t, tc.expected, profileInitials(tc.firstName, tc.lastName, tc.username))
		})
	}
}

func TestCreateProfileImage(t *testing.T) {
	b, err := createProfileImage("Corey", "Hulen", "coreyhulen", "eo1zkdr96pdj98pjmq8zy35wba", "metropolis-semibold.otf")
	require.NoError(t, err)

	rdr := bytes.NewReader(b)
	img, _, err2 := image.Decode(rdr)
	require.NoError(t, err2)

	colorful := color.RGBA{135, 16, 92, 255}

	require.Equal(t, image.Rect(0, 0, imageProfilePixelDimension, imageProfilePixelDimension), img.Bounds(), "Failed to create image with expected dimensions")
	require.Equal(t, colorful, img.At(1, 1), "Failed to create correct color")

	t.Run("falls back to username initials when name glyphs are missing from font", func(t *testing.T) {
		cjkImgBytes, cjkErr := createProfileImage("李", "雷", "lilei", "eo1zkdr96pdj98pjmq8zy35wba", "metropolis-semibold.otf")
		require.NoError(t, cjkErr)

		cjkImg, _, decodeErr := image.Decode(bytes.NewReader(cjkImgBytes))
		require.NoError(t, decodeErr)
		require.Equal(t, image.Rect(0, 0, imageProfilePixelDimension, imageProfilePixelDimension), cjkImg.Bounds())
		require.Equal(t, colorful, cjkImg.At(1, 1))
	})
}

func TestGetProfileImageGeneratedDefault(t *testing.T) {
	user := &model.User{
		Id:                "eo1zkdr96pdj98pjmq8zy35wba",
		Username:          "coreyhulen",
		LastPictureUpdate: 0,
	}
	expectedColor := color.RGBA{135, 16, 92, 255}

	t.Run("empty file driver returns generated default with readFailed true", func(t *testing.T) {
		cfg := &model.Config{}
		cfg.SetDefaults()
		cfg.FileSettings.DriverName = model.NewPointer("")
		cfg.FileSettings.InitialFont = model.NewPointer("metropolis-semibold.otf")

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

	t.Run("configured file driver writes a missing default once and serves a stored copy", func(t *testing.T) {
		dir := t.TempDir()
		cfg := &model.Config{}
		cfg.SetDefaults()
		cfg.FileSettings.DriverName = model.NewPointer(model.ImageDriverLocal)
		cfg.FileSettings.Directory = model.NewPointer(dir)
		cfg.FileSettings.InitialFont = model.NewPointer("metropolis-semibold.otf")

		us := &UserService{
			config:  func() *model.Config { return cfg },
			license: func() *model.License { return nil },
		}

		storedPath := filepath.Join(dir, "users", user.Id, "profile.png")

		data, readFailed, err := us.GetProfileImage(user)
		require.NoError(t, err)
		require.True(t, readFailed)
		_, statErr := os.Stat(storedPath)
		require.NoError(t, statErr, "missing default should be written once")

		img, _, err := image.Decode(bytes.NewReader(data))
		require.NoError(t, err)
		require.Equal(t, expectedColor, img.At(1, 1))

		stored := []byte("stored-picture")
		require.NoError(t, os.WriteFile(storedPath, stored, 0o644))

		data, readFailed, err = us.GetProfileImage(user)
		require.NoError(t, err)
		require.False(t, readFailed)
		require.Equal(t, stored, data)
	})
}
