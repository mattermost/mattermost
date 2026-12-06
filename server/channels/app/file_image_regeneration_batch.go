// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

package app

import (
	"errors"
	"sync"

	"github.com/mattermost/mattermost/server/public/model"
	"github.com/mattermost/mattermost/server/public/shared/mlog"
	"github.com/mattermost/mattermost/server/public/shared/request"
	"github.com/mattermost/mattermost/server/v8/channels/store"
)

// regenerateFileImagesConcurrency caps how many files one request regenerates
// at a time. Decoding and resizing an image is CPU and memory heavy, so a
// large list must not start them all at once.
const regenerateFileImagesConcurrency = 4

// RegenerateFileImagesForIds regenerates missing previews and thumbnails for
// the given files and reports one result per distinct file id, in the order
// the ids were given. Each file is processed at most once per call, however
// often its id repeats. If a file's original is gone, its preview and
// thumbnail are turned off so clients fall back to a generic icon.
// Callers must check that the session may manage the system.
func (a *App) RegenerateFileImagesForIds(rctx request.CTX, fileIds []string) []*model.RegenerateFileImagesResult {
	ids := model.RemoveDuplicateStringsNonSort(fileIds)
	results := make([]*model.RegenerateFileImagesResult, len(ids))

	forEachWithLimit(len(ids), regenerateFileImagesConcurrency, func(i int) {
		results[i] = a.regenerateFileImagesForId(rctx, ids[i])
	})

	return results
}

// forEachWithLimit calls fn(i) for every i in [0, n), running at most limit
// calls at the same time, and returns once all of them have finished.
func forEachWithLimit(n, limit int, fn func(i int)) {
	slots := make(chan struct{}, limit)
	var wg sync.WaitGroup
	for i := range n {
		slots <- struct{}{}
		wg.Go(func() {
			defer func() { <-slots }()
			fn(i)
		})
	}
	wg.Wait()
}

func (a *App) regenerateFileImagesForId(rctx request.CTX, fileId string) *model.RegenerateFileImagesResult {
	result := &model.RegenerateFileImagesResult{FileId: fileId}
	logger := rctx.Logger().With(mlog.String("file_id", fileId))

	info, err := a.Srv().Store().FileInfo().Get(fileId)
	if err != nil {
		if _, ok := errors.AsType[*store.ErrNotFound](err); ok {
			result.Status = model.RegenerateFileImagesStatusNotFound
			return result
		}
		result.Status = model.RegenerateFileImagesStatusFailed
		result.Error = err.Error()
		return result
	}

	if !info.IsImage() || info.IsSvg() || (info.PreviewPath == "" && info.ThumbnailPath == "") {
		result.Status = model.RegenerateFileImagesStatusSkipped
		return result
	}

	// A missing original can never be regenerated from, so turn the images
	// off for good. Any other failure may be temporary, such as a storage
	// timeout, so it leaves the file unchanged for a later retry.
	originalExists := false
	if info.Path != "" {
		var appErr *model.AppError
		originalExists, appErr = a.FileExists(info.Path)
		if appErr != nil {
			result.Status = model.RegenerateFileImagesStatusFailed
			result.Error = appErr.Error()
			return result
		}
	}
	if !originalExists {
		if err := a.disableFileImages(rctx, info); err != nil {
			logger.Warn("Failed to disable images of a file whose original is missing", mlog.Err(err))
			result.Status = model.RegenerateFileImagesStatusFailed
			result.Error = err.Error()
			return result
		}
		logger.Info("Disabled preview and thumbnail of a file whose original is missing")
		result.Status = model.RegenerateFileImagesStatusDisabled
		result.Error = "original file is missing"
		return result
	}

	if err := a.RegenerateFileImages(rctx, info); err != nil {
		logger.Warn("Failed to regenerate file images", mlog.Err(err))
		result.Status = model.RegenerateFileImagesStatusFailed
		result.Error = err.Error()
		return result
	}

	result.Status = model.RegenerateFileImagesStatusOK
	return result
}

// disableFileImages records that a file has no preview or thumbnail, so
// clients stop requesting them and show the original or a generic icon.
func (a *App) disableFileImages(rctx request.CTX, info *model.FileInfo) error {
	info.HasPreviewImage = false
	info.PreviewPath = ""
	info.ThumbnailPath = ""
	// Clients cache file infos by UpdateAt, so it must change for them to
	// notice.
	info.UpdateAt = model.GetMillis()

	if _, err := a.Srv().Store().FileInfo().Upsert(rctx, info); err != nil {
		return err
	}
	a.Srv().Store().FileInfo().InvalidateFileInfosForPostCache(info.PostId, false)
	return nil
}
