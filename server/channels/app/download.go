// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

package app

import (
	"io"
	"net/http"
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

func (s *Server) downloadFromURL(downloadURL string, maxBytes int64) (_ *os.File, _ func(), retErr error) {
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
	defer func() {
		if retErr != nil {
			cleanup()
		}
	}()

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

		if resp.StatusCode < 200 || resp.StatusCode >= 300 {
			_, _ = io.Copy(io.Discard, resp.Body)
			statusErr := errors.Errorf("failed to fetch from %s: status %d", downloadURL, resp.StatusCode)
			if isPermanentDownloadStatus(resp.StatusCode) {
				return utils.Permanent(statusErr)
			}
			return statusErr
		}

		// Retrying would only download the same oversized response again.
		if resp.ContentLength > maxBytes {
			return utils.Permanent(ErrDownloadTooLarge)
		}

		_, err = io.Copy(file, utils.NewLimitedReaderWithError(resp.Body, maxBytes))
		if errors.Is(err, utils.ErrSizeLimitExceeded) {
			return utils.Permanent(ErrDownloadTooLarge)
		}
		if err != nil {
			return errors.Wrapf(err, "failed to download from %s", downloadURL)
		}

		return nil
	})
	if retryErr != nil {
		return nil, nil, errors.Wrap(retryErr, "download failed")
	}

	if _, err := file.Seek(0, io.SeekStart); err != nil {
		return nil, nil, errors.Wrap(err, "failed to rewind download file")
	}

	return file, cleanup, nil
}

// isPermanentDownloadStatus reports whether a download that failed with statusCode
// would fail again if retried: a client error other than a timeout or rate limit.
func isPermanentDownloadStatus(statusCode int) bool {
	switch statusCode {
	case http.StatusRequestTimeout, http.StatusTooManyRequests:
		return false
	}
	return statusCode >= 400 && statusCode < 500
}
