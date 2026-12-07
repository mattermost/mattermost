// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

package api4

import (
	"bytes"
	"cmp"
	"context"
	"crypto/rand"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"image"
	_ "image/gif"
	_ "image/jpeg"
	_ "image/png"
	"io"
	"mime/multipart"
	"mime/quotedprintable"
	"net/http"
	"net/http/httptest"
	"net/textproto"
	"net/url"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/mattermost/mattermost/server/public/model"
	"github.com/mattermost/mattermost/server/public/plugin/plugintest/mock"
	"github.com/mattermost/mattermost/server/public/shared/mlog"
	"github.com/mattermost/mattermost/server/v8/channels/app"
	"github.com/mattermost/mattermost/server/v8/channels/store"
	"github.com/mattermost/mattermost/server/v8/channels/testlib"
	"github.com/mattermost/mattermost/server/v8/channels/utils/fileutils"
	"github.com/mattermost/mattermost/server/v8/channels/utils/testutils"
	"github.com/mattermost/mattermost/server/v8/einterfaces/mocks"
)

var testDir = ""

func init() {
	testDir, _ = fileutils.FindDir("tests")
}

// File Section
var quoteEscaper = strings.NewReplacer("\\", "\\\\", `"`, "\\\"")

func escapeQuotes(s string) string {
	return quoteEscaper.Replace(s)
}

func randomBytes(t *testing.T, n int) []byte {
	bb := make([]byte, n)
	_, err := rand.Read(bb)
	require.NoError(t, err)
	return bb
}

func fileBytes(t *testing.T, path string) []byte {
	path = filepath.Join(testDir, path)
	f, err := os.Open(path)
	require.NoError(t, err)
	defer f.Close()
	bb, err := io.ReadAll(f)
	require.NoError(t, err)
	return bb
}

var updateImageFixtures = flag.Bool("update-fixtures", false, "overwrite image fixture files with actual server output")

// compareImageBytes decodes both byte slices as images and compares them
// pixel-by-pixel. For JPEG a small per-channel tolerance absorbs encoder
// drift across Go versions; PNG comparisons are exact.
// When -update-fixtures is set, actual is written over the fixture file instead.
func compareImageBytes(t *testing.T, name string, actual []byte) {
	t.Helper()

	fixturePath := filepath.Join(testDir, name)

	if *updateImageFixtures {
		require.NoError(t, os.WriteFile(fixturePath, actual, 0600), "updating fixture %s", name)
		return
	}

	expected, err := os.ReadFile(fixturePath)
	require.NoError(t, err, "reading fixture %s", name)

	wantImg, _, err := image.Decode(bytes.NewReader(expected))
	require.NoError(t, err, "decoding expected %s", name)
	gotImg, _, err := image.Decode(bytes.NewReader(actual))
	require.NoError(t, err, "decoding actual %s", name)

	require.Equal(t, wantImg.Bounds(), gotImg.Bounds(), "image bounds mismatch for %s", name)

	ext := strings.ToLower(filepath.Ext(name))
	var tolerance uint32
	if ext == ".jpg" || ext == ".jpeg" {
		tolerance = 514 // ±2 in 8-bit space (16-bit RGBA values: 2*257=514)
	}

	b := gotImg.Bounds()
	total := b.Dx() * b.Dy()
	var diffCount int
	for y := b.Min.Y; y < b.Max.Y; y++ {
		for x := b.Min.X; x < b.Max.X; x++ {
			wr, wg, wb, wa := wantImg.At(x, y).RGBA()
			gr, gg, gb, ga := gotImg.At(x, y).RGBA()
			if absDiff32(wr, gr) > tolerance || absDiff32(wg, gg) > tolerance || absDiff32(wb, gb) > tolerance || absDiff32(wa, ga) > tolerance {
				diffCount++
			}
		}
	}
	if diffCount > 0 {
		t.Errorf("image %s: %d/%d pixels (%.2f%%) differ beyond tolerance", name, diffCount, total, 100*float64(diffCount)/float64(total))
	}
}

func absDiff32(a, b uint32) uint32 {
	if a > b {
		return a - b
	}
	return b - a
}

func testDoUploadFileRequest(tb testing.TB, c *model.Client4, url string, blob []byte, contentType string,
	contentLength int64,
) (*model.FileUploadResponse, *model.Response, error) {
	req, err := http.NewRequest("POST", c.APIURL+"/files"+url, bytes.NewReader(blob))
	require.NoError(tb, err)

	if contentLength != 0 {
		req.ContentLength = contentLength
	}
	req.Header.Set("Content-Type", contentType)
	if c.AuthToken != "" {
		req.Header.Set(model.HeaderAuth, c.AuthType+" "+c.AuthToken)
	}

	resp, err := c.HTTPClient.Do(req)
	require.NoError(tb, err)
	require.NotNil(tb, resp)
	defer closeBody(resp)

	if resp.StatusCode >= 300 {
		return nil, model.BuildResponse(resp), model.AppErrorFromJSON(resp.Body)
	}

	var res model.FileUploadResponse
	if jsonErr := json.NewDecoder(resp.Body).Decode(&res); jsonErr != nil {
		return nil, nil, model.NewAppError("doUploadFile", "api.unmarshal_error", nil, "", http.StatusInternalServerError).Wrap(jsonErr)
	}
	return &res, model.BuildResponse(resp), nil
}

func testUploadFilesPost(
	tb testing.TB,
	c *model.Client4,
	channelId string,
	names []string,
	blobs [][]byte,
	clientIds []string,
	useChunked bool,
	isBookmark bool,
) (*model.FileUploadResponse, *model.Response, error) {
	// Do not check len(clientIds), leave it entirely to the user to
	// provide. The server will error out if it does not match the number
	// of files, but it's not critical here.
	require.NotEmpty(tb, names)
	require.NotEmpty(tb, blobs)
	require.Equal(tb, len(names), len(blobs))

	fileUploadResponse := &model.FileUploadResponse{}
	for i, blob := range blobs {
		var cl int64
		if useChunked {
			cl = -1
		} else {
			cl = int64(len(blob))
		}
		ct := http.DetectContentType(blob)

		postURL := fmt.Sprintf("?channel_id=%v", url.QueryEscape(channelId)) +
			fmt.Sprintf("&filename=%v", url.QueryEscape(names[i]))
		if len(clientIds) > i {
			postURL += fmt.Sprintf("&client_id=%v", url.QueryEscape(clientIds[i]))
		}

		if isBookmark {
			postURL += "&bookmark=true"
		}

		fur, resp, err := testDoUploadFileRequest(tb, c, postURL, blob, ct, cl)
		if err != nil {
			return nil, resp, err
		}

		fileUploadResponse.FileInfos = append(fileUploadResponse.FileInfos, fur.FileInfos[0])
		if len(clientIds) > 0 {
			if len(fur.ClientIds) > 0 {
				fileUploadResponse.ClientIds = append(fileUploadResponse.ClientIds, fur.ClientIds[0])
			} else {
				fileUploadResponse.ClientIds = append(fileUploadResponse.ClientIds, "")
			}
		}
	}

	return fileUploadResponse, nil, nil
}

func testUploadFilesMultipart(
	tb testing.TB,
	c *model.Client4,
	channelId string,
	names []string,
	blobs [][]byte,
	clientIds []string,
	isBookmark bool,
) (
	*model.FileUploadResponse,
	*model.Response,
	error,
) {
	// Do not check len(clientIds), leave it entirely to the user to
	// provide. The server will error out if it does not match the number
	// of files, but it's not critical here.
	require.NotEmpty(tb, names)
	require.NotEmpty(tb, blobs)
	require.Equal(tb, len(names), len(blobs))

	mwBody := &bytes.Buffer{}
	mw := multipart.NewWriter(mwBody)

	err := mw.WriteField("channel_id", channelId)
	require.NoError(tb, err)

	for i, blob := range blobs {
		ct := http.DetectContentType(blob)
		if len(clientIds) > i {
			err = mw.WriteField("client_ids", clientIds[i])
			require.NoError(tb, err)
		}

		h := textproto.MIMEHeader{}
		h.Set("Content-Disposition",
			fmt.Sprintf(`form-data; name="files"; filename="%s"`, escapeQuotes(names[i])))
		h.Set("Content-Type", ct)

		// If we error here, writing to mw, the deferred handler
		var part io.Writer
		part, err = mw.CreatePart(h)
		require.NoError(tb, err)

		_, err = io.Copy(part, bytes.NewReader(blob))
		require.NoError(tb, err)
	}

	require.NoError(tb, mw.Close())
	url := ""
	if isBookmark {
		url += "?bookmark=true"
	}
	fur, resp, err := testDoUploadFileRequest(tb, c, url, mwBody.Bytes(), mw.FormDataContentType(), -1)
	if err != nil {
		return nil, resp, err
	}

	return fur, resp, nil
}

func TestUploadFiles(t *testing.T) {
	mainHelper.Parallel(t)
	th := Setup(t).InitBasic(t)
	if *th.App.Config().FileSettings.DriverName == "" {
		t.Skip("skipping because no file driver is enabled")
	}

	channel := th.BasicChannel
	date := time.Now().Format("20060102")

	// Get better error messages
	th.App.UpdateConfig(func(cfg *model.Config) { *cfg.ServiceSettings.EnableDeveloper = true })

	tests := []struct {
		title     string
		client    *model.Client4
		blobs     [][]byte
		names     []string
		clientIds []string

		skipSuccessValidation       bool
		skipPayloadValidation       bool
		skipSimplePost              bool
		skipMultipart               bool
		channelId                   string
		useChunkedInSimplePost      bool
		expectedCreatorId           string
		expectedPayloadNames        []string
		expectImage                 bool
		expectedImageWidths         []int
		expectedImageHeights        []int
		expectedImageThumbnailNames []string
		expectedImagePreviewNames   []string
		expectedImageHasPreview     []bool
		expectedImageMiniPreview    []bool
		setupConfig                 func(a *app.App) func(a *app.App)
		checkResponse               func(tb testing.TB, resp *model.Response)
		uploadAsBookmark            bool
	}{
		// Upload a bunch of files, mixed images and non-images
		{
			title:                    "Happy",
			names:                    []string{"test.png", "testgif.gif", "testplugin.tar.gz", "test-search.md", "test.tiff"},
			expectedCreatorId:        th.BasicUser.Id,
			expectedImageMiniPreview: []bool{true, true, false, false, true},
		},
		// Upload a bunch of files, with clientIds
		{
			title:                    "Happy client_ids",
			names:                    []string{"test.png", "testgif.gif", "testplugin.tar.gz", "test-search.md", "test.tiff"},
			clientIds:                []string{"1", "2", "3", "4", "5"},
			expectedImageMiniPreview: []bool{true, true, false, false, true},
			expectedCreatorId:        th.BasicUser.Id,
		},
		// Upload a bunch of images. testgif.gif is an animated GIF,
		// so it does not have HasPreviewImage set.
		{
			title:                    "Happy images",
			names:                    []string{"test.png", "testgif.gif"},
			expectImage:              true,
			expectedCreatorId:        th.BasicUser.Id,
			expectedImageWidths:      []int{408, 118},
			expectedImageHeights:     []int{336, 118},
			expectedImageHasPreview:  []bool{true, false},
			expectedImageMiniPreview: []bool{true, true},
		},
		{
			title:                    "Happy invalid image",
			names:                    []string{"testgif.gif"},
			blobs:                    [][]byte{fileBytes(t, "test-search.md")},
			skipPayloadValidation:    true,
			expectedCreatorId:        th.BasicUser.Id,
			expectedImageMiniPreview: []bool{true},
		},
		// Simple POST, chunked encoding
		{
			title:                    "Happy image chunked post",
			skipMultipart:            true,
			useChunkedInSimplePost:   true,
			names:                    []string{"test.png"},
			expectImage:              true,
			expectedImageWidths:      []int{408},
			expectedImageHeights:     []int{336},
			expectedImageHasPreview:  []bool{true},
			expectedCreatorId:        th.BasicUser.Id,
			expectedImageMiniPreview: []bool{true},
		},
		// Image thumbnail and preview: size and orientation. Note that
		// the expected image dimensions remain the same regardless of the
		// orientation - what we save in FileInfo is used by the
		// clients to size UI elements, so the dimensions are "actual".
		{
			title:                       "Happy image thumbnail/preview 1",
			names:                       []string{"orientation_test_1.jpeg"},
			expectedImageThumbnailNames: []string{"orientation_test_1_expected_thumb.jpeg"},
			expectedImagePreviewNames:   []string{"orientation_test_1_expected_preview.jpeg"},
			expectImage:                 true,
			expectedImageWidths:         []int{2860},
			expectedImageHeights:        []int{1578},
			expectedImageHasPreview:     []bool{true},
			expectedCreatorId:           th.BasicUser.Id,
			expectedImageMiniPreview:    []bool{true},
		},
		{
			title:                       "Happy image thumbnail/preview 2",
			names:                       []string{"orientation_test_2.jpeg"},
			expectedImageThumbnailNames: []string{"orientation_test_2_expected_thumb.jpeg"},
			expectedImagePreviewNames:   []string{"orientation_test_2_expected_preview.jpeg"},
			expectImage:                 true,
			expectedImageWidths:         []int{2860},
			expectedImageHeights:        []int{1578},
			expectedImageHasPreview:     []bool{true},
			expectedImageMiniPreview:    []bool{true},
			expectedCreatorId:           th.BasicUser.Id,
		},
		{
			title:                       "Happy image thumbnail/preview 3",
			names:                       []string{"orientation_test_3.jpeg"},
			expectedImageThumbnailNames: []string{"orientation_test_3_expected_thumb.jpeg"},
			expectedImagePreviewNames:   []string{"orientation_test_3_expected_preview.jpeg"},
			expectImage:                 true,
			expectedImageWidths:         []int{2860},
			expectedImageHeights:        []int{1578},
			expectedImageHasPreview:     []bool{true},
			expectedImageMiniPreview:    []bool{true},
			expectedCreatorId:           th.BasicUser.Id,
		},
		{
			title:                       "Happy image thumbnail/preview 4",
			names:                       []string{"orientation_test_4.jpeg"},
			expectedImageThumbnailNames: []string{"orientation_test_4_expected_thumb.jpeg"},
			expectedImagePreviewNames:   []string{"orientation_test_4_expected_preview.jpeg"},
			expectImage:                 true,
			expectedImageWidths:         []int{2860},
			expectedImageHeights:        []int{1578},
			expectedImageHasPreview:     []bool{true},
			expectedImageMiniPreview:    []bool{true},
			expectedCreatorId:           th.BasicUser.Id,
		},
		{
			title:                       "Happy image thumbnail/preview 5",
			names:                       []string{"orientation_test_5.jpeg"},
			expectedImageThumbnailNames: []string{"orientation_test_5_expected_thumb.jpeg"},
			expectedImagePreviewNames:   []string{"orientation_test_5_expected_preview.jpeg"},
			expectImage:                 true,
			expectedImageWidths:         []int{2860},
			expectedImageHeights:        []int{1578},
			expectedImageHasPreview:     []bool{true},
			expectedImageMiniPreview:    []bool{true},
			expectedCreatorId:           th.BasicUser.Id,
		},
		{
			title:                       "Happy image thumbnail/preview 6",
			names:                       []string{"orientation_test_6.jpeg"},
			expectedImageThumbnailNames: []string{"orientation_test_6_expected_thumb.jpeg"},
			expectedImagePreviewNames:   []string{"orientation_test_6_expected_preview.jpeg"},
			expectImage:                 true,
			expectedImageWidths:         []int{2860},
			expectedImageHeights:        []int{1578},
			expectedImageHasPreview:     []bool{true},
			expectedImageMiniPreview:    []bool{true},
			expectedCreatorId:           th.BasicUser.Id,
		},
		{
			title:                       "Happy image thumbnail/preview 7",
			names:                       []string{"orientation_test_7.jpeg"},
			expectedImageThumbnailNames: []string{"orientation_test_7_expected_thumb.jpeg"},
			expectedImagePreviewNames:   []string{"orientation_test_7_expected_preview.jpeg"},
			expectImage:                 true,
			expectedImageWidths:         []int{2860},
			expectedImageHeights:        []int{1578},
			expectedImageHasPreview:     []bool{true},
			expectedImageMiniPreview:    []bool{true},
			expectedCreatorId:           th.BasicUser.Id,
		},
		{
			title:                       "Happy image thumbnail/preview 8",
			names:                       []string{"orientation_test_8.jpeg"},
			expectedImageThumbnailNames: []string{"orientation_test_8_expected_thumb.jpeg"},
			expectedImagePreviewNames:   []string{"orientation_test_8_expected_preview.jpeg"},
			expectImage:                 true,
			expectedImageWidths:         []int{2860},
			expectedImageHeights:        []int{1578},
			expectedImageHasPreview:     []bool{true},
			expectedImageMiniPreview:    []bool{true},
			expectedCreatorId:           th.BasicUser.Id,
		},
		// 5MB+ JPEG
		{
			title:                       "Happy image thumbnail/preview 5MB+",
			names:                       []string{"orientation_test_9.jpeg"},
			expectedImageThumbnailNames: []string{"orientation_test_9_expected_thumb.jpeg"},
			expectedImagePreviewNames:   []string{"orientation_test_9_expected_preview.jpeg"},
			expectImage:                 true,
			expectedImageWidths:         []int{4000},
			expectedImageHeights:        []int{2667},
			expectedImageHasPreview:     []bool{true},
			expectedImageMiniPreview:    []bool{true},
			expectedCreatorId:           th.BasicUser.Id,
		},
		// TIFF preview test
		{
			title:                       "Happy image thumbnail/preview 9",
			names:                       []string{"test.tiff"},
			expectedImageThumbnailNames: []string{"test_expected_tiff_thumb.jpeg"},
			expectedImagePreviewNames:   []string{"test_expected_tiff_preview.jpeg"},
			expectImage:                 true,
			expectedImageWidths:         []int{701},
			expectedImageHeights:        []int{701},
			expectedImageHasPreview:     []bool{true},
			expectedImageMiniPreview:    []bool{true},
			expectedCreatorId:           th.BasicUser.Id,
		},
		// Extremely wide image test
		{
			title:                       "Happy image thumbnail/preview 10",
			names:                       []string{"10000x1.png"},
			expectedImageThumbnailNames: []string{"10000x1_expected_thumb.png"},
			expectedImagePreviewNames:   []string{"10000x1_expected_preview.png"},
			expectImage:                 true,
			expectedImageWidths:         []int{10000},
			expectedImageHeights:        []int{1},
			expectedImageHasPreview:     []bool{true},
			expectedCreatorId:           th.BasicUser.Id,
		},
		// Extremely high image test
		{
			title:                       "Happy image thumbnail/preview 11",
			names:                       []string{"1x10000.png"},
			expectedImageThumbnailNames: []string{"1x10000_expected_thumb.png"},
			expectedImagePreviewNames:   []string{"1x10000_expected_preview.png"},
			expectImage:                 true,
			expectedImageWidths:         []int{1},
			expectedImageHeights:        []int{10000},
			expectedImageHasPreview:     []bool{true},
			expectedCreatorId:           th.BasicUser.Id,
		},
		// animated GIF
		{
			title:                       "Happy image thumbnail/preview 12",
			names:                       []string{"testgif.gif"},
			expectedImageThumbnailNames: []string{"testgif_expected_thumbnail.jpg"},
			expectedImagePreviewNames:   []string{"testgif_expected_preview.jpg"},
			expectImage:                 true,
			expectedImageWidths:         []int{118},
			expectedImageHeights:        []int{118},
			expectedImageHasPreview:     []bool{false},
			expectedCreatorId:           th.BasicUser.Id,
		},
		{
			title:                    "Happy admin",
			client:                   th.SystemAdminClient,
			names:                    []string{"test.png"},
			expectedImageMiniPreview: []bool{true},
			expectedCreatorId:        th.SystemAdminUser.Id,
		},
		{
			title:                  "Happy stream",
			useChunkedInSimplePost: true,
			skipPayloadValidation:  true,
			names:                  []string{"1Mb-stream"},
			blobs:                  [][]byte{randomBytes(t, 1024*1024)},
			setupConfig: func(a *app.App) func(a *app.App) {
				maxFileSize := *a.Config().FileSettings.MaxFileSize
				a.UpdateConfig(func(cfg *model.Config) { *cfg.FileSettings.MaxFileSize = 1024 * 1024 })
				return func(a *app.App) {
					a.UpdateConfig(func(cfg *model.Config) { *cfg.FileSettings.MaxFileSize = maxFileSize })
				}
			},
			expectedImageMiniPreview: []bool{false},
			expectedCreatorId:        th.BasicUser.Id,
		},
		// Webp image test
		{
			title:                    "Webp image",
			names:                    []string{"testwebp.webp"},
			expectImage:              true,
			expectedImageWidths:      []int{128},
			expectedImageHeights:     []int{256},
			expectedImageHasPreview:  []bool{true},
			expectedCreatorId:        th.BasicUser.Id,
			expectedImageMiniPreview: []bool{true},
		},
		// Error cases
		{
			title:                 "Error channel_id does not exist",
			channelId:             model.NewId(),
			names:                 []string{"test.png"},
			skipSuccessValidation: true,
			checkResponse:         CheckForbiddenStatus,
		},
		{
			// on simple post this uploads the last file
			// successfully, without a ClientId
			title:                    "Error too few client_ids",
			skipSimplePost:           true,
			names:                    []string{"test.png", "testplugin.tar.gz", "test-search.md"},
			clientIds:                []string{"1", "4"},
			expectedImageMiniPreview: []bool{true, false, false},
			skipSuccessValidation:    true,
			checkResponse:            CheckBadRequestStatus,
		},
		{
			title:                    "Error invalid channel_id",
			channelId:                "../../junk",
			names:                    []string{"test.png"},
			expectedImageMiniPreview: []bool{true},
			skipSuccessValidation:    true,
			checkResponse:            CheckBadRequestStatus,
		},
		{
			title:                 "Error admin channel_id does not exist",
			client:                th.SystemAdminClient,
			channelId:             model.NewId(),
			names:                 []string{"test.png"},
			skipSuccessValidation: true,
			checkResponse:         CheckForbiddenStatus,
		},
		{
			title:                 "Error admin invalid channel_id",
			client:                th.SystemAdminClient,
			channelId:             "../../junk",
			names:                 []string{"test.png"},
			skipSuccessValidation: true,
			checkResponse:         CheckBadRequestStatus,
		},
		{
			title:                 "Error admin disabled uploads",
			client:                th.SystemAdminClient,
			names:                 []string{"test.png"},
			skipSuccessValidation: true,
			checkResponse:         CheckForbiddenStatus,
			setupConfig: func(a *app.App) func(a *app.App) {
				enableFileAttachments := *a.Config().FileSettings.EnableFileAttachments
				a.UpdateConfig(func(cfg *model.Config) { *cfg.FileSettings.EnableFileAttachments = false })
				return func(a *app.App) {
					a.UpdateConfig(func(cfg *model.Config) { *cfg.FileSettings.EnableFileAttachments = enableFileAttachments })
				}
			},
		},
		{
			title:                 "Error file too large",
			names:                 []string{"test.png"},
			skipSuccessValidation: true,
			checkResponse:         CheckRequestEntityTooLargeStatus,
			setupConfig: func(a *app.App) func(a *app.App) {
				maxFileSize := *a.Config().FileSettings.MaxFileSize
				a.UpdateConfig(func(cfg *model.Config) { *cfg.FileSettings.MaxFileSize = 279590 })
				return func(a *app.App) {
					a.UpdateConfig(func(cfg *model.Config) { *cfg.FileSettings.MaxFileSize = maxFileSize })
				}
			},
		},
		// File too large (chunked, simple POST only, multipart would've been redundant with above)
		{
			title:                    "File too large chunked",
			useChunkedInSimplePost:   true,
			skipMultipart:            true,
			names:                    []string{"test.png"},
			skipSuccessValidation:    true,
			checkResponse:            CheckRequestEntityTooLargeStatus,
			expectedImageMiniPreview: []bool{false},
			setupConfig: func(a *app.App) func(a *app.App) {
				maxFileSize := *a.Config().FileSettings.MaxFileSize
				a.UpdateConfig(func(cfg *model.Config) { *cfg.FileSettings.MaxFileSize = 279590 })
				return func(a *app.App) {
					a.UpdateConfig(func(cfg *model.Config) { *cfg.FileSettings.MaxFileSize = maxFileSize })
				}
			},
		},
		{
			title:                 "Error stream too large",
			skipPayloadValidation: true,
			names:                 []string{"1Mb-stream"},
			blobs:                 [][]byte{randomBytes(t, 1024*1024)},
			skipSuccessValidation: true,
			checkResponse:         CheckRequestEntityTooLargeStatus,
			setupConfig: func(a *app.App) func(a *app.App) {
				maxFileSize := *a.Config().FileSettings.MaxFileSize
				a.UpdateConfig(func(cfg *model.Config) { *cfg.FileSettings.MaxFileSize = 10 * 1024 })
				return func(a *app.App) {
					a.UpdateConfig(func(cfg *model.Config) { *cfg.FileSettings.MaxFileSize = maxFileSize })
				}
			},
		},

		{
			title:                 "Error image too large",
			names:                 []string{"test.png"},
			skipSuccessValidation: true,
			checkResponse:         CheckBadRequestStatus,
			setupConfig: func(a *app.App) func(a *app.App) {
				maxResSize := *a.Config().FileSettings.MaxImageResolution
				a.UpdateConfig(func(cfg *model.Config) { *cfg.FileSettings.MaxImageResolution = 90000 })
				return func(a *app.App) {
					a.UpdateConfig(func(cfg *model.Config) { *cfg.FileSettings.MaxImageResolution = maxResSize })
				}
			},
		},
		{
			title:                       "Bookmark images",
			names:                       []string{"orientation_test_5.jpeg"},
			expectedImageThumbnailNames: []string{"orientation_test_5_expected_thumb.jpeg"},
			expectedImagePreviewNames:   []string{"orientation_test_5_expected_preview.jpeg"},
			channelId:                   channel.Id,
			expectImage:                 true,
			expectedCreatorId:           model.BookmarkFileOwner,
			expectedImageWidths:         []int{2860},
			expectedImageHeights:        []int{1578},
			expectedImageHasPreview:     []bool{true},
			expectedImageMiniPreview:    []bool{true},
			uploadAsBookmark:            true,
		},
	}

	for _, useMultipart := range []bool{true, false} {
		for _, tc := range tests {
			if tc.skipMultipart && useMultipart || tc.skipSimplePost && !useMultipart {
				continue
			}

			title := ""
			if useMultipart {
				title = "multipart "
			} else {
				title = "simple "
			}
			if tc.title != "" {
				title += tc.title + " "
			}
			title += fmt.Sprintf("%v", tc.names)

			t.Run(title, func(t *testing.T) {
				// Apply any necessary config changes
				if tc.setupConfig != nil {
					restoreConfig := tc.setupConfig(th.App)
					if restoreConfig != nil {
						defer restoreConfig(th.App)
					}
				}

				// Set the default values
				client := th.Client
				if tc.client != nil {
					client = tc.client
				}
				channelId := channel.Id
				if tc.channelId != "" {
					channelId = tc.channelId
				}

				blobs := tc.blobs
				if len(blobs) == 0 {
					for _, name := range tc.names {
						blobs = append(blobs, fileBytes(t, name))
					}
				}

				var fileResp *model.FileUploadResponse
				var resp *model.Response
				var err error
				if useMultipart {
					fileResp, resp, err = testUploadFilesMultipart(t, client, channelId, tc.names, blobs, tc.clientIds, tc.uploadAsBookmark)
				} else {
					fileResp, resp, err = testUploadFilesPost(t, client, channelId, tc.names, blobs, tc.clientIds, tc.useChunkedInSimplePost, tc.uploadAsBookmark)
				}

				if tc.checkResponse != nil {
					tc.checkResponse(t, resp)
				} else {
					require.NoError(t, err)
				}
				if tc.skipSuccessValidation {
					return
				}

				require.NotNil(t, fileResp, "Nil fileResp")
				require.NotEqual(t, 0, len(fileResp.FileInfos), "Empty FileInfos")
				require.Equal(t, len(tc.names), len(fileResp.FileInfos), "Mismatched actual or expected FileInfos")

				for i, ri := range fileResp.FileInfos {
					// The returned file info from the upload call will be missing some fields that will be stored in the database
					assert.Equal(t, ri.CreatorId, tc.expectedCreatorId, "File should be assigned to user")
					assert.Equal(t, ri.PostId, "", "File shouldn't have a post Id")
					assert.Equal(t, ri.Path, "", "File path should not be set on returned info")
					assert.Equal(t, ri.ThumbnailPath, "", "File thumbnail path should not be set on returned info")
					assert.Equal(t, ri.PreviewPath, "", "File preview path should not be set on returned info")
					if len(tc.expectedImageMiniPreview) == len(fileResp.FileInfos) {
						assert.Equal(t, ri.MiniPreview != nil, tc.expectedImageMiniPreview[i], "File: %s mini preview state unexpected", tc.names[i])
					}
					if len(tc.clientIds) > i {
						assert.True(t, len(fileResp.ClientIds) == len(tc.clientIds),
							fmt.Sprintf("Wrong number of clientIds returned, expected %v, got %v", len(tc.clientIds), len(fileResp.ClientIds)))
						assert.Equal(t, fileResp.ClientIds[i], tc.clientIds[i],
							fmt.Sprintf("Wrong clientId returned, expected %v, got %v", tc.clientIds[i], fileResp.ClientIds[i]))
					}

					dbInfo, err := th.App.Srv().Store().FileInfo().Get(ri.Id)
					require.NoError(t, err)
					assert.Equal(t, dbInfo.Id, ri.Id, "File id from response should match one stored in database")
					assert.Equal(t, dbInfo.CreatorId, tc.expectedCreatorId, "F ile should be assigned to user")
					assert.Equal(t, dbInfo.PostId, "", "File shouldn't have a post")
					assert.NotEqual(t, dbInfo.Path, "", "File path should be set in database")
					_, fname := filepath.Split(dbInfo.Path)
					ext := filepath.Ext(fname)
					name := fname[:len(fname)-len(ext)]
					expectedDir := fmt.Sprintf("%v/teams/%v/channels/%v/users/%s/%s", date, FileTeamId, channel.Id, ri.CreatorId, ri.Id)
					if tc.uploadAsBookmark {
						expectedDir = fmt.Sprintf("%v/teams/%v/channels/%v/%s", model.BookmarkFileOwner, FileTeamId, channel.Id, ri.Id)
					}
					expectedPath := fmt.Sprintf("%s/%s", expectedDir, fname)
					assert.Equal(t, dbInfo.Path, expectedPath,
						fmt.Sprintf("File %v saved to:%q, expected:%q", dbInfo.Name, dbInfo.Path, expectedPath))

					if tc.expectImage {
						// We convert all other image types to jpeg, except pngs.
						if ext != ".png" {
							ext = ".jpg"
						}
						expectedThumbnailPath := fmt.Sprintf("%s/%s_thumb%s", expectedDir, name, ext)
						expectedPreviewPath := fmt.Sprintf("%s/%s_preview%s", expectedDir, name, ext)
						assert.Equal(t, dbInfo.ThumbnailPath, expectedThumbnailPath,
							fmt.Sprintf("Thumbnail for %v saved to:%q, expected:%q", dbInfo.Name, dbInfo.ThumbnailPath, expectedThumbnailPath))
						assert.Equal(t, dbInfo.PreviewPath, expectedPreviewPath,
							fmt.Sprintf("Preview for %v saved to:%q, expected:%q", dbInfo.Name, dbInfo.PreviewPath, expectedPreviewPath))

						assert.True(t,
							dbInfo.HasPreviewImage == tc.expectedImageHasPreview[i],
							fmt.Sprintf("Image: HasPreviewImage should be set for %s", dbInfo.Name))
						assert.True(t,
							dbInfo.Width == tc.expectedImageWidths[i] && dbInfo.Height == tc.expectedImageHeights[i],
							fmt.Sprintf("Image dimensions: expected %dwx%dh, got %vwx%dh",
								tc.expectedImageWidths[i], tc.expectedImageHeights[i],
								dbInfo.Width, dbInfo.Height))
					}

					if !tc.skipPayloadValidation {
						compare := func(get func(context.Context, string) ([]byte, *model.Response, error), name string) {
							var data []byte
							data, _, err = get(context.Background(), ri.Id)
							require.NoError(t, err)

							var expected []byte
							expected, err = os.ReadFile(filepath.Join(testDir, name))
							require.NoError(t, err)
							if !bytes.Equal(data, expected) {
								var tf *os.File
								tf, err = os.CreateTemp("", fmt.Sprintf("test_%v_*_%s", i, name))
								require.NoError(t, err)
								defer tf.Close()
								_, err = io.Copy(tf, bytes.NewReader(data))
								require.NoError(t, err)
								t.Errorf("Actual data mismatched %s, written to %q - expected %d bytes, got %d.", name, tf.Name(), len(expected), len(data))
							}
						}
						compareImage := func(get func(context.Context, string) ([]byte, *model.Response, error), name string) {
							data, _, getErr := get(context.Background(), ri.Id)
							require.NoError(t, getErr)
							compareImageBytes(t, name, data)
						}
						if len(tc.expectedPayloadNames) == 0 {
							tc.expectedPayloadNames = tc.names
						}

						compare(client.GetFile, tc.expectedPayloadNames[i])
						if len(tc.expectedImageThumbnailNames) > i {
							compareImage(client.GetFileThumbnail, tc.expectedImageThumbnailNames[i])
						}
						if len(tc.expectedImagePreviewNames) > i {
							compareImage(client.GetFilePreview, tc.expectedImagePreviewNames[i])
						}
					}

					err = th.cleanupTestFile(dbInfo)
					require.NoError(t, err)
				}
			})
		}
	}
}

// overLimitPartSize is comfortably larger than the number of bytes a single
// multipart form value is read up to.
const overLimitPartSize = 8 * 1024 * 1024

// uploadMultipartPart describes one part of a multipart/form-data upload body.
// A part with a file name is written as a file part, a part with only a form
// name as a form value, and a part with neither is written without a name
// parameter in its Content-Disposition header.
type uploadMultipartPart struct {
	formName string
	fileName string
	value    []byte

	// disposition, when set, is used as the part's Content-Disposition header
	// instead of the one the form and file names would produce.
	disposition string
	// transferEncoding, when set, is sent as the part's
	// Content-Transfer-Encoding header.
	transferEncoding string
}

func buildUploadMultipartBody(tb testing.TB, parts ...uploadMultipartPart) (body []byte, contentType string) {
	tb.Helper()

	buf := &bytes.Buffer{}
	mw := multipart.NewWriter(buf)

	for _, p := range parts {
		h := textproto.MIMEHeader{}
		switch {
		case p.disposition != "":
			h.Set("Content-Disposition", p.disposition)
		case p.fileName != "":
			h.Set("Content-Disposition",
				fmt.Sprintf(`form-data; name="%s"; filename="%s"`, escapeQuotes(p.formName), escapeQuotes(p.fileName)))
			h.Set("Content-Type", "application/octet-stream")
		case p.formName != "":
			h.Set("Content-Disposition", fmt.Sprintf(`form-data; name="%s"`, escapeQuotes(p.formName)))
		default:
			h.Set("Content-Disposition", "form-data")
		}
		if p.transferEncoding != "" {
			h.Set("Content-Transfer-Encoding", p.transferEncoding)
		}

		part, err := mw.CreatePart(h)
		require.NoError(tb, err)

		_, err = part.Write(p.value)
		require.NoError(tb, err)
	}

	require.NoError(tb, mw.Close())

	return buf.Bytes(), mw.FormDataContentType()
}

func quotedPrintableEncode(tb testing.TB, value []byte) []byte {
	tb.Helper()

	buf := &bytes.Buffer{}
	w := quotedprintable.NewWriter(buf)
	_, err := w.Write(value)
	require.NoError(tb, err)
	require.NoError(tb, w.Close())

	return buf.Bytes()
}

// repeatedFormValueParts splits total bytes of form data into parts that each
// stay within the size a single form value is read up to.
func repeatedFormValueParts(formName string, total int) []uploadMultipartPart {
	value := bytes.Repeat([]byte("a"), maxMultipartFormDataBytes)

	parts := make([]uploadMultipartPart, 0, total/len(value)+1)
	for n := 0; n < total; n += len(value) {
		parts = append(parts, uploadMultipartPart{formName: formName, value: value})
	}

	return parts
}

// emptyFormValueParts returns count parts that carry a form name and no value
// of their own.
func emptyFormValueParts(formName string, count int) []uploadMultipartPart {
	parts := make([]uploadMultipartPart, count)
	for i := range parts {
		parts[i] = uploadMultipartPart{formName: formName}
	}

	return parts
}

// TestUploadFileMultipartFieldLimits covers the size limit that applies to the
// individual parts of a multipart upload, together with the request shapes that
// have to keep working within that limit.
func TestUploadFileMultipartFieldLimits(t *testing.T) {
	mainHelper.Parallel(t)
	th := Setup(t).InitBasic(t)
	if *th.App.Config().FileSettings.DriverName == "" {
		t.Skip("skipping because no file driver is enabled")
	}

	// Get better error messages
	th.App.UpdateConfig(func(cfg *model.Config) { *cfg.ServiceSettings.EnableDeveloper = true })

	fileBlob := fileBytes(t, "test.png")
	channelID := []byte(th.BasicChannel.Id)
	otherChannelID := []byte(th.BasicChannel2.Id)
	overLimitValue := bytes.Repeat([]byte("a"), overLimitPartSize)
	atLimitValue := bytes.Repeat([]byte("a"), maxMultipartFormDataBytes)
	oneOverLimitValue := bytes.Repeat([]byte("a"), maxMultipartFormDataBytes+1)

	// Over the number of bytes the form data of a request is held to, but
	// within twice it, so that a request carrying it is answered differently if
	// that number moves in either direction.
	overFormDataValue := bytes.Repeat([]byte("a"), 3*maxMultipartPrebufferBytes/2)

	// A quoted-printable part is decoded as it is read, so the limit applies to
	// fewer bytes than the part carries on the wire.
	quotedPrintableOverLimit := quotedPrintableEncode(t, oneOverLimitValue)

	testCases := []struct {
		title string
		parts []uploadMultipartPart
		query string

		expectedStatus int
		expectedFiles  int
		// unexpectedErrorID, when set, is an error id the response must not
		// carry. How much form data a request carries is known while it is
		// being read, so the response reports that rather than the client id
		// tally, which is only known once the whole body has been read.
		unexpectedErrorID string
	}{
		{
			title: "client_ids value over the limit",
			parts: []uploadMultipartPart{
				{formName: "client_ids", value: overLimitValue},
			},
			expectedStatus:    http.StatusBadRequest,
			unexpectedErrorID: "api.file.upload_file.incorrect_number_of_client_ids.app_error",
		},
		{
			title: "client_ids value over the limit followed by channel_id and a file",
			parts: []uploadMultipartPart{
				{formName: "client_ids", value: overLimitValue},
				{formName: "channel_id", value: channelID},
				{formName: "files", fileName: "test.png", value: fileBlob},
			},
			expectedStatus: http.StatusBadRequest,
		},
		{
			title: "part without a form name over the limit",
			parts: []uploadMultipartPart{
				{value: overLimitValue},
			},
			expectedStatus: http.StatusBadRequest,
		},
		{
			title: "channel_id and client_ids as form fields",
			parts: []uploadMultipartPart{
				{formName: "channel_id", value: channelID},
				{formName: "client_ids", value: []byte("1")},
				{formName: "files", fileName: "test.png", value: fileBlob},
			},
			expectedStatus: http.StatusCreated,
			expectedFiles:  1,
		},
		{
			title: "channel_id in the query string",
			parts: []uploadMultipartPart{
				{formName: "files", fileName: "test.png", value: fileBlob},
			},
			query:          "?channel_id=" + th.BasicChannel.Id,
			expectedStatus: http.StatusCreated,
			expectedFiles:  1,
		},
		{
			title:          "no parts at all",
			expectedStatus: http.StatusCreated,
		},
		{
			title: "part with a file name but no form name one byte over the limit",
			parts: []uploadMultipartPart{
				{fileName: "upload.bin", value: oneOverLimitValue},
			},
			expectedStatus: http.StatusBadRequest,
		},
		{
			title: "part with an empty form name one byte over the limit",
			parts: []uploadMultipartPart{
				{disposition: `form-data; name=""`, value: oneOverLimitValue},
			},
			expectedStatus: http.StatusBadRequest,
		},
		{
			title: "channel_id value one byte over the limit",
			parts: []uploadMultipartPart{
				{formName: "channel_id", value: oneOverLimitValue},
			},
			expectedStatus: http.StatusBadRequest,
		},
		{
			title: "client_ids value at the limit",
			parts: []uploadMultipartPart{
				{formName: "channel_id", value: channelID},
				{formName: "client_ids", value: atLimitValue},
				{formName: "files", fileName: "test.png", value: fileBlob},
			},
			expectedStatus: http.StatusCreated,
			expectedFiles:  1,
		},
		{
			title: "client_ids value one byte over the limit",
			parts: []uploadMultipartPart{
				{formName: "channel_id", value: channelID},
				{formName: "client_ids", value: oneOverLimitValue},
				{formName: "files", fileName: "test.png", value: fileBlob},
			},
			expectedStatus: http.StatusBadRequest,
		},
		{
			title: "empty client_ids value",
			parts: []uploadMultipartPart{
				{formName: "channel_id", value: channelID},
				{formName: "client_ids"},
				{formName: "files", fileName: "test.png", value: fileBlob},
			},
			expectedStatus: http.StatusCreated,
			expectedFiles:  1,
		},
		{
			title: "channel_id in the query string and the same value as a form field",
			parts: []uploadMultipartPart{
				{formName: "channel_id", value: channelID},
				{formName: "files", fileName: "test.png", value: fileBlob},
			},
			query:          "?channel_id=" + th.BasicChannel.Id,
			expectedStatus: http.StatusCreated,
			expectedFiles:  1,
		},
		{
			title: "channel_id in the query string and another value as a form field",
			parts: []uploadMultipartPart{
				{formName: "channel_id", value: otherChannelID},
				{formName: "files", fileName: "test.png", value: fileBlob},
			},
			query:          "?channel_id=" + th.BasicChannel.Id,
			expectedStatus: http.StatusBadRequest,
		},
		{
			title: "empty channel_id form field value",
			parts: []uploadMultipartPart{
				{formName: "channel_id"},
				{formName: "files", fileName: "test.png", value: fileBlob},
			},
			expectedStatus: http.StatusBadRequest,
		},
		{
			title: "quoted-printable client_ids value that decodes to one byte over the limit",
			parts: []uploadMultipartPart{
				{formName: "channel_id", value: channelID},
				{formName: "client_ids", value: quotedPrintableOverLimit, transferEncoding: "quoted-printable"},
				{formName: "files", fileName: "test.png", value: fileBlob},
			},
			expectedStatus: http.StatusBadRequest,
		},
		{
			title: "base64 client_ids value one byte over the limit",
			parts: []uploadMultipartPart{
				{formName: "channel_id", value: channelID},
				{formName: "client_ids", value: oneOverLimitValue, transferEncoding: "base64"},
				{formName: "files", fileName: "test.png", value: fileBlob},
			},
			expectedStatus: http.StatusBadRequest,
		},
		{
			title:             "more client_ids values than the form data limit",
			parts:             repeatedFormValueParts("client_ids", 2*maxMultipartPrebufferBytes),
			expectedStatus:    http.StatusBadRequest,
			unexpectedErrorID: "api.file.upload_file.incorrect_number_of_client_ids.app_error",
		},
		{
			title: "more client_ids values than the form data limit after channel_id",
			parts: append(
				[]uploadMultipartPart{{formName: "channel_id", value: channelID}},
				repeatedFormValueParts("client_ids", 2*maxMultipartPrebufferBytes)...,
			),
			expectedStatus:    http.StatusBadRequest,
			unexpectedErrorID: "api.file.upload_file.incorrect_number_of_client_ids.app_error",
		},
		{
			title: "more client_ids values than the form data limit after a file part",
			parts: append(
				[]uploadMultipartPart{
					{formName: "client_ids", value: []byte("1")},
					{formName: "files", fileName: "test.png", value: fileBlob},
				},
				repeatedFormValueParts("client_ids", 2*maxMultipartPrebufferBytes)...,
			),
			query:             "?channel_id=" + th.BasicChannel.Id,
			expectedStatus:    http.StatusBadRequest,
			unexpectedErrorID: "api.file.upload_file.incorrect_number_of_client_ids.app_error",
		},
		{
			title:          "more repeated channel_id values than the form data limit",
			parts:          repeatedFormValueParts("channel_id", 2*maxMultipartPrebufferBytes),
			expectedStatus: http.StatusBadRequest,
		},
		{
			// Enough values carrying nothing of their own that what is charged
			// for holding each of them reaches the limit, as long as that is
			// at least 128 bytes.
			title: "more values carrying nothing than the form data limit",
			parts: append(
				[]uploadMultipartPart{{formName: "channel_id", value: channelID}},
				emptyFormValueParts("client_ids", maxMultipartPrebufferBytes/128+1)...,
			),
			expectedStatus:    http.StatusBadRequest,
			unexpectedErrorID: "api.file.upload_file.incorrect_number_of_client_ids.app_error",
		},
		{
			// The body is read again from its start once channel_id is known,
			// so what a request carries on either side of it counts together
			// even though neither side reaches the limit on its own.
			title: "more client_ids values on both sides of channel_id than the form data limit together",
			parts: append(
				append(
					repeatedFormValueParts("client_ids", 3*maxMultipartPrebufferBytes/5),
					uploadMultipartPart{formName: "channel_id", value: channelID},
				),
				repeatedFormValueParts("client_ids", 3*maxMultipartPrebufferBytes/5)...,
			),
			expectedStatus:    http.StatusBadRequest,
			unexpectedErrorID: "api.file.upload_file.incorrect_number_of_client_ids.app_error",
		},
		{
			title: "client_ids value over the limit before channel_id",
			parts: []uploadMultipartPart{
				{formName: "files", fileName: "test.png", value: fileBlob},
				{formName: "client_ids", value: overFormDataValue},
				{formName: "channel_id", value: channelID},
			},
			expectedStatus: http.StatusBadRequest,
		},
	}

	for _, tc := range testCases {
		t.Run(tc.title, func(t *testing.T) {
			body, contentType := buildUploadMultipartBody(t, tc.parts...)

			fileResp, resp, err := testDoUploadFileRequest(t, th.Client, tc.query, body, contentType, -1)
			checkHTTPStatus(t, resp, tc.expectedStatus)

			if tc.expectedStatus != http.StatusCreated {
				require.Error(t, err)
				if tc.unexpectedErrorID != "" {
					var appErr *model.AppError
					require.True(t, errors.As(err, &appErr), "should have been a model.AppError")
					require.NotEqual(t, tc.unexpectedErrorID, appErr.Id,
						"the response should report the limit that was reached")
				}
				return
			}

			require.NoError(t, err)
			require.NotNil(t, fileResp)
			require.Len(t, fileResp.FileInfos, tc.expectedFiles)
			for _, info := range fileResp.FileInfos {
				require.Equal(t, int64(len(fileBlob)), info.Size)

				dbInfo, storeErr := th.App.Srv().Store().FileInfo().Get(info.Id)
				require.NoError(t, storeErr)
				require.NoError(t, th.cleanupTestFile(dbInfo))
			}
		})
	}
}

// patternedBytes returns n bytes whose value depends on both seed and their
// own position, so that content read back can be compared against what was
// sent and a shift or a truncation shows up as a difference.
func patternedBytes(seed, n int) []byte {
	b := make([]byte, n)
	for i := range b {
		b[i] = byte(seed + i*31 + i/97)
	}

	return b
}

// legacyUploadedFile is a file a multipart upload is expected to store.
type legacyUploadedFile struct {
	name    string
	content []byte
}

// TestUploadFileMultipartLegacyForm covers the multipart uploads whose first
// part is a file, which are read through the buffered path: the whole form is
// parsed up front, with its file parts written to temporary files, before the
// files are stored.
//
// It does not use mainHelper.Parallel so that the temporary directory it
// watches is only written to by the requests it makes.
func TestUploadFileMultipartLegacyForm(t *testing.T) {
	th := Setup(t).InitBasic(t)
	if *th.App.Config().FileSettings.DriverName == "" {
		t.Skip("skipping because no file driver is enabled")
	}

	th.App.UpdateConfig(func(cfg *model.Config) {
		// Get better error messages
		*cfg.ServiceSettings.EnableDeveloper = true
		// Content extraction runs after the response is written, and would
		// read the stored file for reasons of its own.
		*cfg.FileSettings.ExtractContent = false
	})

	// os.TempDir reads TMPDIR on every call, so pointing it at a directory of
	// this test's own makes the files the form is written to observable.
	tempDir := t.TempDir()
	t.Setenv("TMPDIR", tempDir)
	require.Equal(t, tempDir, os.TempDir())

	fileBlob := fileBytes(t, "test.png")
	channelID := []byte(th.BasicChannel.Id)

	// Larger than the number of bytes the form holds in memory, so the part is
	// written to a temporary file and read back from it.
	firstLargeBlob := patternedBytes(1, 2*maxMultipartPrebufferBytes)
	secondLargeBlob := patternedBytes(2, 3*maxMultipartPrebufferBytes/2)

	testCases := []struct {
		title string
		parts []uploadMultipartPart

		expectedFiles     []legacyUploadedFile
		expectedClientIDs []string
	}{
		{
			title: "file part before channel_id",
			parts: []uploadMultipartPart{
				{formName: "files", fileName: "test.png", value: fileBlob},
				{formName: "channel_id", value: channelID},
			},
			expectedFiles:     []legacyUploadedFile{{name: "test.png", content: fileBlob}},
			expectedClientIDs: []string{},
		},
		{
			title: "file parts larger than the form holds in memory",
			parts: []uploadMultipartPart{
				{formName: "files", fileName: "first.bin", value: firstLargeBlob},
				{formName: "files", fileName: "second.bin", value: secondLargeBlob},
				{formName: "channel_id", value: channelID},
			},
			expectedFiles: []legacyUploadedFile{
				{name: "first.bin", content: firstLargeBlob},
				{name: "second.bin", content: secondLargeBlob},
			},
			expectedClientIDs: []string{},
		},
		{
			title: "one client_id for each of two file parts",
			parts: []uploadMultipartPart{
				{formName: "client_ids", value: []byte("1")},
				{formName: "client_ids", value: []byte("2")},
				{formName: "files", fileName: "first.bin", value: firstLargeBlob},
				{formName: "files", fileName: "test.png", value: fileBlob},
				{formName: "channel_id", value: channelID},
			},
			expectedFiles: []legacyUploadedFile{
				{name: "first.bin", content: firstLargeBlob},
				{name: "test.png", content: fileBlob},
			},
			expectedClientIDs: []string{"1", "2"},
		},
	}

	tempFiles := func(t *testing.T) []string {
		t.Helper()

		names, err := filepath.Glob(filepath.Join(tempDir, "multipart-*"))
		require.NoError(t, err)

		return names
	}

	for _, tc := range testCases {
		t.Run(tc.title, func(t *testing.T) {
			body, contentType := buildUploadMultipartBody(t, tc.parts...)

			before := tempFiles(t)

			fileResp, resp, err := testDoUploadFileRequest(t, th.Client, "", body, contentType, -1)
			require.NoError(t, err)
			checkHTTPStatus(t, resp, http.StatusCreated)
			require.NotNil(t, fileResp)

			require.Equal(t, before, tempFiles(t),
				"the temporary files the form was written to should not have been left behind")

			require.Equal(t, tc.expectedClientIDs, fileResp.ClientIds)
			require.Len(t, fileResp.FileInfos, len(tc.expectedFiles))

			for i, info := range fileResp.FileInfos {
				expected := tc.expectedFiles[i]

				require.Equal(t, expected.name, info.Name)
				require.Equal(t, int64(len(expected.content)), info.Size)

				stored, storedResp, storedErr := th.Client.GetFile(context.Background(), info.Id)
				require.NoError(t, storedErr)
				CheckOKStatus(t, storedResp)
				require.True(t, bytes.Equal(expected.content, stored),
					"the file should be stored with the bytes it was uploaded with")

				dbInfo, storeErr := th.App.Srv().Store().FileInfo().Get(info.Id)
				require.NoError(t, storeErr)
				require.NoError(t, th.cleanupTestFile(dbInfo))
			}
		})
	}

	t.Run("rejected form does not leave temporary files behind", func(t *testing.T) {
		body, contentType := buildUploadMultipartBody(t,
			uploadMultipartPart{formName: "files", fileName: "first.bin", value: firstLargeBlob},
			uploadMultipartPart{formName: "client_ids", value: bytes.Repeat([]byte("a"), maxMultipartFormDataBytes+1)},
			uploadMultipartPart{formName: "channel_id", value: channelID},
		)

		before := tempFiles(t)

		_, resp, err := testDoUploadFileRequest(t, th.Client, "", body, contentType, -1)
		require.Error(t, err)
		checkHTTPStatus(t, resp, http.StatusBadRequest)

		require.Equal(t, before, tempFiles(t))
	})

	t.Run("form names count towards the form data limit", func(t *testing.T) {
		parts := []uploadMultipartPart{{formName: "files", fileName: "test.png", value: fileBlob}}
		for i := range 4 {
			parts = append(parts, uploadMultipartPart{formName: strings.Repeat(string(rune('a'+i)), maxMultipartPrebufferBytes/3)})
		}
		parts = append(parts, uploadMultipartPart{formName: "channel_id", value: channelID})
		body, contentType := buildUploadMultipartBody(t, parts...)

		_, resp, err := testDoUploadFileRequest(t, th.Client, "", body, contentType, -1)
		require.Error(t, err)
		checkHTTPStatus(t, resp, http.StatusBadRequest)
	})
}

// TestUploadFileMultipartBodyTooLarge checks that a multipart upload whose body
// is longer than MaxFileSize is answered with 413 on both the buffered and the
// streaming path.
func TestUploadFileMultipartBodyTooLarge(t *testing.T) {
	mainHelper.Parallel(t)
	th := Setup(t).InitBasic(t)
	if *th.App.Config().FileSettings.DriverName == "" {
		t.Skip("skipping because no file driver is enabled")
	}

	const maxFileSize = 4 * 1024
	th.App.UpdateConfig(func(cfg *model.Config) { *cfg.FileSettings.MaxFileSize = maxFileSize })

	channelID := []byte(th.BasicChannel.Id)
	overMaxFileSize := patternedBytes(1, 2*maxFileSize)
	require.Less(t, len(overMaxFileSize), maxMultipartFormDataBytes)

	testCases := []struct {
		title string
		parts []uploadMultipartPart
		query string
	}{
		{
			title: "file part before channel_id",
			parts: []uploadMultipartPart{
				{formName: "files", fileName: "test.bin", value: overMaxFileSize},
				{formName: "channel_id", value: channelID},
			},
		},
		{
			title: "client_ids value with channel_id in the query",
			parts: []uploadMultipartPart{
				{formName: "client_ids", value: overMaxFileSize},
			},
			query: "?channel_id=" + th.BasicChannel.Id,
		},
		{
			title: "part without a form name with channel_id in the query",
			parts: []uploadMultipartPart{
				{value: overMaxFileSize},
			},
			query: "?channel_id=" + th.BasicChannel.Id,
		},
	}

	for _, tc := range testCases {
		t.Run(tc.title, func(t *testing.T) {
			body, contentType := buildUploadMultipartBody(t, tc.parts...)

			_, resp, err := testDoUploadFileRequest(t, th.Client, tc.query, body, contentType, -1)
			require.Error(t, err)
			checkHTTPStatus(t, resp, http.StatusRequestEntityTooLarge)
		})
	}
}

// TestUploadFileMultipartBufferBounds checks that the memory the file upload
// endpoint allocates while handling a multipart request stays flat as the parts
// of that request grow: a run with a large part is compared against a reference
// run of the same shape with a small one.
//
// It does not use mainHelper.Parallel so that the allocation it measures is
// attributable to the request under test.
func TestUploadFileMultipartBufferBounds(t *testing.T) {
	th := Setup(t).InitBasic(t)
	if *th.App.Config().FileSettings.DriverName == "" {
		t.Skip("skipping because no file driver is enabled")
	}

	th.App.UpdateConfig(func(cfg *model.Config) {
		// Get better error messages
		*cfg.ServiceSettings.EnableDeveloper = true
		// Content extraction runs after the response is written, so keep it out
		// of the measurement.
		*cfg.FileSettings.ExtractContent = false
	})

	const (
		referenceSize = 64 * 1024
		measuredSize  = overLimitPartSize
		// Allocation may grow by at most the extra bytes sent, which allows for
		// the fixed per-request cost while still failing if a copy of the part
		// is kept for the duration of the request.
		allowedGrowth = measuredSize - referenceSize
		// The lowest of several samples is used, so that an unrelated
		// allocation elsewhere in the process cannot inflate the result.
		samples = 3
	)

	mib := func(n int64) float64 {
		return float64(n) / (1024 * 1024)
	}

	// allocatedFor returns the lowest TotalAlloc delta observed across samples
	// of the same request, and the status code it answered with.
	allocatedFor := func(t *testing.T, query, contentType string, body []byte) (int64, int) {
		t.Helper()

		lowest := int64(0)
		status := 0
		for i := range samples {
			var before, after runtime.MemStats

			runtime.GC()
			runtime.ReadMemStats(&before)

			_, resp, _ := testDoUploadFileRequest(t, th.Client, query, body, contentType, -1)

			runtime.GC()
			runtime.ReadMemStats(&after)

			require.NotNil(t, resp)
			status = resp.StatusCode

			allocated := int64(after.TotalAlloc - before.TotalAlloc)
			if i == 0 || allocated < lowest {
				lowest = allocated
			}
		}

		return lowest, status
	}

	testCases := []struct {
		title string
		query string
		parts func(payload []byte) []uploadMultipartPart

		// expectedStatus is asserted only for the shapes that are expected to
		// upload a file: what the endpoint answers to the rest is the subject
		// of TestUploadFileMultipartFieldLimits, not of this test.
		expectedStatus int
	}{
		{
			title: "client_ids value",
			parts: func(payload []byte) []uploadMultipartPart {
				return []uploadMultipartPart{{formName: "client_ids", value: payload}}
			},
		},
		{
			title: "part without a form name",
			parts: func(payload []byte) []uploadMultipartPart {
				return []uploadMultipartPart{{value: payload}}
			},
		},
		{
			title: "file part with channel_id in the query string",
			query: "?channel_id=" + th.BasicChannel.Id,
			parts: func(payload []byte) []uploadMultipartPart {
				return []uploadMultipartPart{{formName: "files", fileName: "upload.bin", value: payload}}
			},
			expectedStatus: http.StatusCreated,
		},
		{
			title: "client_ids values after channel_id",
			parts: func(payload []byte) []uploadMultipartPart {
				return append(
					[]uploadMultipartPart{{formName: "channel_id", value: []byte(th.BasicChannel.Id)}},
					repeatedFormValueParts("client_ids", len(payload))...,
				)
			},
		},
		{
			title: "client_ids values after a file part",
			query: "?channel_id=" + th.BasicChannel.Id,
			parts: func(payload []byte) []uploadMultipartPart {
				return append(
					[]uploadMultipartPart{
						{formName: "client_ids", value: []byte("1")},
						{formName: "files", fileName: "upload.bin", value: []byte("x")},
					},
					repeatedFormValueParts("client_ids", len(payload))...,
				)
			},
		},
		{
			title: "repeated channel_id values",
			parts: func(payload []byte) []uploadMultipartPart {
				return repeatedFormValueParts("channel_id", len(payload))
			},
		},
		{
			title: "repeated parts without a form name",
			parts: func(payload []byte) []uploadMultipartPart {
				return append(
					[]uploadMultipartPart{{formName: "channel_id", value: []byte(th.BasicChannel.Id)}},
					repeatedFormValueParts("", len(payload))...,
				)
			},
		},
		{
			title: "client_ids value before channel_id",
			parts: func(payload []byte) []uploadMultipartPart {
				return []uploadMultipartPart{
					{formName: "files", fileName: "upload.bin", value: []byte("x")},
					{formName: "client_ids", value: payload},
					{formName: "channel_id", value: []byte(th.BasicChannel.Id)},
				}
			},
		},
		{
			title: "quoted-printable client_ids value that decodes to nothing",
			parts: func(payload []byte) []uploadMultipartPart {
				return []uploadMultipartPart{
					{formName: "channel_id", value: []byte(th.BasicChannel.Id)},
					{
						formName:         "client_ids",
						value:            bytes.Repeat([]byte("=\r\n"), len(payload)/3),
						transferEncoding: "quoted-printable",
					},
				}
			},
		},
	}

	for _, tc := range testCases {
		t.Run(tc.title, func(t *testing.T) {
			referenceBody, contentType := buildUploadMultipartBody(t, tc.parts(bytes.Repeat([]byte("a"), referenceSize))...)
			measuredBody, measuredContentType := buildUploadMultipartBody(t, tc.parts(bytes.Repeat([]byte("a"), measuredSize))...)

			referenceAlloc, referenceStatus := allocatedFor(t, tc.query, contentType, referenceBody)
			measuredAlloc, measuredStatus := allocatedFor(t, tc.query, measuredContentType, measuredBody)

			for _, status := range []int{referenceStatus, measuredStatus} {
				require.NotContains(t, []int{http.StatusUnauthorized, http.StatusForbidden}, status,
					"the request did not reach the multipart handling path")
				require.Less(t, status, http.StatusInternalServerError,
					"the request was not handled, so what it allocated says nothing about the shape under test")
				if tc.expectedStatus != 0 {
					require.Equal(t, tc.expectedStatus, status)
				}
			}

			growth := measuredAlloc - referenceAlloc
			t.Logf("part size %.1f MiB -> %.1f MiB, allocation %.1f MiB -> %.1f MiB",
				mib(referenceSize), mib(measuredSize), mib(referenceAlloc), mib(measuredAlloc))

			require.LessOrEqual(t, growth, int64(allowedGrowth),
				"allocation grew by %.1f MiB (limit %.1f MiB) for %.1f MiB of extra request data: reference run allocated %.1f MiB, measured run %.1f MiB",
				mib(growth), mib(allowedGrowth), mib(measuredSize-referenceSize), mib(referenceAlloc), mib(measuredAlloc))
		})
	}
}

func TestGetFile(t *testing.T) {
	mainHelper.Parallel(t)
	th := Setup(t).InitBasic(t)
	client := th.Client
	channel := th.BasicChannel

	if *th.App.Config().FileSettings.DriverName == "" {
		t.Skip("skipping because no file driver is enabled")
	}

	t.Run("base case", func(t *testing.T) {
		sent, err := testutils.ReadTestFile("test.png")
		require.NoError(t, err)

		fileResp, _, err := client.UploadFile(context.Background(), sent, channel.Id, "test.png")
		require.NoError(t, err)

		fileId := fileResp.FileInfos[0].Id

		data, _, err := client.GetFile(context.Background(), fileId)
		require.NoError(t, err)
		require.NotEqual(t, 0, len(data), "should not be empty")

		for i := range data {
			require.Equal(t, sent[i], data[i], "received file didn't match sent one")
		}

		_, resp, err := client.GetFile(context.Background(), "junk")
		require.Error(t, err)
		CheckBadRequestStatus(t, resp)

		_, resp, err = client.GetFile(context.Background(), model.NewId())
		require.Error(t, err)
		CheckNotFoundStatus(t, resp)

		_, err = client.Logout(context.Background())
		require.NoError(t, err)
		_, resp, err = client.GetFile(context.Background(), fileId)
		require.Error(t, err)
		CheckUnauthorizedStatus(t, resp)
	})

	t.Run("content reviewer should be able to get file of channel and team they are not a member of", func(t *testing.T) {
		th.LoginBasic(t)
		ok := th.App.Srv().SetLicense(model.NewTestLicenseSKU(model.LicenseShortSkuEnterpriseAdvanced))
		require.True(t, ok, "failed to set license")

		defer func() {
			appErr := th.App.Srv().RemoveLicense()
			require.Nil(t, appErr)
		}()

		newChannel := th.CreatePrivateChannel(t)

		sent, err := testutils.ReadTestFile("test.png")
		require.NoError(t, err)

		fileResp, _, err := client.UploadFile(context.Background(), sent, channel.Id, "test.png")
		require.NoError(t, err)

		post := th.CreatePostWithFilesWithClient(t, client, newChannel, fileResp.FileInfos[0])

		reviewer := th.CreateUser(t)
		response, err := th.SystemAdminClient.SaveContentFlaggingSettings(context.Background(), &model.ContentFlaggingSettingsRequest{
			ContentFlaggingSettingsBase: model.ContentFlaggingSettingsBase{
				EnableContentFlagging: new(true),
			},
			ReviewerSettings: &model.ReviewSettingsRequest{
				ReviewerSettings: model.ReviewerSettings{
					CommonReviewers: new(true),
				},
				ReviewerIDsSettings: model.ReviewerIDsSettings{
					CommonReviewerIds: []string{reviewer.Id},
				},
			},
		})
		require.NoError(t, err)
		CheckOKStatus(t, response)

		response, err = client.FlagPostForContentReview(context.Background(), post.Id, &model.FlagContentRequest{
			Reason:  "Classification mismatch",
			Comment: "This is sensitive content",
		})
		require.NoError(t, err)
		CheckOKStatus(t, response)

		reviewerClient := th.CreateClient()
		_, response, err = reviewerClient.Login(context.Background(), reviewer.Email, reviewer.Password)
		require.NoError(t, err)
		CheckOKStatus(t, response)

		_, response, err = reviewerClient.GetFileAsContentReviewer(context.Background(), fileResp.FileInfos[0].Id, post.Id)
		require.NoError(t, err)
		CheckOKStatus(t, response)

		// Try again after removing the user from content reviewers
		response, err = th.SystemAdminClient.SaveContentFlaggingSettings(context.Background(), &model.ContentFlaggingSettingsRequest{
			ContentFlaggingSettingsBase: model.ContentFlaggingSettingsBase{
				EnableContentFlagging: new(true),
			},
			ReviewerSettings: &model.ReviewSettingsRequest{
				ReviewerSettings: model.ReviewerSettings{
					CommonReviewers: new(true),
				},
				ReviewerIDsSettings: model.ReviewerIDsSettings{
					CommonReviewerIds: []string{th.BasicUser.Id},
				},
			},
		})
		require.NoError(t, err)
		CheckOKStatus(t, response)

		_, response, err = reviewerClient.GetFileAsContentReviewer(context.Background(), fileResp.FileInfos[0].Id, post.Id)
		require.Error(t, err)
		CheckForbiddenStatus(t, response)
	})

	t.Run("deleted file is indistinguishable from a file that never existed", func(t *testing.T) {
		th.LoginBasic(t)

		// Remove the file info through the store. DeletePost does this in a background
		// goroutine, which would make the test racy.
		removeWithPost := func(t *testing.T, post *model.Post, _ *model.FileInfo) {
			t.Helper()
			_, storeErr := th.App.Srv().Store().FileInfo().DeleteForPost(th.Context, post.Id)
			require.NoError(t, storeErr)
		}
		removeFromPost := func(t *testing.T, post *model.Post, fileInfo *model.FileInfo) {
			t.Helper()
			storeErr := th.App.Srv().Store().FileInfo().DeleteForPostByIds(th.Context, post.Id, []string{fileInfo.Id})
			require.NoError(t, storeErr)
		}

		memberClient := th.CreateClient()
		th.LoginBasic2WithClient(t, memberClient)

		testCases := []struct {
			name           string
			withCacheLayer bool
			remove         func(*testing.T, *model.Post, *model.FileInfo)
			reader         *model.Client4
		}{
			{name: "with cache layer, deleted with its post", withCacheLayer: true, remove: removeWithPost, reader: client},
			{name: "with cache layer, detached from its post", withCacheLayer: true, remove: removeFromPost, reader: client},
			{name: "without cache layer, deleted with its post", withCacheLayer: false, remove: removeWithPost, reader: client},
			{name: "without cache layer, detached from its post", withCacheLayer: false, remove: removeFromPost, reader: client},
			{name: "with cache layer, deleted with its post, another channel member", withCacheLayer: true, remove: removeWithPost, reader: memberClient},
		}

		for _, tc := range testCases {
			t.Run(tc.name, func(t *testing.T) {
				if tc.withCacheLayer {
					require.True(t, th.IncludeCacheLayer)
				} else {
					// Run this case against the store the harness was given.
					originalStore := th.App.Srv().Store()
					th.App.Srv().SetStore(th.Store)
					t.Cleanup(func() {
						th.App.Srv().SetStore(originalStore)
					})
				}

				post, fileInfo := uploadFileAndCreatePost(t, th, client)

				data, _, err := tc.reader.GetFile(context.Background(), fileInfo.Id)
				require.NoError(t, err)
				require.NotEmpty(t, data)

				tc.remove(t, post, fileInfo)

				// A removed file is reported with the same status and error as a file id that was never created.
				_, deletedResp, err := tc.reader.GetFile(context.Background(), fileInfo.Id)
				require.Error(t, err)
				CheckNotFoundStatus(t, deletedResp)
				CheckErrorID(t, err, "api.file.get_file_info.app_error")

				_, missingResp, err := tc.reader.GetFile(context.Background(), model.NewId())
				require.Error(t, err)
				CheckNotFoundStatus(t, missingResp)
				CheckErrorID(t, err, "api.file.get_file_info.app_error")
			})
		}
	})

	t.Run("deleted file is not served from a lagging replica", func(t *testing.T) {
		th.LoginBasic(t)

		post, fileInfo := uploadFileAndCreatePost(t, th, client)

		originalStore := th.App.Srv().Store()
		beforeDelete, storeErr := originalStore.FileInfo().GetByIds([]string{fileInfo.Id}, true, false, true)
		require.NoError(t, storeErr)
		require.Len(t, beforeDelete, 1)

		_, storeErr = originalStore.FileInfo().DeleteForPost(th.Context, post.Id)
		require.NoError(t, storeErr)

		lagging := &replicaLagFileInfoStore{FileInfoStore: originalStore.FileInfo(), staleInfo: beforeDelete[0]}
		th.App.Srv().SetStore(&replicaLagFileStore{Store: originalStore, fileInfos: lagging})
		t.Cleanup(func() {
			th.App.Srv().SetStore(originalStore)
		})

		_, resp, err := client.GetFile(context.Background(), fileInfo.Id)
		require.Error(t, err)
		CheckNotFoundStatus(t, resp)
		CheckErrorID(t, err, "api.file.get_file_info.app_error")
	})

	t.Run("content reviewer can get a deleted file", func(t *testing.T) {
		th.LoginBasic(t)
		ok := th.App.Srv().SetLicense(model.NewTestLicenseSKU(model.LicenseShortSkuEnterpriseAdvanced))
		require.True(t, ok, "failed to set license")
		t.Cleanup(func() {
			appErr := th.App.Srv().RemoveLicense()
			require.Nil(t, appErr)
		})

		appErr := setBasicCommonReviewerConfig(th)
		require.Nil(t, appErr)

		sent, err := testutils.ReadTestFile("test.png")
		require.NoError(t, err)

		removeWithPost := func(t *testing.T, post *model.Post, _ *model.FileInfo) {
			t.Helper()
			_, storeErr := th.App.Srv().Store().FileInfo().DeleteForPost(th.Context, post.Id)
			require.NoError(t, storeErr)
		}
		removeFromPost := func(t *testing.T, post *model.Post, fileInfo *model.FileInfo) {
			t.Helper()
			storeErr := th.App.Srv().Store().FileInfo().DeleteForPostByIds(th.Context, post.Id, []string{fileInfo.Id})
			require.NoError(t, storeErr)
		}

		testCases := []struct {
			name      string
			priorRead bool
			remove    func(*testing.T, *model.Post, *model.FileInfo)
		}{
			{name: "deleted with its post", priorRead: false, remove: removeWithPost},
			{name: "deleted with its post after it was read", priorRead: true, remove: removeWithPost},
			{name: "detached from its post after it was read", priorRead: true, remove: removeFromPost},
		}

		for _, tc := range testCases {
			t.Run(tc.name, func(t *testing.T) {
				post, fileInfo := uploadFileAndCreatePost(t, th, client)

				if tc.priorRead {
					data, _, readErr := client.GetFile(context.Background(), fileInfo.Id)
					require.NoError(t, readErr)
					require.Equal(t, sent, data)
				}

				flagPostViaAPI(t, client, post.Id)
				tc.remove(t, post, fileInfo)

				data, response, getErr := client.GetFileAsContentReviewer(context.Background(), fileInfo.Id, post.Id)
				require.NoError(t, getErr)
				CheckOKStatus(t, response)
				require.Equal(t, sent, data)
			})
		}
	})
}

// replicaLagFileInfoStore simulates a read replica that still holds an earlier copy
// of one file info. Any GetByIds lookup of that file which is not pinned to the master
// DB returns the earlier copy; every other lookup passes through to the real store.
type replicaLagFileInfoStore struct {
	store.FileInfoStore

	staleInfo *model.FileInfo
}

func (s *replicaLagFileInfoStore) GetByIds(ids []string, includeDeleted, allowFromCache, readFromMaster bool) ([]*model.FileInfo, error) {
	if !readFromMaster && len(ids) == 1 && ids[0] == s.staleInfo.Id {
		stale := *s.staleInfo
		return []*model.FileInfo{&stale}, nil
	}
	return s.FileInfoStore.GetByIds(ids, includeDeleted, allowFromCache, readFromMaster)
}

type replicaLagFileStore struct {
	store.Store
	fileInfos *replicaLagFileInfoStore
}

func (s *replicaLagFileStore) FileInfo() store.FileInfoStore {
	return s.fileInfos
}

func TestGetFileAsContentReviewer(t *testing.T) {
	mainHelper.Parallel(t)
	th := Setup(t).InitBasic(t)

	if *th.App.Config().FileSettings.DriverName == "" {
		t.Skip("skipping because no file driver is enabled")
	}

	ok := th.App.Srv().SetLicense(model.NewTestLicenseSKU(model.LicenseShortSkuEnterpriseAdvanced))
	require.True(t, ok, "failed to set license")
	defer th.RemoveLicense(t)

	appErr := setBasicCommonReviewerConfig(th)
	require.Nil(t, appErr)

	owningPost, fileInfo := uploadFileAndCreatePost(t, th, th.Client)
	flagPostViaAPI(t, th.Client, owningPost.Id)

	otherFlaggedPost := th.CreatePost(t)
	flagPostViaAPI(t, th.Client, otherFlaggedPost.Id)

	unflaggedPost := th.CreatePost(t)

	nonReviewer := th.CreateUser(t)
	isReviewer, appErr := th.App.IsUserTeamContentReviewer(nonReviewer.Id, th.BasicTeam.Id)
	require.Nil(t, appErr)
	require.False(t, isReviewer, "test fixture is wrong: the probing user must not be a reviewer")

	nonReviewerClient := th.CreateClient()
	_, response, err := nonReviewerClient.Login(context.Background(), nonReviewer.Email, nonReviewer.Password)
	require.NoError(t, err)
	CheckOKStatus(t, response)

	t.Run("non-reviewer cannot distinguish content flagging state", func(t *testing.T) {
		probes := []struct {
			name          string
			flaggedPostId string
		}{
			{"file's own post, flagged", owningPost.Id},
			{"post exists but is not flagged", unflaggedPost.Id},
			{"post is flagged but does not own the file", otherFlaggedPost.Id},
		}

		for _, probe := range probes {
			t.Run(probe.name, func(t *testing.T) {
				data, response, err := nonReviewerClient.GetFileAsContentReviewer(context.Background(), fileInfo.Id, probe.flaggedPostId)
				require.Error(t, err)
				CheckForbiddenStatus(t, response)
				CheckErrorID(t, err, "api.data_spillage.error.user_not_reviewer")
				require.Empty(t, data, "no file content should be returned")
			})
		}
	})

	t.Run("reviewer cannot fetch a file from a DM or GM channel", func(t *testing.T) {
		sent, err := testutils.ReadTestFile("test.png")
		require.NoError(t, err)

		dmChannel := th.CreateDmChannel(t, th.BasicUser2)
		gmChannel, appErr := th.App.CreateGroupChannel(th.Context, []string{th.BasicUser.Id, th.BasicUser2.Id, th.SystemAdminUser.Id}, th.BasicUser.Id)
		require.Nil(t, appErr)

		for _, channel := range []*model.Channel{dmChannel, gmChannel} {
			fileResponse, _, err := th.Client.UploadFile(context.Background(), sent, channel.Id, "test.png")
			require.NoError(t, err)
			require.Len(t, fileResponse.FileInfos, 1)

			post := th.CreatePostInChannelWithFiles(t, channel, fileResponse.FileInfos[0])

			data, response, err := th.Client.GetFileAsContentReviewer(context.Background(), fileResponse.FileInfos[0].Id, post.Id)
			require.Error(t, err)
			CheckBadRequestStatus(t, response)
			CheckErrorID(t, err, "api.data_spillage.error.invalid_channel_type")
			require.Empty(t, data, "no file content should be returned")
		}
	})
}

func TestGetFileAsSystemAdmin(t *testing.T) {
	mainHelper.Parallel(t)
	th := Setup(t).InitBasic(t)

	if *th.App.Config().FileSettings.DriverName == "" {
		t.Skip("skipping because no file driver is enabled")
	}

	sent, err := testutils.ReadTestFile("test.png")
	require.NoError(t, err)

	t.Run("public channel without membership", func(t *testing.T) {
		publicChannel := th.CreateChannelWithClient(t, th.Client, model.ChannelTypeOpen)
		fileResp, _, err := th.Client.UploadFile(context.Background(), sent, publicChannel.Id, "test.png")
		require.NoError(t, err)
		_, _, err = th.SystemAdminClient.GetFile(context.Background(), fileResp.FileInfos[0].Id)
		require.NoError(t, err)
	})

	t.Run("public channel with membership", func(t *testing.T) {
		publicChannel := th.CreatePublicChannel(t)
		th.LinkUserToTeam(t, th.SystemAdminUser, th.BasicTeam)
		th.AddUserToChannel(t, th.SystemAdminUser, publicChannel)
		fileResp, _, err := th.Client.UploadFile(context.Background(), sent, publicChannel.Id, "test.png")
		require.NoError(t, err)
		_, _, err = th.SystemAdminClient.GetFile(context.Background(), fileResp.FileInfos[0].Id)
		require.NoError(t, err)
	})

	t.Run("private channel without membership", func(t *testing.T) {
		privateChannel := th.CreatePrivateChannel(t)
		privateFileResp, _, err := th.Client.UploadFile(context.Background(), sent, privateChannel.Id, "test.png")
		require.NoError(t, err)
		_, _, err = th.SystemAdminClient.GetFile(context.Background(), privateFileResp.FileInfos[0].Id)
		require.NoError(t, err)
	})

	t.Run("private channel with membership", func(t *testing.T) {
		privateChannel := th.CreatePrivateChannel(t)
		th.LinkUserToTeam(t, th.SystemAdminUser, th.BasicTeam)
		th.AddUserToChannel(t, th.SystemAdminUser, privateChannel)
		fileResp, _, err := th.Client.UploadFile(context.Background(), sent, privateChannel.Id, "test.png")
		require.NoError(t, err)
		_, _, err = th.SystemAdminClient.GetFile(context.Background(), fileResp.FileInfos[0].Id)
		require.NoError(t, err)
	})

	t.Run("direct message without membership", func(t *testing.T) {
		dmChannel := th.CreateDmChannel(t, th.BasicUser2)
		dmFileResp, _, err := th.Client.UploadFile(context.Background(), sent, dmChannel.Id, "test.png")
		require.NoError(t, err)
		_, _, err = th.SystemAdminClient.GetFile(context.Background(), dmFileResp.FileInfos[0].Id)
		require.NoError(t, err)
	})

	t.Run("direct message with membership", func(t *testing.T) {
		dmChannel, _, err := th.SystemAdminClient.CreateDirectChannel(context.Background(), th.SystemAdminUser.Id, th.BasicUser.Id)
		require.NoError(t, err)
		fileResp, _, err := th.Client.UploadFile(context.Background(), sent, dmChannel.Id, "test.png")
		require.NoError(t, err)
		_, _, err = th.SystemAdminClient.GetFile(context.Background(), fileResp.FileInfos[0].Id)
		require.NoError(t, err)
	})

	t.Run("group message without membership", func(t *testing.T) {
		user3 := th.CreateUser(t)
		gmChannel, _, err := th.Client.CreateGroupChannel(context.Background(), []string{th.BasicUser.Id, th.BasicUser2.Id, user3.Id})
		require.NoError(t, err)
		gmFileResp, _, err := th.Client.UploadFile(context.Background(), sent, gmChannel.Id, "test.png")
		require.NoError(t, err)
		_, _, err = th.SystemAdminClient.GetFile(context.Background(), gmFileResp.FileInfos[0].Id)
		require.NoError(t, err)
	})

	t.Run("group message with membership", func(t *testing.T) {
		user3 := th.CreateUser(t)
		gmChannel, _, err := th.SystemAdminClient.CreateGroupChannel(context.Background(), []string{th.SystemAdminUser.Id, th.BasicUser.Id, user3.Id})
		require.NoError(t, err)
		fileResp, _, err := th.Client.UploadFile(context.Background(), sent, gmChannel.Id, "test.png")
		require.NoError(t, err)
		_, _, err = th.SystemAdminClient.GetFile(context.Background(), fileResp.FileInfos[0].Id)
		require.NoError(t, err)
	})
}

func TestGetFileHeaders(t *testing.T) {
	mainHelper.Parallel(t)
	th := Setup(t).InitBasic(t)

	client := th.Client
	channel := th.BasicChannel

	if *th.App.Config().FileSettings.DriverName == "" {
		t.Skip("skipping because no file driver is enabled")
	}

	CheckStartsWith := func(tb testing.TB, value, prefix, message string) {
		tb.Helper()

		require.True(tb, strings.HasPrefix(value, prefix), fmt.Sprintf("%s: %s", message, value))
	}

	testHeaders := func(data []byte, filename string, expectedContentType string, getInline bool, loadFile bool) func(*testing.T) {
		return func(t *testing.T) {
			if loadFile {
				var err error
				data, err = testutils.ReadTestFile(filename)
				require.NoError(t, err)
			}

			fileResp, _, err := client.UploadFile(context.Background(), data, channel.Id, filename)
			require.NoError(t, err)

			fileId := fileResp.FileInfos[0].Id

			_, resp, err := client.GetFile(context.Background(), fileId)
			require.NoError(t, err)

			CheckStartsWith(t, resp.Header.Get("Content-Type"), expectedContentType, "returned incorrect Content-Type")

			if getInline {
				CheckStartsWith(t, resp.Header.Get("Content-Disposition"), "inline", "returned incorrect Content-Disposition")
			} else {
				CheckStartsWith(t, resp.Header.Get("Content-Disposition"), "attachment", "returned incorrect Content-Disposition")
			}

			_, resp, err = client.DownloadFile(context.Background(), fileId, true)
			require.NoError(t, err)

			CheckStartsWith(t, resp.Header.Get("Content-Type"), expectedContentType, "returned incorrect Content-Type")
			CheckStartsWith(t, resp.Header.Get("Content-Disposition"), "attachment", "returned incorrect Content-Disposition")
		}
	}

	data := []byte("ABC")

	t.Run("png", testHeaders(data, "test.png", "image/png", true, true))
	t.Run("gif", testHeaders(data, "testgif.gif", "image/gif", true, true))
	t.Run("mp4", testHeaders(data, "test.mp4", "video/mp4", true, false))
	t.Run("mp3", testHeaders(data, "test.mp3", "audio/mpeg", true, false))
	t.Run("pdf", testHeaders(data, "test.pdf", "application/pdf", false, false))
	t.Run("txt", testHeaders(data, "test.txt", "text/plain", false, false))
	t.Run("html", testHeaders(data, "test.html", "text/plain", false, false))
	t.Run("js", testHeaders(data, "test.js", "text/plain", false, false))
	// *.go are categorized differently by different platforms
	// t.Run("go", testHeaders(data, "test.go", "text/x-go; charset=utf-8", false, false))
	t.Run("zip", testHeaders(data, "test.zip", "application/zip", false, false))
	// Not every platform can recognize these
	// t.Run("exe", testHeaders(data, "test.exe", "application/x-ms", false))
	t.Run("no extension", testHeaders(data, "test", "application/octet-stream", false, false))
	t.Run("no extension 2", testHeaders([]byte("<html></html>"), "test", "application/octet-stream", false, false))
}

func TestGetFileThumbnail(t *testing.T) {
	mainHelper.Parallel(t)
	th := Setup(t).InitBasic(t)
	client := th.Client
	channel := th.BasicChannel

	if *th.App.Config().FileSettings.DriverName == "" {
		t.Skip("skipping because no file driver is enabled")
	}

	sent, err := testutils.ReadTestFile("test.png")
	require.NoError(t, err)

	fileResp, _, err := client.UploadFile(context.Background(), sent, channel.Id, "test.png")
	require.NoError(t, err)

	fileId := fileResp.FileInfos[0].Id

	data, _, err := client.GetFileThumbnail(context.Background(), fileId)
	require.NoError(t, err)
	require.NotEqual(t, 0, len(data), "should not be empty")

	_, resp, err := client.GetFileThumbnail(context.Background(), "junk")
	require.Error(t, err)
	CheckBadRequestStatus(t, resp)

	_, resp, err = client.GetFileThumbnail(context.Background(), model.NewId())
	require.Error(t, err)
	CheckNotFoundStatus(t, resp)

	_, err = client.Logout(context.Background())
	require.NoError(t, err)
	_, resp, err = client.GetFileThumbnail(context.Background(), fileId)
	require.Error(t, err)
	CheckUnauthorizedStatus(t, resp)

	otherUser := th.CreateUser(t)
	_, _, err = client.Login(context.Background(), otherUser.Email, otherUser.Password)
	require.NoError(t, err)
	_, resp, err = client.GetFileThumbnail(context.Background(), fileId)
	require.Error(t, err)
	CheckForbiddenStatus(t, resp)

	_, err = client.Logout(context.Background())
	require.NoError(t, err)
	_, _, err = th.SystemAdminClient.GetFileThumbnail(context.Background(), fileId)
	require.NoError(t, err)
	CheckForbiddenStatus(t, resp)
}

func TestGetFileThumbnailAsSystemAdmin(t *testing.T) {
	mainHelper.Parallel(t)
	th := Setup(t).InitBasic(t)

	if *th.App.Config().FileSettings.DriverName == "" {
		t.Skip("skipping because no file driver is enabled")
	}

	sent, err := testutils.ReadTestFile("test.png")
	require.NoError(t, err)

	t.Run("public channel without membership", func(t *testing.T) {
		th.LinkUserToTeam(t, th.BasicUser, th.BasicTeam)
		publicChannel := th.CreateChannelWithClient(t, th.Client, model.ChannelTypeOpen)
		fileResp, _, err := th.Client.UploadFile(context.Background(), sent, publicChannel.Id, "test.png")
		require.NoError(t, err)
		_, _, err = th.SystemAdminClient.GetFileThumbnail(context.Background(), fileResp.FileInfos[0].Id)
		require.NoError(t, err)
	})

	t.Run("public channel with membership", func(t *testing.T) {
		th.LinkUserToTeam(t, th.SystemAdminUser, th.BasicTeam)
		publicChannel := th.CreateChannelWithClient(t, th.Client, model.ChannelTypeOpen)
		th.AddUserToChannel(t, th.SystemAdminUser, publicChannel)
		fileResp, _, err := th.Client.UploadFile(context.Background(), sent, publicChannel.Id, "test.png")
		require.NoError(t, err)
		_, _, err = th.SystemAdminClient.GetFileThumbnail(context.Background(), fileResp.FileInfos[0].Id)
		require.NoError(t, err)
	})

	t.Run("private channel without membership", func(t *testing.T) {
		th.LinkUserToTeam(t, th.SystemAdminUser, th.BasicTeam)
		privateChannel := th.CreatePrivateChannel(t)
		privateFileResp, _, err := th.Client.UploadFile(context.Background(), sent, privateChannel.Id, "test.png")
		require.NoError(t, err)
		_, _, err = th.SystemAdminClient.GetFileThumbnail(context.Background(), privateFileResp.FileInfos[0].Id)
		require.NoError(t, err)
	})

	t.Run("private channel with membership", func(t *testing.T) {
		th.LinkUserToTeam(t, th.SystemAdminUser, th.BasicTeam)
		privateChannel := th.CreatePrivateChannel(t)
		th.AddUserToChannel(t, th.SystemAdminUser, privateChannel)
		privateFileResp, _, err := th.Client.UploadFile(context.Background(), sent, privateChannel.Id, "test.png")
		require.NoError(t, err)
		_, _, err = th.SystemAdminClient.GetFileThumbnail(context.Background(), privateFileResp.FileInfos[0].Id)
		require.NoError(t, err)
	})

	t.Run("direct message without membership", func(t *testing.T) {
		dmChannel := th.CreateDmChannel(t, th.BasicUser2)
		dmFileResp, _, err := th.Client.UploadFile(context.Background(), sent, dmChannel.Id, "test.png")
		require.NoError(t, err)
		_, _, err = th.SystemAdminClient.GetFileThumbnail(context.Background(), dmFileResp.FileInfos[0].Id)
		require.NoError(t, err)
	})

	t.Run("direct message with membership", func(t *testing.T) {
		dmChannel, _, err := th.SystemAdminClient.CreateDirectChannel(context.Background(), th.SystemAdminUser.Id, th.BasicUser.Id)
		require.NoError(t, err)
		dmFileResp, _, err := th.Client.UploadFile(context.Background(), sent, dmChannel.Id, "test.png")
		require.NoError(t, err)
		_, _, err = th.SystemAdminClient.GetFileThumbnail(context.Background(), dmFileResp.FileInfos[0].Id)
		require.NoError(t, err)
	})

	t.Run("group message without membership", func(t *testing.T) {
		user3 := th.CreateUser(t)
		gmChannel, _, err := th.Client.CreateGroupChannel(context.Background(), []string{th.BasicUser.Id, th.BasicUser2.Id, user3.Id})
		require.NoError(t, err)
		gmFileResp, _, err := th.Client.UploadFile(context.Background(), sent, gmChannel.Id, "test.png")
		require.NoError(t, err)
		_, _, err = th.SystemAdminClient.GetFileThumbnail(context.Background(), gmFileResp.FileInfos[0].Id)
		require.NoError(t, err)
	})

	t.Run("group message with membership", func(t *testing.T) {
		user3 := th.CreateUser(t)
		gmChannel, _, err := th.SystemAdminClient.CreateGroupChannel(context.Background(), []string{th.SystemAdminUser.Id, th.BasicUser.Id, user3.Id})
		require.NoError(t, err)
		gmFileResp, _, err := th.Client.UploadFile(context.Background(), sent, gmChannel.Id, "test.png")
		require.NoError(t, err)
		_, _, err = th.SystemAdminClient.GetFileThumbnail(context.Background(), gmFileResp.FileInfos[0].Id)
		require.NoError(t, err)
	})
}

func TestGetFileLink(t *testing.T) {
	mainHelper.Parallel(t)
	th := Setup(t).InitBasic(t)
	client := th.Client
	channel := th.BasicChannel

	if *th.App.Config().FileSettings.DriverName == "" {
		t.Skip("skipping because no file driver is enabled")
	}

	th.App.UpdateConfig(func(cfg *model.Config) { *cfg.FileSettings.EnablePublicLink = true })
	th.App.UpdateConfig(func(cfg *model.Config) { *cfg.FileSettings.PublicLinkSalt = model.NewRandomString(32) })

	data, err := testutils.ReadTestFile("test.png")
	require.NoError(t, err)

	fileResp, _, err := client.UploadFile(context.Background(), data, channel.Id, "test.png")
	require.NoError(t, err)

	fileId := fileResp.FileInfos[0].Id

	_, resp, err := client.GetFileLink(context.Background(), fileId)
	require.Error(t, err)
	CheckBadRequestStatus(t, resp)

	// Hacky way to assign file to a post (usually would be done by CreatePost call)
	err = th.App.Srv().Store().FileInfo().AttachToPost(th.Context, fileId, th.BasicPost.Id, th.BasicPost.ChannelId, th.BasicUser.Id)
	require.NoError(t, err)

	th.App.UpdateConfig(func(cfg *model.Config) { *cfg.FileSettings.EnablePublicLink = false })
	_, resp, err = client.GetFileLink(context.Background(), fileId)
	require.Error(t, err)
	CheckForbiddenStatus(t, resp)

	th.App.UpdateConfig(func(cfg *model.Config) { *cfg.FileSettings.EnablePublicLink = true })
	link, _, err := client.GetFileLink(context.Background(), fileId)
	require.NoError(t, err)
	require.NotEqual(t, "", link, "should've received public link")

	_, resp, err = client.GetFileLink(context.Background(), "junk")
	require.Error(t, err)
	CheckBadRequestStatus(t, resp)

	_, resp, err = client.GetFileLink(context.Background(), model.NewId())
	require.Error(t, err)
	CheckNotFoundStatus(t, resp)

	_, err = client.Logout(context.Background())
	require.NoError(t, err)
	_, resp, err = client.GetFileLink(context.Background(), fileId)
	require.Error(t, err)
	CheckUnauthorizedStatus(t, resp)

	otherUser := th.CreateUser(t)
	_, _, err = client.Login(context.Background(), otherUser.Email, otherUser.Password)
	require.NoError(t, err)
	_, resp, err = client.GetFileLink(context.Background(), fileId)
	require.Error(t, err)
	CheckForbiddenStatus(t, resp)

	_, err = client.Logout(context.Background())
	require.NoError(t, err)
	_, _, err = th.SystemAdminClient.GetFileLink(context.Background(), fileId)
	require.NoError(t, err)

	fileInfo, err := th.App.Srv().Store().FileInfo().Get(fileId)
	require.NoError(t, err)
	err = th.cleanupTestFile(fileInfo)
	require.NoError(t, err)
}

func TestGetFilePreviewAndThumbnailFromS3(t *testing.T) {
	mainHelper.Parallel(t)

	const bucket = "file-images-test"
	const originalPath = "test.png"
	original := fileBytes(t, originalPath)
	derivedImage := fileBytes(t, "testjpg.jpg")
	modTime := time.Unix(1_700_000_000, 0)

	objectStore := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/" + bucket, "/" + bucket + "/":
			w.WriteHeader(http.StatusOK)
		case "/" + bucket + "/" + originalPath:
			http.ServeContent(w, r, originalPath, modTime, bytes.NewReader(original))
		case "/" + bucket + "/test_preview.jpg", "/" + bucket + "/test_thumb.jpg":
			http.ServeContent(w, r, "testjpg.jpg", modTime, bytes.NewReader(derivedImage))
		case "/" + bucket + "/denied_preview.jpg", "/" + bucket + "/denied_thumb.jpg":
			w.WriteHeader(http.StatusForbidden)
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	t.Cleanup(objectStore.Close)

	th := SetupConfig(t, func(cfg *model.Config) {
		cfg.FileSettings.DriverName = model.NewPointer(model.ImageDriverS3)
		cfg.FileSettings.AmazonS3Endpoint = model.NewPointer(strings.TrimPrefix(objectStore.URL, "http://"))
		cfg.FileSettings.AmazonS3Bucket = model.NewPointer(bucket)
		cfg.FileSettings.AmazonS3Region = model.NewPointer("us-east-1")
		cfg.FileSettings.AmazonS3AccessKeyId = model.NewPointer(model.MinioAccessKey)
		cfg.FileSettings.AmazonS3SecretAccessKey = model.NewPointer(model.MinioSecretKey)
		cfg.FileSettings.AmazonS3SSL = model.NewPointer(false)
	}).InitBasic(t)

	for _, tc := range []struct {
		name          string
		previewPath   string
		thumbnailPath string
		wantStatus    int
	}{
		{
			name:          "objects available",
			previewPath:   "test_preview.jpg",
			thumbnailPath: "test_thumb.jpg",
			wantStatus:    http.StatusOK,
		},
		{
			name:          "missing object",
			previewPath:   "missing_preview.jpg",
			thumbnailPath: "missing_thumb.jpg",
			wantStatus:    http.StatusNotFound,
		},
		{
			name:          "storage access denied",
			previewPath:   "denied_preview.jpg",
			thumbnailPath: "denied_thumb.jpg",
			wantStatus:    http.StatusInternalServerError,
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			info, err := th.Store.FileInfo().Save(th.Context, &model.FileInfo{
				CreatorId:       th.BasicUser.Id,
				ChannelId:       th.BasicChannel.Id,
				Name:            originalPath,
				Path:            originalPath,
				MimeType:        "image/png",
				Size:            int64(len(original)),
				PreviewPath:     tc.previewPath,
				ThumbnailPath:   tc.thumbnailPath,
				HasPreviewImage: true,
			})
			require.NoError(t, err)

			ctx := context.Background()
			data, _, err := th.Client.GetFile(ctx, info.Id)
			require.NoError(t, err)
			require.Equal(t, original, data)

			for _, endpoint := range []struct {
				name string
				get  func(context.Context, string) ([]byte, *model.Response, error)
			}{
				{name: "preview", get: th.Client.GetFilePreview},
				{name: "thumbnail", get: th.Client.GetFileThumbnail},
			} {
				t.Run(endpoint.name, func(t *testing.T) {
					data, resp, err := endpoint.get(ctx, info.Id)
					if tc.wantStatus == http.StatusOK {
						require.NoError(t, err)
						require.Equal(t, derivedImage, data)
					} else {
						require.Error(t, err)
					}
					require.NotNil(t, resp)
					require.Equal(t, tc.wantStatus, resp.StatusCode)
				})
			}
		})
	}
}

func TestGetFileImageAfterPartialRegeneration(t *testing.T) {
	mainHelper.Parallel(t)
	th := SetupConfig(t, func(cfg *model.Config) {
		cfg.FileSettings.DriverName = new(model.ImageDriverLocal)
	}).InitBasic(t)
	ctx := context.Background()
	original := fileBytes(t, "test.png")

	for _, tc := range []struct {
		name        string
		failPreview bool
		wantStatus  int
	}{
		{name: "missing preview stays 404 after its write fails", failPreview: true, wantStatus: http.StatusNotFound},
		{name: "preview is served despite thumbnail write failure", wantStatus: http.StatusOK},
	} {
		t.Run(tc.name, func(t *testing.T) {
			prefix := model.NewId()
			previewDir, thumbnailDir := prefix, prefix
			if tc.failPreview {
				previewDir = filepath.Join(prefix, "blocked")
			} else {
				thumbnailDir = filepath.Join(prefix, "blocked")
			}

			info, err := th.Store.FileInfo().Save(th.Context, &model.FileInfo{
				CreatorId:       th.BasicUser.Id,
				ChannelId:       th.BasicChannel.Id,
				Name:            "test.png",
				Path:            filepath.Join(prefix, "test.png"),
				MimeType:        "image/png",
				Size:            int64(len(original)),
				PreviewPath:     filepath.Join(previewDir, "test_preview.png"),
				ThumbnailPath:   filepath.Join(thumbnailDir, "test_thumb.png"),
				HasPreviewImage: true,
				MiniPreview:     &[]byte{},
			})
			require.NoError(t, err)
			_, appErr := th.App.WriteFile(bytes.NewReader(original), info.Path)
			require.Nil(t, appErr)

			// A dangling parent symlink makes the derivative appear missing on
			// read and fails directory creation when regeneration tries to write.
			require.NoError(t, os.Symlink("missing", filepath.Join(*th.App.Config().FileSettings.Directory, prefix, "blocked")))

			data, _, err := th.Client.GetFile(ctx, info.Id)
			require.NoError(t, err)
			require.Equal(t, original, data)

			data, resp, err := th.Client.GetFilePreview(ctx, info.Id)
			require.NotNil(t, resp)
			require.Equal(t, tc.wantStatus, resp.StatusCode)
			if tc.failPreview {
				require.Error(t, err)
				thumbnail, readErr := th.App.ReadFile(info.ThumbnailPath)
				require.Nil(t, readErr)
				data = thumbnail
			} else {
				require.NoError(t, err)
			}
			_, _, err = image.Decode(bytes.NewReader(data))
			require.NoError(t, err)

			require.NoError(t, th.TestLogger.Flush())
			testlib.AssertLog(t, th.LogBuffer, mlog.LvlWarn.Name, "Failed to regenerate file images")
		})
	}
}

func TestHeadFileImageDoesNotRegenerate(t *testing.T) {
	mainHelper.Parallel(t)
	th := SetupConfig(t, func(cfg *model.Config) {
		cfg.FileSettings.DriverName = new(model.ImageDriverLocal)
	}).InitBasic(t)
	ctx := context.Background()
	original := fileBytes(t, "test.png")

	prefix := model.NewId()
	info, err := th.Store.FileInfo().Save(th.Context, &model.FileInfo{
		CreatorId:       th.BasicUser.Id,
		ChannelId:       th.BasicChannel.Id,
		Name:            "test.png",
		Path:            filepath.Join(prefix, "test.png"),
		MimeType:        "image/png",
		Size:            int64(len(original)),
		PreviewPath:     filepath.Join(prefix, "blocked", "test_preview.png"),
		ThumbnailPath:   filepath.Join(prefix, "blocked", "test_thumb.png"),
		HasPreviewImage: true,
		MiniPreview:     &[]byte{},
	})
	require.NoError(t, err)
	_, appErr := th.App.WriteFile(bytes.NewReader(original), info.Path)
	require.Nil(t, appErr)

	// A dangling parent symlink makes both images appear missing and makes every
	// regeneration attempt fail to write them.
	require.NoError(t, os.Symlink("missing", filepath.Join(*th.App.Config().FileSettings.Directory, prefix, "blocked")))

	regenerationAttempts := func() int {
		require.NoError(t, th.TestLogger.Flush())
		return strings.Count(th.LogBuffer.String(), "Failed to regenerate file images")
	}

	for _, endpoint := range []string{"preview", "thumbnail"} {
		t.Run(endpoint, func(t *testing.T) {
			route := "/files/" + info.Id + "/" + endpoint
			before := regenerationAttempts()

			resp, err := th.Client.DoAPIRequestWithHeaders(ctx, http.MethodGet, route, "", nil)
			require.Error(t, err)
			require.Equal(t, http.StatusNotFound, resp.StatusCode)
			require.Equal(t, before+1, regenerationAttempts())

			resp, err = th.Client.DoAPIRequestWithHeaders(ctx, http.MethodHead, route, "", nil)
			require.Error(t, err)
			require.Equal(t, http.StatusNotFound, resp.StatusCode)
			require.Equal(t, before+1, regenerationAttempts(), "a HEAD request must not start another regeneration")
		})
	}
}

func TestGetFilePreview(t *testing.T) {
	mainHelper.Parallel(t)
	th := Setup(t).InitBasic(t)
	client := th.Client
	channel := th.BasicChannel

	if *th.App.Config().FileSettings.DriverName == "" {
		t.Skip("skipping because no file driver is enabled")
	}

	sent, err := testutils.ReadTestFile("test.png")
	require.NoError(t, err)

	fileResp, _, err := client.UploadFile(context.Background(), sent, channel.Id, "test.png")
	require.NoError(t, err)
	fileId := fileResp.FileInfos[0].Id

	data, _, err := client.GetFilePreview(context.Background(), fileId)
	require.NoError(t, err)
	require.NotEqual(t, 0, len(data), "should not be empty")

	_, resp, err := client.GetFilePreview(context.Background(), "junk")
	require.Error(t, err)
	CheckBadRequestStatus(t, resp)

	_, resp, err = client.GetFilePreview(context.Background(), model.NewId())
	require.Error(t, err)
	CheckNotFoundStatus(t, resp)

	_, err = client.Logout(context.Background())
	require.NoError(t, err)
	_, resp, err = client.GetFilePreview(context.Background(), fileId)
	require.Error(t, err)
	CheckUnauthorizedStatus(t, resp)

	otherUser := th.CreateUser(t)
	_, _, err = client.Login(context.Background(), otherUser.Email, otherUser.Password)
	require.NoError(t, err)
	_, resp, err = client.GetFilePreview(context.Background(), fileId)
	require.Error(t, err)
	CheckForbiddenStatus(t, resp)

	_, err = client.Logout(context.Background())
	require.NoError(t, err)
	_, _, err = th.SystemAdminClient.GetFilePreview(context.Background(), fileId)
	require.NoError(t, err)
	CheckForbiddenStatus(t, resp)
}

func TestGetFileInfo(t *testing.T) {
	mainHelper.Parallel(t)
	th := Setup(t).InitBasic(t)
	client := th.Client
	user := th.BasicUser
	channel := th.BasicChannel

	if *th.App.Config().FileSettings.DriverName == "" {
		t.Skip("skipping because no file driver is enabled")
	}

	sent, err := testutils.ReadTestFile("test.png")
	require.NoError(t, err)

	fileResp, _, err := client.UploadFile(context.Background(), sent, channel.Id, "test.png")
	require.NoError(t, err)
	fileId := fileResp.FileInfos[0].Id

	info, _, err := client.GetFileInfo(context.Background(), fileId)
	require.NoError(t, err)

	require.Equal(t, fileId, info.Id, "got incorrect file")
	require.Equal(t, user.Id, info.CreatorId, "file should be assigned to user")
	require.Equal(t, "", info.PostId, "file shouldn't have a post")
	require.Equal(t, "", info.Path, "file path shouldn't have been returned to client")
	require.Equal(t, "", info.ThumbnailPath, "file thumbnail path shouldn't have been returned to client")
	require.Equal(t, "", info.PreviewPath, "file preview path shouldn't have been returned to client")
	require.Equal(t, "image/png", info.MimeType, "mime type should've been image/png")

	_, resp, err := client.GetFileInfo(context.Background(), "junk")
	require.Error(t, err)
	CheckBadRequestStatus(t, resp)

	_, resp, err = client.GetFileInfo(context.Background(), model.NewId())
	require.Error(t, err)
	CheckNotFoundStatus(t, resp)

	_, err = client.Logout(context.Background())
	require.NoError(t, err)
	_, resp, err = client.GetFileInfo(context.Background(), fileId)
	require.Error(t, err)
	CheckUnauthorizedStatus(t, resp)

	otherUser := th.CreateUser(t)
	_, _, err = client.Login(context.Background(), otherUser.Email, otherUser.Password)
	require.NoError(t, err)
	_, resp, err = client.GetFileInfo(context.Background(), fileId)
	require.Error(t, err)
	CheckForbiddenStatus(t, resp)

	_, err = client.Logout(context.Background())
	require.NoError(t, err)
	_, _, err = th.SystemAdminClient.GetFileInfo(context.Background(), fileId)
	require.NoError(t, err)
	CheckForbiddenStatus(t, resp)
}

func TestGetPublicFile(t *testing.T) {
	mainHelper.Parallel(t)
	th := Setup(t).InitBasic(t)
	client := th.Client
	channel := th.BasicChannel

	th.App.UpdateConfig(func(cfg *model.Config) { *cfg.FileSettings.EnablePublicLink = true })
	th.App.UpdateConfig(func(cfg *model.Config) { *cfg.FileSettings.PublicLinkSalt = model.NewRandomString(32) })

	data, err := testutils.ReadTestFile("test.png")
	require.NoError(t, err)

	fileResp, _, err := client.UploadFile(context.Background(), data, channel.Id, "test.png")
	require.NoError(t, err)

	fileId := fileResp.FileInfos[0].Id

	// Hacky way to assign file to a post (usually would be done by CreatePost call)
	err = th.App.Srv().Store().FileInfo().AttachToPost(th.Context, fileId, th.BasicPost.Id, th.BasicPost.ChannelId, th.BasicUser.Id)
	require.NoError(t, err)

	info, err := th.App.Srv().Store().FileInfo().Get(fileId)
	require.NoError(t, err)
	link := th.App.GeneratePublicLink(client.URL, info)

	resp, err := http.Get(link)
	require.NoError(t, err)
	require.Equal(t, http.StatusOK, resp.StatusCode, "failed to get image with public link")

	resp, err = http.Head(link)
	require.NoError(t, err)
	require.Equal(t, http.StatusOK, resp.StatusCode, "failed to respond to HEAD request")

	resp, err = http.Get(link[:strings.LastIndex(link, "?")])
	require.NoError(t, err)
	require.Equal(t, http.StatusBadRequest, resp.StatusCode, "should've failed to get image with public link without hash", resp.Status)

	th.App.UpdateConfig(func(cfg *model.Config) { *cfg.FileSettings.EnablePublicLink = false })

	resp, err = http.Get(link)
	require.NoError(t, err)
	require.Equal(t, http.StatusForbidden, resp.StatusCode, "should've failed to get image with disabled public link")

	// test after the salt has changed
	th.App.UpdateConfig(func(cfg *model.Config) { *cfg.FileSettings.EnablePublicLink = true })
	th.App.UpdateConfig(func(cfg *model.Config) { *cfg.FileSettings.PublicLinkSalt = model.NewRandomString(32) })

	resp, err = http.Get(link)
	require.NoError(t, err)
	require.Equal(t, http.StatusBadRequest, resp.StatusCode, "should've failed to get image with public link after salt changed")

	resp, err = http.Get(link)
	require.NoError(t, err)
	require.Equal(t, http.StatusBadRequest, resp.StatusCode, "should've failed to get image with public link after salt changed")

	err = th.cleanupTestFile(info)
	require.NoError(t, err)
	link = th.App.GeneratePublicLink(client.URL, info)
	resp, err = http.Get(link)
	require.NoError(t, err)
	require.Equal(t, http.StatusNotFound, resp.StatusCode, "should've failed to get file after it is deleted")
}

func TestSearchFilesInTeam(t *testing.T) {
	mainHelper.Parallel(t)
	th := Setup(t).InitBasic(t)
	data, err := testutils.ReadTestFile("test.png")
	require.NoError(t, err)

	th.LoginBasic(t)
	client := th.Client

	filename := "search for fileInfo1"
	fileInfo1, appErr := th.App.UploadFile(th.Context, data, th.BasicChannel.Id, filename)
	require.Nil(t, appErr)
	err = th.App.Srv().Store().FileInfo().AttachToPost(th.Context, fileInfo1.Id, th.BasicPost.Id, th.BasicPost.ChannelId, th.BasicUser.Id)
	require.NoError(t, err)

	filename = "search for fileInfo2"
	fileInfo2, appErr := th.App.UploadFile(th.Context, data, th.BasicChannel.Id, filename)
	require.Nil(t, appErr)
	err = th.App.Srv().Store().FileInfo().AttachToPost(th.Context, fileInfo2.Id, th.BasicPost.Id, th.BasicPost.ChannelId, th.BasicUser.Id)
	require.NoError(t, err)

	filename = "tagged search for fileInfo3"
	fileInfo3, appErr := th.App.UploadFile(th.Context, data, th.BasicChannel.Id, filename)
	require.Nil(t, appErr)
	err = th.App.Srv().Store().FileInfo().AttachToPost(th.Context, fileInfo3.Id, th.BasicPost.Id, th.BasicPost.ChannelId, th.BasicUser.Id)
	require.NoError(t, err)

	filename = "tagged for fileInfo4"
	fileInfo4, appErr := th.App.UploadFile(th.Context, data, th.BasicChannel.Id, filename)
	require.Nil(t, appErr)
	err = th.App.Srv().Store().FileInfo().AttachToPost(th.Context, fileInfo4.Id, th.BasicPost.Id, th.BasicPost.ChannelId, th.BasicUser.Id)
	require.NoError(t, err)

	archivedChannel := th.CreatePublicChannel(t)
	fileInfo5, appErr := th.App.UploadFile(th.Context, data, archivedChannel.Id, "tagged for fileInfo3")
	require.Nil(t, appErr)
	post := &model.Post{ChannelId: archivedChannel.Id, Message: model.NewId() + "a"}
	rpost, _, err := client.CreatePost(context.Background(), post)
	require.NoError(t, err)
	err = th.App.Srv().Store().FileInfo().AttachToPost(th.Context, fileInfo5.Id, rpost.Id, rpost.ChannelId, th.BasicUser.Id)
	require.NoError(t, err)
	_, err = th.Client.DeleteChannel(context.Background(), archivedChannel.Id)
	require.NoError(t, err)

	terms := "search"
	isOrSearch := false
	timezoneOffset := 5
	searchParams := model.SearchParameter{
		Terms:          &terms,
		IsOrSearch:     &isOrSearch,
		TimeZoneOffset: &timezoneOffset,
	}
	fileInfos, _, err := client.SearchFilesWithParams(context.Background(), th.BasicTeam.Id, &searchParams)
	require.NoError(t, err)
	require.Len(t, fileInfos.Order, 3, "wrong search")

	terms = "search"
	page := 0
	perPage := 2
	searchParams = model.SearchParameter{
		Terms:          &terms,
		IsOrSearch:     &isOrSearch,
		TimeZoneOffset: &timezoneOffset,
		Page:           &page,
		PerPage:        &perPage,
	}
	fileInfos2, _, err := client.SearchFilesWithParams(context.Background(), th.BasicTeam.Id, &searchParams)
	require.NoError(t, err)
	// We don't support paging for DB search yet, modify this when we do.
	require.Len(t, fileInfos2.Order, 3, "Wrong number of fileInfos")
	assert.Equal(t, fileInfos.Order[0], fileInfos2.Order[0])
	assert.Equal(t, fileInfos.Order[1], fileInfos2.Order[1])

	page = 1
	searchParams = model.SearchParameter{
		Terms:          &terms,
		IsOrSearch:     &isOrSearch,
		TimeZoneOffset: &timezoneOffset,
		Page:           &page,
		PerPage:        &perPage,
	}
	fileInfos2, _, err = client.SearchFilesWithParams(context.Background(), th.BasicTeam.Id, &searchParams)
	require.NoError(t, err)
	// We don't support paging for DB search yet, modify this when we do.
	require.Empty(t, fileInfos2.Order, "Wrong number of fileInfos")

	fileInfos, _, err = client.SearchFiles(context.Background(), th.BasicTeam.Id, "search", false)
	require.NoError(t, err)
	require.Len(t, fileInfos.Order, 3, "wrong search")

	fileInfos, _, err = client.SearchFiles(context.Background(), th.BasicTeam.Id, "fileInfo2", false)
	require.NoError(t, err)
	require.Len(t, fileInfos.Order, 1, "wrong number of fileInfos")
	require.Equal(t, fileInfo2.Id, fileInfos.Order[0], "wrong search")

	terms = "tagged"
	includeDeletedChannels := true
	searchParams = model.SearchParameter{
		Terms:                  &terms,
		IsOrSearch:             &isOrSearch,
		TimeZoneOffset:         &timezoneOffset,
		IncludeDeletedChannels: &includeDeletedChannels,
	}
	fileInfos, _, err = client.SearchFilesWithParams(context.Background(), th.BasicTeam.Id, &searchParams)
	require.NoError(t, err)
	require.Len(t, fileInfos.Order, 3, "wrong search")

	// Archived channels are always included now, so this should return the same result
	fileInfos, _, err = client.SearchFilesWithParams(context.Background(), th.BasicTeam.Id, &searchParams)
	require.NoError(t, err)
	require.Len(t, fileInfos.Order, 3, "wrong search")

	fileInfos, _, _ = client.SearchFiles(context.Background(), th.BasicTeam.Id, "*", false)
	require.Empty(t, fileInfos.Order, "searching for just * shouldn't return any results")

	fileInfos, _, err = client.SearchFiles(context.Background(), th.BasicTeam.Id, "fileInfo1 fileInfo2", true)
	require.NoError(t, err)
	require.Len(t, fileInfos.Order, 2, "wrong search results")

	_, resp, err := client.SearchFiles(context.Background(), "junk", "#sgtitlereview", false)
	require.Error(t, err)
	CheckBadRequestStatus(t, resp)

	_, resp, err = client.SearchFiles(context.Background(), model.NewId(), "#sgtitlereview", false)
	require.Error(t, err)
	CheckForbiddenStatus(t, resp)

	_, resp, err = client.SearchFiles(context.Background(), th.BasicTeam.Id, "", false)
	require.Error(t, err)
	CheckBadRequestStatus(t, resp)

	_, err = client.Logout(context.Background())
	require.NoError(t, err)
	_, resp, err = client.SearchFiles(context.Background(), th.BasicTeam.Id, "#sgtitlereview", false)
	require.Error(t, err)
	CheckUnauthorizedStatus(t, resp)
}

func TestSearchFilesAcrossTeams(t *testing.T) {
	mainHelper.Parallel(t)
	th := Setup(t).InitBasic(t)
	data, err := testutils.ReadTestFile("test.png")
	require.NoError(t, err)

	th.LoginBasic(t)
	client := th.Client

	var teams [2]*model.Team
	var channels [2]*model.Channel
	for i := range 2 {
		teams[i] = th.CreateTeam(t)
		channels[i] = th.CreateChannelWithClientAndTeam(t, th.Client, model.ChannelTypeOpen, teams[i].Id)

		th.LinkUserToTeam(t, th.BasicUser, teams[i])
		th.AddUserToChannel(t, th.BasicUser, channels[i])

		filename := "search for fileInfo"
		fileInfo, appErr := th.App.UploadFile(th.Context, data, th.BasicChannel.Id, filename)
		require.Nil(t, appErr)

		th.CreatePostInChannelWithFiles(t, channels[i], fileInfo)
	}

	terms := "search"

	// BasicUser should have access to all the files
	fileInfos, _, err := client.SearchFilesAcrossTeams(context.Background(), terms, false)
	require.NoError(t, err)
	require.Len(t, fileInfos.Order, 2, "wrong search")

	// a new user that only belongs to the first team should only get one result
	newUser := th.CreateUser(t)
	th.LinkUserToTeam(t, newUser, teams[0])
	th.AddUserToChannel(t, newUser, channels[0])
	th.UnlinkUserFromTeam(t, th.BasicUser, teams[1])

	_, err = th.Client.Logout(context.Background())
	require.NoError(t, err)
	_, _, err = th.Client.Login(context.Background(), newUser.Email, newUser.Password)
	require.NoError(t, err)

	fileInfos, _, err = client.SearchFilesAcrossTeams(context.Background(), terms, false)
	require.NoError(t, err)
	require.Len(t, fileInfos.Order, 1, "wrong search")
	require.Equal(t, fileInfos.FileInfos[fileInfos.Order[0]].ChannelId, channels[0].Id, "wrong search")
}

// TestHeadRequestsFileEndpoints tests that HEAD requests work correctly for file endpoints
func TestHeadRequestsFileEndpoints(t *testing.T) {
	mainHelper.Parallel(t)
	th := Setup(t).InitBasic(t)
	client := th.Client

	// Upload a test file
	sent, err := testutils.ReadTestFile("test.png")
	require.NoError(t, err)

	fileResp, _, err := client.UploadFile(context.Background(), sent, th.BasicChannel.Id, "test.png")
	require.NoError(t, err)
	fileId := fileResp.FileInfos[0].Id

	// Helper function to make HEAD requests
	makeHeadRequest := func(url string) (*http.Response, error) {
		req, err := http.NewRequest("HEAD", url, nil)
		require.NoError(t, err)

		req.Header.Set(model.HeaderAuth, client.AuthType+" "+client.AuthToken)

		return client.HTTPClient.Do(req)
	}

	t.Run("HEAD request to file endpoint returns 200 OK", func(t *testing.T) {
		url := fmt.Sprintf("%s/files/%s", client.APIURL, fileId)
		resp, err := makeHeadRequest(url)
		require.NoError(t, err)
		defer resp.Body.Close()

		require.Equal(t, http.StatusOK, resp.StatusCode)
		require.NotEmpty(t, resp.Header.Get("Content-Type"))
	})

	t.Run("HEAD request to thumbnail endpoint returns 200 OK", func(t *testing.T) {
		url := fmt.Sprintf("%s/files/%s/thumbnail", client.APIURL, fileId)
		resp, err := makeHeadRequest(url)
		require.NoError(t, err)
		defer resp.Body.Close()

		require.Equal(t, http.StatusOK, resp.StatusCode)
	})

	t.Run("HEAD request to preview endpoint returns 200 OK", func(t *testing.T) {
		url := fmt.Sprintf("%s/files/%s/preview", client.APIURL, fileId)
		resp, err := makeHeadRequest(url)
		require.NoError(t, err)
		defer resp.Body.Close()

		require.Equal(t, http.StatusOK, resp.StatusCode)
	})

	t.Run("HEAD request returns no body", func(t *testing.T) {
		url := fmt.Sprintf("%s/files/%s", client.APIURL, fileId)
		resp, err := makeHeadRequest(url)
		require.NoError(t, err)
		defer resp.Body.Close()

		body, err := io.ReadAll(resp.Body)
		require.NoError(t, err)
		require.Empty(t, body, "HEAD response should not contain a body")
	})

	t.Run("HEAD request requires authentication", func(t *testing.T) {
		url := fmt.Sprintf("%s/files/%s", client.APIURL, fileId)
		req, err := http.NewRequest("HEAD", url, nil)
		require.NoError(t, err)

		// Don't set auth header
		resp, err := client.HTTPClient.Do(req)
		require.NoError(t, err)
		defer resp.Body.Close()

		require.Equal(t, http.StatusUnauthorized, resp.StatusCode)
	})

	t.Run("HEAD request with invalid file ID returns 400", func(t *testing.T) {
		// Use an ID that matches the route pattern [A-Za-z0-9]+ but is invalid (not 26 characters)
		url := fmt.Sprintf("%s/files/%s", client.APIURL, "invalidid")
		resp, err := makeHeadRequest(url)
		require.NoError(t, err)
		defer resp.Body.Close()

		require.Equal(t, http.StatusBadRequest, resp.StatusCode)
	})

	t.Run("HEAD request for non-existent file returns 404", func(t *testing.T) {
		url := fmt.Sprintf("%s/files/%s", client.APIURL, model.NewId())
		resp, err := makeHeadRequest(url)
		require.NoError(t, err)
		defer resp.Body.Close()

		require.Equal(t, http.StatusNotFound, resp.StatusCode)
	})
}

const uploadFileAttachmentDeniedErrorID = "api.file.upload_file.abac_denied.app_error"

// setupUploadFileAttachmentABAC returns a test helper with permission policies
// enabled, for tests that install mockUploadFileAttachmentPolicy.
func setupUploadFileAttachmentABAC(t *testing.T) *TestHelper {
	t.Helper()

	th := SetupConfig(t, func(cfg *model.Config) {
		cfg.FeatureFlags.PermissionPolicies = true
		cfg.AccessControlSettings.EnableAttributeBasedAccessControl = model.NewPointer(true)
	}).InitBasic(t)

	if *th.App.Config().FileSettings.DriverName == "" {
		t.Skip("skipping because no file driver is enabled")
	}

	return th
}

// mockUploadFileAttachmentPolicy swaps in an access control service that denies
// the upload_file_attachment action in deniedChannelIDs and allows every other
// evaluation, so unrelated policy checks never get in the way.
func mockUploadFileAttachmentPolicy(t *testing.T, th *TestHelper, deniedChannelIDs ...string) *mocks.AccessControlServiceInterface {
	t.Helper()

	mockACS := &mocks.AccessControlServiceInterface{}
	original := th.App.Srv().Channels().AccessControl
	th.App.Srv().Channels().AccessControl = mockACS
	t.Cleanup(func() { th.App.Srv().Channels().AccessControl = original })

	mockACS.On("AccessEvaluation", mock.Anything, mock.MatchedBy(func(req model.AccessRequest) bool {
		return req.Action == model.AccessControlPolicyActionUploadFileAttachment && slices.Contains(deniedChannelIDs, req.Resource.ID)
	})).Return(model.AccessDecision{Decision: false}, (*model.AppError)(nil))
	mockACS.On("AccessEvaluation", mock.Anything, mock.Anything).
		Return(model.AccessDecision{Decision: true}, (*model.AppError)(nil)).Maybe()

	// Channel teardown and policy reads touch the service without being part of the
	// behaviour under test.
	mockACS.On("GetPolicy", mock.Anything, mock.AnythingOfType("string")).
		Return(nil, (*model.AppError)(nil)).Maybe()
	mockACS.On("DeletePolicy", mock.Anything, mock.AnythingOfType("string")).
		Return((*model.AppError)(nil)).Maybe()

	return mockACS
}

// uploadUnattachedFile uploads a file to channelID as th.BasicUser and returns
// its ID, still unattached to any post.
func uploadUnattachedFile(t *testing.T, th *TestHelper, channelID string) string {
	t.Helper()

	data, err := testutils.ReadTestFile("test.png")
	require.NoError(t, err)

	fileResp, _, err := th.Client.UploadFile(context.Background(), data, channelID, "test.png")
	require.NoError(t, err)
	require.Len(t, fileResp.FileInfos, 1)

	return fileResp.FileInfos[0].Id
}

// disableABACForTest turns attribute-based access control off for the rest of
// the test, so permission policies are never consulted.
func disableABACForTest(t *testing.T, th *TestHelper) {
	t.Helper()

	th.App.UpdateConfig(func(cfg *model.Config) {
		cfg.AccessControlSettings.EnableAttributeBasedAccessControl = model.NewPointer(false)
	})
	t.Cleanup(func() {
		th.App.UpdateConfig(func(cfg *model.Config) {
			cfg.AccessControlSettings.EnableAttributeBasedAccessControl = model.NewPointer(true)
		})
	})
}

func TestUploadFileABACEnforcement(t *testing.T) {
	th := setupUploadFileAttachmentABAC(t)

	sent, err := testutils.ReadTestFile("test.png")
	require.NoError(t, err)

	// UploadFileAsRequestBody drives uploadFileSimple, UploadFile drives uploadFileMultipart.
	t.Run("simple upload is rejected when the policy denies the upload action", func(t *testing.T) {
		mockUploadFileAttachmentPolicy(t, th, th.BasicChannel.Id)

		_, resp, err := th.Client.UploadFileAsRequestBody(context.Background(), sent, th.BasicChannel.Id, "test.png")
		require.Error(t, err)
		CheckForbiddenStatus(t, resp)
		CheckErrorID(t, err, uploadFileAttachmentDeniedErrorID)
	})

	t.Run("multipart upload is rejected when the policy denies the upload action", func(t *testing.T) {
		mockUploadFileAttachmentPolicy(t, th, th.BasicChannel.Id)

		_, resp, err := th.Client.UploadFile(context.Background(), sent, th.BasicChannel.Id, "test.png")
		require.Error(t, err)
		CheckForbiddenStatus(t, resp)
		CheckErrorID(t, err, uploadFileAttachmentDeniedErrorID)
	})

	t.Run("upload is accepted when the policy allows the upload action", func(t *testing.T) {
		mockUploadFileAttachmentPolicy(t, th)

		fileResp, _, err := th.Client.UploadFile(context.Background(), sent, th.BasicChannel.Id, "test.png")
		require.NoError(t, err)
		require.Len(t, fileResp.FileInfos, 1)
	})

	t.Run("upload is unaffected when ABAC is disabled", func(t *testing.T) {
		mockUploadFileAttachmentPolicy(t, th, th.BasicChannel.Id)
		disableABACForTest(t, th)

		fileResp, _, err := th.Client.UploadFile(context.Background(), sent, th.BasicChannel.Id, "test.png")
		require.NoError(t, err)
		require.Len(t, fileResp.FileInfos, 1)
	})
}

func TestRegenerateFileImages(t *testing.T) {
	mainHelper.Parallel(t)

	backends := []struct {
		name      string
		configure func(cfg *model.Config)
	}{
		{name: "local storage", configure: func(cfg *model.Config) {
			cfg.FileSettings.DriverName = new(model.ImageDriverLocal)
		}},
		{name: "S3 storage", configure: func(cfg *model.Config) {
			s3Host := cmp.Or(os.Getenv("CI_MINIO_HOST"), "localhost")
			s3Port := cmp.Or(os.Getenv("CI_MINIO_PORT"), "9000")
			cfg.FileSettings.DriverName = new(model.ImageDriverS3)
			cfg.FileSettings.AmazonS3Endpoint = new(s3Host + ":" + s3Port)
			cfg.FileSettings.AmazonS3Bucket = new(model.MinioBucket)
			cfg.FileSettings.AmazonS3PathPrefix = new(model.NewId())
			cfg.FileSettings.AmazonS3Region = new("")
			cfg.FileSettings.AmazonS3AccessKeyId = new(model.MinioAccessKey)
			cfg.FileSettings.AmazonS3SecretAccessKey = new(model.MinioSecretKey)
			cfg.FileSettings.AmazonS3SSL = new(false)
		}},
	}

	for _, backend := range backends {
		t.Run(backend.name, func(t *testing.T) {
			th := SetupConfig(t, backend.configure).InitBasic(t)
			ctx := context.Background()

			// uploadImage uploads a PNG and then deletes its preview and
			// thumbnail from the file store, as happened in the bug report.
			uploadImage := func(t *testing.T) *model.FileInfo {
				t.Helper()
				uploaded, _, err := th.Client.UploadFile(ctx, fileBytes(t, "test.png"), th.BasicChannel.Id, "test.png")
				require.NoError(t, err)
				require.Len(t, uploaded.FileInfos, 1)
				info, err := th.App.Srv().Store().FileInfo().GetFromMaster(uploaded.FileInfos[0].Id)
				require.NoError(t, err)
				require.NotEmpty(t, info.PreviewPath)
				require.NotEmpty(t, info.ThumbnailPath)
				require.Nil(t, th.App.RemoveFile(info.PreviewPath))
				require.Nil(t, th.App.RemoveFile(info.ThumbnailPath))
				return info
			}

			requireExists := func(t *testing.T, path string) {
				t.Helper()
				exists, appErr := th.App.FileExists(path)
				require.Nil(t, appErr)
				require.True(t, exists, "expected %s to exist", path)
			}

			t.Run("forbidden for a user who cannot manage the system", func(t *testing.T) {
				info := uploadImage(t)

				_, resp, err := th.Client.RegenerateFileImages(ctx, []string{info.Id})
				require.Error(t, err)
				CheckForbiddenStatus(t, resp)
			})

			th.TestForSystemAdminAndLocal(t, func(t *testing.T, client *model.Client4) {
				t.Run("rejects an invalid list", func(t *testing.T) {
					tooMany := make([]string, model.MaxRegenerateFileImagesIds+1)
					for i := range tooMany {
						tooMany[i] = model.NewId()
					}
					for _, ids := range [][]string{{}, {"not-a-valid-id"}, tooMany} {
						_, resp, err := client.RegenerateFileImages(ctx, ids)
						require.Error(t, err)
						CheckBadRequestStatus(t, resp)
					}
				})

				t.Run("regenerates missing images once and reports unknown ids", func(t *testing.T) {
					info := uploadImage(t)
					unknown := model.NewId()

					results, resp, err := client.RegenerateFileImages(ctx, []string{info.Id, unknown, info.Id})
					require.NoError(t, err)
					CheckOKStatus(t, resp)

					require.Equal(t, []*model.RegenerateFileImagesResult{
						{FileId: info.Id, Status: model.RegenerateFileImagesStatusOK},
						{FileId: unknown, Status: model.RegenerateFileImagesStatusNotFound},
					}, results)
					requireExists(t, info.PreviewPath)
					requireExists(t, info.ThumbnailPath)
				})

				t.Run("disables the images of a file whose original is missing", func(t *testing.T) {
					info := uploadImage(t)
					require.Nil(t, th.App.RemoveFile(info.Path))

					results, _, err := client.RegenerateFileImages(ctx, []string{info.Id})
					require.NoError(t, err)
					require.Len(t, results, 1)
					assert.Equal(t, model.RegenerateFileImagesStatusDisabled, results[0].Status)

					updated, err := th.App.Srv().Store().FileInfo().GetFromMaster(info.Id)
					require.NoError(t, err)
					assert.False(t, updated.HasPreviewImage)
					assert.Empty(t, updated.PreviewPath)
					assert.Empty(t, updated.ThumbnailPath)
				})
			})
		})
	}
}
