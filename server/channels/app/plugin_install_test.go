// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

package app

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/mattermost/mattermost/server/public/model"
	"github.com/mattermost/mattermost/server/v8/channels/utils/fileutils"
)

type nilReadSeeker struct{}

func (r *nilReadSeeker) Read(p []byte) (int, error) {
	return 0, io.EOF
}

func (r *nilReadSeeker) Seek(offset int64, whence int) (int64, error) {
	return 0, nil
}

type testFile struct {
	Name, Body string
}

func makeInMemoryGzipTarFile(t *testing.T, files []testFile) *bytes.Reader {
	var buf bytes.Buffer
	gzWriter := gzip.NewWriter(&buf)

	tgz := tar.NewWriter(gzWriter)

	for _, file := range files {
		hdr := &tar.Header{
			Name: file.Name,
			Mode: 0600,
			Size: int64(len(file.Body)),
		}
		err := tgz.WriteHeader(hdr)
		require.NoError(t, err, "failed to write %s to in-memory tar file", file.Name)
		_, err = tgz.Write([]byte(file.Body))
		require.NoError(t, err, "failed to write body of %s to in-memory tar file", file.Name)
	}
	err := tgz.Close()
	require.NoError(t, err, "failed to close in-memory tar file")

	err = gzWriter.Close()
	require.NoError(t, err, "failed to close in-memory tar.gz file")

	return bytes.NewReader(buf.Bytes())
}

func TestInstallPluginLocally(t *testing.T) {
	mainHelper.Parallel(t)
	t.Run("invalid tar", func(t *testing.T) {
		th := Setup(t)

		actualManifest, appErr := th.App.ch.installPluginLocally(&nilReadSeeker{}, installPluginLocallyOnlyIfNew)
		require.NotNil(t, appErr)
		assert.Equal(t, "app.plugin.extract.app_error", appErr.Id, appErr.Error())
		require.Nil(t, actualManifest)
	})

	t.Run("too many files", func(t *testing.T) {
		th := Setup(t)

		manifestJSON, err := json.Marshal(&model.Manifest{Id: "toomanyfiles", Version: "1.0.0"})
		require.NoError(t, err)
		files := []testFile{{"plugin.json", string(manifestJSON)}}
		for i := range maxPluginBundleFiles {
			files = append(files, testFile{fmt.Sprintf("assets/%d.txt", i), ""})
		}

		actualManifest, appErr := th.App.ch.installPluginLocally(makeInMemoryGzipTarFile(t, files), installPluginLocallyOnlyIfNew)
		require.NotNil(t, appErr)
		assert.Equal(t, "app.plugin.extract.too_large.app_error", appErr.Id, appErr.Error())
		assert.Equal(t, http.StatusRequestEntityTooLarge, appErr.StatusCode)
		require.Nil(t, actualManifest)

		bundles, err := th.App.GetPluginsEnvironment().Available()
		require.NoError(t, err)
		for _, bundle := range bundles {
			require.NotEqual(t, "toomanyfiles", bundle.Manifest.Id)
		}
	})

	t.Run("extracted size limit", func(t *testing.T) {
		th := Setup(t)

		manifestJSON, err := json.Marshal(&model.Manifest{Id: "toolarge", Version: "1.0.0"})
		require.NoError(t, err)
		limit := maxPluginBundleExtractedSize(th.App.Config())

		// Only the header of the big file is written, so a bundle within the limit fails
		// later on the missing data rather than allocating gigabytes.
		installWithTotalSize := func(t *testing.T, total int64) *model.AppError {
			var buf bytes.Buffer
			gzWriter := gzip.NewWriter(&buf)
			tarWriter := tar.NewWriter(gzWriter)
			require.NoError(t, tarWriter.WriteHeader(&tar.Header{Name: "plugin.json", Mode: 0600, Size: int64(len(manifestJSON))}))
			_, err := tarWriter.Write(manifestJSON)
			require.NoError(t, err)
			require.NoError(t, tarWriter.WriteHeader(&tar.Header{Name: "big.bin", Mode: 0600, Size: total - int64(len(manifestJSON))}))
			require.NoError(t, gzWriter.Close())

			actualManifest, appErr := th.App.ch.installPluginLocally(bytes.NewReader(buf.Bytes()), installPluginLocallyOnlyIfNew)
			require.NotNil(t, appErr)
			require.Nil(t, actualManifest)
			return appErr
		}

		t.Run("over the limit", func(t *testing.T) {
			appErr := installWithTotalSize(t, limit+1)
			assert.Equal(t, "app.plugin.extract.too_large.app_error", appErr.Id, appErr.Error())
			assert.Equal(t, http.StatusRequestEntityTooLarge, appErr.StatusCode)
		})

		t.Run("at the limit", func(t *testing.T) {
			appErr := installWithTotalSize(t, limit)
			assert.Equal(t, "app.plugin.extract.app_error", appErr.Id, appErr.Error())
		})
	})

	t.Run("missing manifest", func(t *testing.T) {
		th := Setup(t)

		reader := makeInMemoryGzipTarFile(t, []testFile{
			{"test", "test file"},
		})

		actualManifest, appErr := th.App.ch.installPluginLocally(reader, installPluginLocallyOnlyIfNew)
		require.NotNil(t, appErr)
		assert.Equal(t, "app.plugin.manifest.app_error", appErr.Id, appErr.Error())
		require.Nil(t, actualManifest)
	})

	installPlugin := func(t *testing.T, th *TestHelper, id, version string, installationStrategy pluginInstallationStrategy) (*model.Manifest, *model.AppError) {
		t.Helper()

		manifest := &model.Manifest{
			Id:      id,
			Version: version,
		}
		manifestJSON, jsonErr := json.Marshal(manifest)
		require.NoError(t, jsonErr)
		reader := makeInMemoryGzipTarFile(t, []testFile{
			{"plugin.json", string(manifestJSON)},
		})

		actualManifest, appError := th.App.ch.installPluginLocally(reader, installationStrategy)
		if actualManifest != nil {
			require.Equal(t, manifest, actualManifest)
		}

		return actualManifest, appError
	}

	t.Run("invalid plugin id", func(t *testing.T) {
		th := Setup(t)

		actualManifest, appErr := installPlugin(t, th, "invalid#plugin#id", "version", installPluginLocallyOnlyIfNew)
		require.NotNil(t, appErr)
		assert.Equal(t, "app.plugin.invalid_id.app_error", appErr.Id, appErr.Error())
		require.Nil(t, actualManifest)
	})

	t.Run("reserved plugin id", func(t *testing.T) {
		th := Setup(t)
		manifest, appErr := installPlugin(t, th, "Com.Mattermost.Server", "1.0.0", installPluginLocallyAlways)
		require.NotNil(t, appErr)
		require.Equal(t, "app.plugin.reserved_id.app_error", appErr.Id)
		require.Nil(t, manifest)
		bundles, err := th.App.GetPluginsEnvironment().Available()
		require.NoError(t, err)
		for _, bundle := range bundles {
			require.NotEqual(t, model.CoreServerPluginID, bundle.Manifest.Id)
		}
	})

	// The following tests fail mysteriously on CI due to an unexpected bundle being present.
	// This exists to clean up manually until we figure out what test isn't cleaning up after
	// itself.
	cleanExistingBundles := func(t *testing.T, th *TestHelper) {
		pluginsEnvironment := th.App.GetPluginsEnvironment()
		require.NotNil(t, pluginsEnvironment)
		bundleInfos, err := pluginsEnvironment.Available()
		require.NoError(t, err)

		for _, bundleInfo := range bundleInfos {
			err := th.App.ch.removePluginLocally(bundleInfo.Manifest.Id)
			require.Nilf(t, err, "failed to remove existing plugin %s", bundleInfo.Manifest.Id)
		}
	}

	assertBundleInfoManifests := func(t *testing.T, th *TestHelper, manifests []*model.Manifest) {
		pluginsEnvironment := th.App.GetPluginsEnvironment()
		require.NotNil(t, pluginsEnvironment)
		bundleInfos, err := pluginsEnvironment.Available()
		require.NoError(t, err)

		actualManifests := make([]*model.Manifest, 0, len(bundleInfos))
		for _, bundleInfo := range bundleInfos {
			actualManifests = append(actualManifests, bundleInfo.Manifest)
		}

		require.ElementsMatch(t, manifests, actualManifests)
	}

	t.Run("no plugins already installed", func(t *testing.T) {
		th := Setup(t)

		cleanExistingBundles(t, th)

		manifest, appErr := installPlugin(t, th, "valid", "0.0.1", installPluginLocallyOnlyIfNew)
		require.Nil(t, appErr)
		require.NotNil(t, manifest)

		assertBundleInfoManifests(t, th, []*model.Manifest{manifest})
	})

	t.Run("different plugin already installed", func(t *testing.T) {
		th := Setup(t)

		cleanExistingBundles(t, th)

		otherManifest, appErr := installPlugin(t, th, "other", "0.0.1", installPluginLocallyOnlyIfNew)
		require.Nil(t, appErr)
		require.NotNil(t, otherManifest)

		manifest, appErr := installPlugin(t, th, "valid", "0.0.1", installPluginLocallyOnlyIfNew)
		require.Nil(t, appErr)
		require.NotNil(t, manifest)

		assertBundleInfoManifests(t, th, []*model.Manifest{otherManifest, manifest})
	})

	t.Run("same plugin already installed", func(t *testing.T) {
		t.Run("install only if new", func(t *testing.T) {
			th := Setup(t)

			cleanExistingBundles(t, th)

			existingManifest, appErr := installPlugin(t, th, "valid", "0.0.1", installPluginLocallyOnlyIfNew)
			require.Nil(t, appErr)
			require.NotNil(t, existingManifest)

			manifest, appErr := installPlugin(t, th, "valid", "0.0.1", installPluginLocallyOnlyIfNew)
			require.NotNil(t, appErr)
			require.Equal(t, "app.plugin.install_id.app_error", appErr.Id, appErr.Error())
			require.Nil(t, manifest)

			require.Equal(t, existingManifest.Id, appErr.Props[model.PluginInstallConflictPropPluginID])
			require.Equal(t, existingManifest.Version, appErr.Props[model.PluginInstallConflictPropExistingVersion])
			require.Equal(t, existingManifest.Version, appErr.Props[model.PluginInstallConflictPropUploadedVersion])
			require.Equal(t, model.PluginInstallConflictVersionDirectionSame, appErr.Props[model.PluginInstallConflictPropVersionDirection])

			assertBundleInfoManifests(t, th, []*model.Manifest{existingManifest})
		})

		t.Run("install only if new returns conflict version direction", func(t *testing.T) {
			for name, tc := range map[string]struct {
				existingVersion  string
				uploadedVersion  string
				versionDirection string
			}{
				"upgrade": {
					existingVersion:  "0.0.1",
					uploadedVersion:  "0.0.2",
					versionDirection: model.PluginInstallConflictVersionDirectionUpgrade,
				},
				"downgrade": {
					existingVersion:  "0.0.2",
					uploadedVersion:  "0.0.1",
					versionDirection: model.PluginInstallConflictVersionDirectionDowngrade,
				},
				"same": {
					existingVersion:  "0.0.1",
					uploadedVersion:  "0.0.1",
					versionDirection: model.PluginInstallConflictVersionDirectionSame,
				},
				"unknown": {
					existingVersion:  "0.0.1",
					uploadedVersion:  "not-semver",
					versionDirection: model.PluginInstallConflictVersionDirectionUnknown,
				},
			} {
				t.Run(name, func(t *testing.T) {
					th := Setup(t)

					cleanExistingBundles(t, th)

					existingManifest, appErr := installPlugin(t, th, "valid", tc.existingVersion, installPluginLocallyOnlyIfNew)
					require.Nil(t, appErr)
					require.NotNil(t, existingManifest)

					manifest, appErr := installPlugin(t, th, "valid", tc.uploadedVersion, installPluginLocallyOnlyIfNew)
					require.NotNil(t, appErr)
					require.Equal(t, "app.plugin.install_id.app_error", appErr.Id, appErr.Error())
					require.Nil(t, manifest)

					require.Equal(t, existingManifest.Id, appErr.Props[model.PluginInstallConflictPropPluginID])
					require.Equal(t, tc.existingVersion, appErr.Props[model.PluginInstallConflictPropExistingVersion])
					require.Equal(t, tc.uploadedVersion, appErr.Props[model.PluginInstallConflictPropUploadedVersion])
					require.Equal(t, tc.versionDirection, appErr.Props[model.PluginInstallConflictPropVersionDirection])

					assertBundleInfoManifests(t, th, []*model.Manifest{existingManifest})
				})
			}
		})

		t.Run("install if upgrade, but older", func(t *testing.T) {
			th := Setup(t)

			cleanExistingBundles(t, th)

			existingManifest, appErr := installPlugin(t, th, "valid", "0.0.2", installPluginLocallyOnlyIfNewOrUpgrade)
			require.Nil(t, appErr)
			require.NotNil(t, existingManifest)

			_, appErr = installPlugin(t, th, "valid", "0.0.1", installPluginLocallyOnlyIfNewOrUpgrade)
			require.NotNil(t, appErr)
			require.Equal(t, "app.plugin.skip_installation.app_error", appErr.Id)

			assertBundleInfoManifests(t, th, []*model.Manifest{existingManifest})
		})

		t.Run("install if upgrade, but same version", func(t *testing.T) {
			th := Setup(t)

			cleanExistingBundles(t, th)

			existingManifest, appErr := installPlugin(t, th, "valid", "0.0.2", installPluginLocallyOnlyIfNewOrUpgrade)
			require.Nil(t, appErr)
			require.NotNil(t, existingManifest)

			_, appErr = installPlugin(t, th, "valid", "0.0.2", installPluginLocallyOnlyIfNewOrUpgrade)
			require.NotNil(t, appErr)
			require.Equal(t, "app.plugin.skip_installation.app_error", appErr.Id)

			assertBundleInfoManifests(t, th, []*model.Manifest{existingManifest})
		})

		t.Run("install if upgrade, newer version", func(t *testing.T) {
			th := Setup(t)

			cleanExistingBundles(t, th)

			existingManifest, appErr := installPlugin(t, th, "valid", "0.0.2", installPluginLocallyOnlyIfNewOrUpgrade)
			require.Nil(t, appErr)
			require.NotNil(t, existingManifest)

			manifest, appErr := installPlugin(t, th, "valid", "0.0.3", installPluginLocallyOnlyIfNewOrUpgrade)
			require.Nil(t, appErr)
			require.NotNil(t, manifest)

			assertBundleInfoManifests(t, th, []*model.Manifest{manifest})
		})

		t.Run("install always, old version", func(t *testing.T) {
			th := Setup(t)

			cleanExistingBundles(t, th)

			existingManifest, appErr := installPlugin(t, th, "valid", "0.0.2", installPluginLocallyAlways)
			require.Nil(t, appErr)
			require.NotNil(t, existingManifest)

			manifest, appErr := installPlugin(t, th, "valid", "0.0.1", installPluginLocallyAlways)
			require.Nil(t, appErr)
			require.NotNil(t, manifest)

			assertBundleInfoManifests(t, th, []*model.Manifest{manifest})
		})
	})
}

func TestExtractPluginSizeLimit(t *testing.T) {
	mainHelper.Parallel(t)
	manifestJSON, err := json.Marshal(&model.Manifest{Id: "toolarge", Version: "1.0.0"})
	require.NoError(t, err)
	bundle := makeInMemoryGzipTarFile(t, []testFile{
		{"plugin.json", string(manifestJSON)},
		{"server/dist/plugin-linux-amd64", "binary"},
	})

	t.Run("over the limit", func(t *testing.T) {
		manifest, _, appErr := extractPlugin(bundle, t.TempDir(), int64(len(manifestJSON)))
		require.NotNil(t, appErr)
		assert.Equal(t, "app.plugin.extract.too_large.app_error", appErr.Id, appErr.Error())
		assert.Equal(t, http.StatusRequestEntityTooLarge, appErr.StatusCode)
		assert.Nil(t, manifest)
	})

	t.Run("at the limit", func(t *testing.T) {
		manifest, _, appErr := extractPlugin(bundle, t.TempDir(), int64(len(manifestJSON)+len("binary")))
		require.Nil(t, appErr)
		assert.Equal(t, "toolarge", manifest.Id)
	})
}

func TestMaxPluginBundleExtractedSize(t *testing.T) {
	const gib = 1024 * 1024 * 1024
	for name, tc := range map[string]struct {
		maxFileSize int64
		expected    int64
	}{
		"MaxFileSize below 1 GiB uses 4 GiB":        {maxFileSize: 100 * 1024 * 1024, expected: 4 * gib},
		"MaxFileSize above 1 GiB uses 4 times that": {maxFileSize: 3 * gib, expected: 12 * gib},
	} {
		t.Run(name, func(t *testing.T) {
			cfg := &model.Config{FileSettings: model.FileSettings{MaxFileSize: model.NewPointer(tc.maxFileSize)}}
			assert.Equal(t, tc.expected, maxPluginBundleExtractedSize(cfg))
		})
	}
}

func TestInstallPluginAlreadyActive(t *testing.T) {
	mainHelper.Parallel(t)
	th := Setup(t)

	path, _ := fileutils.FindDir("tests")
	reader, err := os.Open(filepath.Join(path, "testplugin.tar.gz"))
	require.NoError(t, err)

	actualManifest, appError := th.App.InstallPlugin(reader, true)
	require.NotNil(t, actualManifest)
	require.Nil(t, appError)
	appError = th.App.EnablePlugin(actualManifest.Id)
	require.Nil(t, appError)

	pluginsEnvironment := th.App.GetPluginsEnvironment()
	require.NotNil(t, pluginsEnvironment)
	bundleInfos, err := pluginsEnvironment.Available()
	require.NoError(t, err)
	require.NotEmpty(t, bundleInfos)
	for _, bundleInfo := range bundleInfos {
		if bundleInfo.Manifest.Id == actualManifest.Id {
			err := os.RemoveAll(bundleInfo.Path)
			require.NoError(t, err)
		}
	}

	actualManifest, appError = th.App.InstallPlugin(reader, true)
	require.NotNil(t, appError)
	require.Nil(t, actualManifest)
	require.Equal(t, "app.plugin.restart.app_error", appError.Id)
}
