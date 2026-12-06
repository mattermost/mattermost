// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

package model

// MaxRegenerateFileImagesIds caps how many file ids one regeneration request
// may carry, so a single request cannot keep the server busy for long.
const MaxRegenerateFileImagesIds = 200

// RegenerateFileImagesStatus is the outcome of regenerating one file's images.
type RegenerateFileImagesStatus string

const (
	// RegenerateFileImagesStatusOK means the preview and thumbnail exist now.
	RegenerateFileImagesStatusOK RegenerateFileImagesStatus = "ok"
	// RegenerateFileImagesStatusDisabled means the original file is gone, so
	// the preview and thumbnail were turned off and clients fall back to a
	// generic icon.
	RegenerateFileImagesStatusDisabled RegenerateFileImagesStatus = "disabled"
	// RegenerateFileImagesStatusFailed means regeneration failed for a reason
	// that may be temporary. The file was left unchanged so it can be retried.
	RegenerateFileImagesStatusFailed RegenerateFileImagesStatus = "failed"
	// RegenerateFileImagesStatusSkipped means the file has no preview or
	// thumbnail to regenerate, for example because it is not an image.
	RegenerateFileImagesStatusSkipped RegenerateFileImagesStatus = "skipped"
	// RegenerateFileImagesStatusNotFound means no file has this id.
	RegenerateFileImagesStatusNotFound RegenerateFileImagesStatus = "not_found"
)

// RegenerateFileImagesRequest lists the files whose images should be regenerated.
type RegenerateFileImagesRequest struct {
	FileIds []string `json:"file_ids"`
}

// RegenerateFileImagesResult reports what happened to one file.
type RegenerateFileImagesResult struct {
	FileId string                     `json:"file_id"`
	Status RegenerateFileImagesStatus `json:"status"`
	Error  string                     `json:"error,omitempty"`
}
