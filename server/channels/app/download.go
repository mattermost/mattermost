// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

package app

import (
	"io"
	"math"
	"net/url"
	"os"
	"time"

	"github.com/pkg/errors"

	"github.com/mattermost/mattermost/server/public/model"
	"github.com/mattermost/mattermost/server/v8/channels/utils"
)

const (
	// HTTPRequestTimeout defines a high timeout for downloading large files
	// from an external URL to avoid slow connections from failing to install.
	HTTPRequestTimeout = 1 * time.Hour
)

// ErrDownloadTooLarge is returned when a download exceeds the size limit passed to DownloadFromURL.
var ErrDownloadTooLarge = errors.New("download exceeds the size limit")

// DownloadFromURL downloads at most maxBytes from downloadURL into a temporary file,
// positioned at its start. The caller must call cleanup once done with the file.
func (a *App) DownloadFromURL(downloadURL string, maxBytes int64) (file *os.File, cleanup func(), err error) {
	return a.Srv().downloadFromURL(downloadURL, maxBytes)
}

func (s *Server) downloadFromURL(downloadURL string, maxBytes int64) (*os.File, func(), error) {
	if !model.IsValidHTTPURL(downloadURL) {
		return nil, nil, errors.Errorf("invalid url %s", downloadURL)
	}

	u, err := url.ParseRequestURI(downloadURL)
	if err != nil {
		return nil, nil, errors.Errorf("failed to parse url %s", downloadURL)
	}
	if !*s.platform.Config().PluginSettings.AllowInsecureDownloadURL && u.Scheme != "https" {
		return nil, nil, errors.Errorf("insecure url not allowed %s", downloadURL)
	}

	client := s.HTTPService().MakeClient(true)
	client.Timeout = HTTPRequestTimeout

	file, err := os.CreateTemp("", "mattermost-download-*")
	if err != nil {
		return nil, nil, errors.Wrap(err, "failed to create download file")
	}
	cleanup := func() {
		_ = file.Close()
		_ = os.Remove(file.Name())
	}

	// Read one byte past the limit to detect an oversized body, unless that would overflow.
	readLimit := maxBytes
	if readLimit < math.MaxInt64 {
		readLimit++
	}

	// Retrying would only download the same oversized response again.
	tooLarge := false
	retryErr := utils.ProgressiveRetry(func() error {
		if err := file.Truncate(0); err != nil {
			return errors.Wrap(err, "failed to reset download file")
		}
		if _, err := file.Seek(0, io.SeekStart); err != nil {
			return errors.Wrap(err, "failed to reset download file")
		}

		resp, err := client.Get(downloadURL)
		if err != nil {
			return errors.Wrapf(err, "failed to fetch from %s", downloadURL)
		}
		defer resp.Body.Close()

		if !(resp.StatusCode >= 200 && resp.StatusCode < 300) {
			_, _ = io.Copy(io.Discard, resp.Body)
			return errors.Errorf("failed to fetch from %s", downloadURL)
		}

		if resp.ContentLength > maxBytes {
			tooLarge = true
			return nil
		}

		n, err := io.Copy(file, io.LimitReader(resp.Body, readLimit))
		if err != nil {
			return errors.Wrapf(err, "failed to download from %s", downloadURL)
		}
		if n > maxBytes {
			tooLarge = true
		}

		return nil
	})
	if retryErr != nil {
		cleanup()
		return nil, nil, errors.Wrap(retryErr, "download failed after multiple retries.")
	}
	if tooLarge {
		cleanup()
		return nil, nil, ErrDownloadTooLarge
	}

	if _, err := file.Seek(0, io.SeekStart); err != nil {
		cleanup()
		return nil, nil, errors.Wrap(err, "failed to rewind download file")
	}

	return file, cleanup, nil
}
