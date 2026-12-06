// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

package app

import (
	"bytes"
	"errors"
	"fmt"
	"image"
	"io"

	"github.com/mattermost/mattermost/server/public/model"
	"github.com/mattermost/mattermost/server/public/shared/mlog"
	"github.com/mattermost/mattermost/server/public/shared/request"
	"github.com/mattermost/mattermost/server/v8/channels/app/imaging"
	"github.com/mattermost/mattermost/server/v8/platform/shared/filestore"
)

// RegenerateFileImages restores missing preview and thumbnail objects at the
// paths recorded in info. Existing objects and FileInfo metadata are preserved.
// Callers must authorize access to the file before invoking this method.
func (a *App) RegenerateFileImages(rctx request.CTX, info *model.FileInfo) error {
	if info == nil || info.Path == "" || !info.IsImage() || info.IsSvg() {
		return errors.New("file has no supported original image")
	}
	if info.PreviewPath == "" && info.ThumbnailPath == "" {
		return errors.New("file has no preview or thumbnail storage path")
	}

	_, err, _ := a.ch.imageRegeneration.Do(info.Path, func() (any, error) {
		return nil, a.regenerateMissingFileImages(rctx, info)
	})
	return err
}

func (a *App) regenerateMissingFileImages(rctx request.CTX, info *model.FileInfo) error {
	images := []struct {
		kind     string
		path     string
		generate func(image.Image) image.Image
	}{
		{"preview", info.PreviewPath, func(img image.Image) image.Image {
			return imaging.GeneratePreview(img, imagePreviewWidth)
		}},
		{"thumbnail", info.ThumbnailPath, func(img image.Image) image.Image {
			return imaging.GenerateThumbnail(img, imageThumbnailWidth, imageThumbnailHeight)
		}},
	}

	var missing []int
	var result error
	for i, derivative := range images {
		if derivative.path == "" {
			continue
		}
		exists, err := a.FileExists(derivative.path)
		switch {
		case err != nil:
			result = errors.Join(result, fmt.Errorf("check %s for file %s: %w", derivative.kind, info.Id, err))
		case !exists:
			missing = append(missing, i)
		}
	}
	if len(missing) == 0 {
		return result
	}

	original, readErr := a.FileReader(info.Path)
	if readErr != nil {
		return errors.Join(result, fmt.Errorf("open original for file %s: %w", info.Id, readErr))
	}
	defer original.Close()

	img, format, release, err := prepareImage(rctx, a.ch.imgDecoder, original)
	if err != nil {
		return errors.Join(result, fmt.Errorf("prepare original for file %s: %w", info.Id, err))
	}
	defer release()

	for _, i := range missing {
		derivative := images[i]
		var encoded bytes.Buffer
		resized := derivative.generate(img)
		if format == "png" {
			err = a.ch.imgEncoder.EncodePNG(&encoded, resized)
		} else {
			err = a.ch.imgEncoder.EncodeJPEG(&encoded, resized, jpegEncQuality)
		}
		if err == nil {
			err = a.writeRegeneratedFileImage(rctx, &encoded, derivative.path)
		}
		if err != nil {
			result = errors.Join(result, fmt.Errorf("regenerate %s for file %s: %w", derivative.kind, info.Id, err))
		}
	}
	return result
}

func (a *App) writeRegeneratedFileImage(rctx request.CTX, data io.Reader, path string) error {
	if _, local := a.FileBackend().(*filestore.LocalFileBackend); !local {
		if _, err := a.WriteFile(data, path); err != nil {
			return err
		}
		return nil
	}

	// Publish local derivatives by renaming a complete file so a download
	// cannot read a partially written image.
	tempPath := path + ".regenerating-" + model.NewId()
	published := false
	defer func() {
		if published {
			return
		}
		if err := a.RemoveFile(tempPath); err != nil && !filestore.IsFileNotFound(err) {
			rctx.Logger().Warn("Failed to remove temporary image", mlog.String("path", tempPath), mlog.Err(err))
		}
	}()

	if _, err := a.WriteFile(data, tempPath); err != nil {
		return err
	}
	if err := a.MoveFile(tempPath, path); err != nil {
		return err
	}
	published = true
	return nil
}
