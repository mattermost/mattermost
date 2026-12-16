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

	"github.com/mattermost/mattermost/server/public/model"
	"github.com/mattermost/mattermost/server/v8/channels/utils/fileutils"
	"github.com/mattermost/mattermost/server/v8/platform/shared/filestore"
	xfont "golang.org/x/image/font"
	"golang.org/x/image/font/opentype"
	"golang.org/x/image/math/fixed"
)

const (
	imageProfilePixelDimension = 256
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
	data, err := us.ReadFile(path)
	if err == nil {
		return data, false, nil
	}

	img, appErr := us.GetDefaultProfileImage(user)
	if appErr != nil {
		return nil, false, appErr
	}

	if user.LastPictureUpdate == 0 {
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

	return createProfileImage(user.FirstName, user.LastName, user.Username, user.Id, *us.config().FileSettings.InitialFont)
}

func profileInitials(firstName, lastName, username string) string {
	first := []rune(strings.ToUpper(strings.TrimSpace(firstName)))
	last := []rune(strings.ToUpper(strings.TrimSpace(lastName)))
	if len(first) > 0 && len(last) > 0 {
		return string([]rune{first[0], last[0]})
	}
	if len(first) > 0 {
		if len(first) >= 2 {
			return string(first[:2])
		}
		return string(first)
	}
	user := []rune(strings.ToUpper(strings.TrimSpace(username)))
	if len(user) >= 2 {
		return string(user[:2])
	}
	return string(user)
}

func createProfileImage(firstName, lastName, username, userID, initialFont string) ([]byte, error) {
	// Light-theme avatar fallback colours from
	// https://github.com/mattermost/compass-design/pull/450
	// (white initials; OKLab ΔE >= 10 from US classification markings).
	colors := []color.NRGBA{
		{45, 146, 151, 255},  // teal (#2d9297)
		{40, 168, 241, 255},  // lagoon (#28a8f1)
		{97, 125, 100, 255},  // jade (#617d64)
		{21, 87, 132, 255},   // cornflower (#155784)
		{142, 55, 220, 255},  // violet (#8e37dc)
		{189, 12, 174, 255},  // fuchsia (#bd0cae)
		{135, 16, 92, 255},   // berry (#87105c)
		{241, 48, 117, 255},  // pink (#f13075)
		{183, 123, 30, 255},  // caramel (#b77b1e)
		{95, 91, 40, 255},    // ochre (#5f5b28)
		{73, 42, 15, 255},    // bark (#492a0f)
		{154, 161, 173, 255}, // neutral (#9aa1ad)
	}

	h := fnv.New32a()
	h.Write([]byte(userID))
	seed := h.Sum32()

	initials := profileInitials(firstName, lastName, username)

	font, err := getFont(initialFont)
	if err != nil {
		return nil, DefaultFontError
	}

	color := colors[int64(seed)%int64(len(colors))]

	dstImg := image.NewRGBA(image.Rect(0, 0, imageProfilePixelDimension, imageProfilePixelDimension))

	draw.Draw(dstImg, dstImg.Bounds(), &image.Uniform{color}, image.Point{}, draw.Src)

	size := float64(imageProfilePixelDimension) * 0.40

	face, err := opentype.NewFace(font, &opentype.FaceOptions{
		Size:    size,
		DPI:     72,
		Hinting: xfont.HintingFull,
	})
	if err != nil {
		return nil, DefaultFontError
	}
	defer face.Close()

	d := &xfont.Drawer{
		Dst:  dstImg,
		Src:  image.White,
		Face: face,
	}

	hasAllGlyphs := func(s string) bool {
		for _, r := range s {
			if _, _, ok := face.GlyphBounds(r); !ok {
				return false
			}
		}
		return true
	}

	if !hasAllGlyphs(initials) {
		initials = profileInitials("", "", username)
		if !hasAllGlyphs(initials) {
			return nil, GlyphError
		}
	}

	bounds, advance := d.BoundString(initials)

	x := (fixed.I(imageProfilePixelDimension) - advance) / 2
	y := (fixed.I(imageProfilePixelDimension) - (bounds.Min.Y + bounds.Max.Y)) / 2

	d.Dot = fixed.Point26_6{
		X: x,
		Y: y,
	}
	d.DrawString(initials)

	buf := new(bytes.Buffer)

	enc := png.Encoder{
		CompressionLevel: png.BestCompression,
	}
	if imgErr := enc.Encode(buf, dstImg); imgErr != nil {
		return nil, ImageEncodingError
	}

	return buf.Bytes(), nil
}

func getFont(initialFont string) (*opentype.Font, error) {
	// Treat old default fonts as the new default Metropolis SemiBold font.
	if initialFont == "luximbi.ttf" || initialFont == "nunito-bold.ttf" {
		initialFont = "metropolis-semibold.otf"
	}

	fontDir, _ := fileutils.FindDir("fonts")
	fontBytes, err := os.ReadFile(filepath.Join(fontDir, initialFont))
	if err != nil {
		return nil, err
	}

	return opentype.Parse(fontBytes)
}
