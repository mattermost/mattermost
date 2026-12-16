// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

package users

import (
	"bytes"
	"hash/fnv"
	"image"
	"image/color"
	"image/draw"
	"image/png"
	"io"
	"os"
	"path"
	"path/filepath"
	"strings"

	"github.com/golang/freetype"
	"github.com/golang/freetype/truetype"

	"github.com/mattermost/mattermost/server/public/model"
	"github.com/mattermost/mattermost/server/v8/channels/utils/fileutils"
	"github.com/mattermost/mattermost/server/v8/platform/shared/filestore"
	xfont "golang.org/x/image/font"
	"golang.org/x/image/math/fixed"
)

const (
	imageProfilePixelDimension = 128
)

func (us *UserService) GetProfileImage(user *model.User) ([]byte, bool, error) {
	if *us.config().FileSettings.DriverName == "" {
		img, err := us.GetDefaultProfileImage(user)
		if err != nil {
			return nil, false, err
		}
		return img, true, nil
	}

	path := path.Join("users", user.Id, "profile.png")
	stored, readErr := us.ReadFile(path)
	if user.LastPictureUpdate != 0 && readErr == nil {
		return stored, false, nil
	}

	img, appErr := us.GetDefaultProfileImage(user)
	if appErr != nil {
		return nil, false, appErr
	}

	if user.LastPictureUpdate == 0 && readErr != nil {
		if _, err := us.writeFile(bytes.NewReader(img), path); err != nil {
			return nil, false, err
		}
	}
	return img, true, nil
}

func (us *UserService) FileBackend() (filestore.FileBackend, error) {
	license := us.license()
	insecure := us.config().ServiceSettings.EnableInsecureOutgoingConnections
	allowedUntrustedInternalConnections := model.SafeDereference(us.config().ServiceSettings.AllowedUntrustedInternalConnections)
	backend, err := filestore.NewFileBackend(filestore.NewFileBackendSettingsFromConfig(&us.config().FileSettings, license != nil && *license.Features.Compliance, insecure != nil && *insecure, allowedUntrustedInternalConnections))
	if err != nil {
		return nil, err
	}
	return backend, nil
}

func (us *UserService) ReadFile(path string) ([]byte, error) {
	backend, err := us.FileBackend()
	if err != nil {
		return nil, err
	}
	result, nErr := backend.ReadFile(path)
	if nErr != nil {
		return nil, nErr
	}
	return result, nil
}

func (us *UserService) writeFile(fr io.Reader, path string) (int64, error) {
	backend, err := us.FileBackend()
	if err != nil {
		return 0, err
	}

	result, nErr := backend.WriteFile(fr, path)
	if nErr != nil {
		return result, nErr
	}
	return result, nil
}

func (us *UserService) GetDefaultProfileImage(user *model.User) ([]byte, error) {
	if user.IsBot {
		return botDefaultImage, nil
	}

	return createProfileImage(user.Username, user.Id, *us.config().FileSettings.InitialFont)
}

func createProfileImage(username string, userID string, initialFont string) ([]byte, error) {
	// Proposal D avatar fallback palette (light-theme fills for white initials;
	// WCAG AA >= 4.5:1 initials contrast and OKLab ΔE >= 10 from US classification markings).
	colors := []color.NRGBA{
		{16, 130, 130, 255}, // teal (#108282)
		{14, 107, 146, 255}, // lagoon (#0e6b92)
		{88, 115, 100, 255}, // jade (#587364)
		{30, 91, 168, 255},  // cornflower (#1e5ba8)
		{123, 62, 196, 255}, // violet (#7b3ec4)
		{148, 38, 168, 255}, // fuchsia (#9426a8)
		{155, 23, 107, 255}, // berry (#9b176b)
		{196, 35, 122, 255}, // pink (#c4237a)
		{156, 109, 43, 255}, // caramel (#9c6d2b)
		{95, 92, 32, 255},   // ochre (#5f5c20)
		{93, 44, 12, 255},   // bark (#5d2c0c)
		{90, 96, 114, 255},  // neutral (#5a6072)
	}

	h := fnv.New32a()
	h.Write([]byte(userID))
	seed := h.Sum32()

	initial := string(strings.ToUpper(username)[0])

	font, err := getFont(initialFont)
	if err != nil {
		return nil, DefaultFontError
	}

	color := colors[int64(seed)%int64(len(colors))]

	dstImg := image.NewRGBA(image.Rect(0, 0, imageProfilePixelDimension, imageProfilePixelDimension))

	draw.Draw(dstImg, dstImg.Bounds(), &image.Uniform{color}, image.Point{}, draw.Src)

	size := float64(imageProfilePixelDimension / 2)

	opts := truetype.Options{}
	opts.Size = size
	face := truetype.NewFace(font, &opts)

	d := &xfont.Drawer{
		Dst:  dstImg,
		Src:  image.White,
		Face: face,
	}

	bounds, advance, ok := face.GlyphBounds([]rune(initial)[0])

	if !ok {
		return nil, GlyphError
	}

	x := (fixed.I(imageProfilePixelDimension) - advance) / 2
	y := (fixed.I(imageProfilePixelDimension) + (bounds.Max.Y - bounds.Min.Y)) / 2

	d.Dot = fixed.Point26_6{
		X: x,
		Y: y,
	}
	d.DrawString(initial)

	buf := new(bytes.Buffer)

	enc := png.Encoder{
		CompressionLevel: png.BestCompression,
	}
	if imgErr := enc.Encode(buf, dstImg); imgErr != nil {
		return nil, ImageEncodingError
	}

	return buf.Bytes(), nil
}

func getFont(initialFont string) (*truetype.Font, error) {
	// Some people have the old default font still set, so just treat that as if they're using the new default
	if initialFont == "luximbi.ttf" {
		initialFont = "nunito-bold.ttf"
	}

	fontDir, _ := fileutils.FindDir("fonts")
	fontBytes, err := os.ReadFile(filepath.Join(fontDir, initialFont))
	if err != nil {
		return nil, err
	}

	return freetype.ParseFont(fontBytes)
}
