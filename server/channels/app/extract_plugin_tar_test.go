// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

package app

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func assertDirectoryContents(t *testing.T, dir string, expectedFiles []string) {
	var files []string
	err := filepath.Walk(dir, func(path string, info os.FileInfo, err error) error {
		require.NoError(t, err)
		file := strings.TrimPrefix(path, dir)
		file = strings.TrimPrefix(file, "/")
		files = append(files, file)
		return nil
	})
	require.NoError(t, err)

	assert.ElementsMatch(t, expectedFiles, files)
}

func TestExtractTarGz(t *testing.T) {
	mainHelper.Parallel(t)
	makeArchive := func(t *testing.T, files []*tar.Header) bytes.Buffer {
		// Build an in-memory archive with the specified files, writing the path as each
		// file's contents when applicable.
		var archive bytes.Buffer
		archiveGzWriter := gzip.NewWriter(&archive)
		archiveWriter := tar.NewWriter(archiveGzWriter)
		for _, file := range files {
			if file.Typeflag == tar.TypeReg {
				contents := []byte(file.Name)
				file.Size = int64(len(contents))
				err := archiveWriter.WriteHeader(file)
				require.NoError(t, err)

				var written int
				written, err = archiveWriter.Write(contents)
				require.NoError(t, err)
				require.EqualValues(t, len(contents), written)
			} else {
				err := archiveWriter.WriteHeader(file)
				require.NoError(t, err)
			}
		}
		err := archiveWriter.Close()
		require.NoError(t, err)
		err = archiveGzWriter.Close()
		require.NoError(t, err)

		return archive
	}

	const maxBytes = maxPluginBundleExtractedSizeFactor * minPluginBundleSize

	t.Run("empty dst", func(t *testing.T) {
		archive := makeArchive(t, nil)
		err := extractTarGz(&archive, "", maxBytes, maxPluginBundleFiles)
		require.Error(t, err)
	})

	makeFiles := func(count int) []*tar.Header {
		files := make([]*tar.Header, 0, count)
		for i := range count {
			files = append(files, &tar.Header{
				Name:     fmt.Sprintf("%d.txt", i),
				Typeflag: tar.TypeReg,
			})
		}
		return files
	}

	t.Run("tar at the file limit", func(t *testing.T) {
		dst := t.TempDir()

		archive := makeArchive(t, makeFiles(maxPluginBundleFiles))
		err := extractTarGz(&archive, dst, maxBytes, maxPluginBundleFiles)
		require.NoError(t, err)
	})

	t.Run("tar over the file limit", func(t *testing.T) {
		dst := t.TempDir()

		archive := makeArchive(t, makeFiles(maxPluginBundleFiles+1))
		err := extractTarGz(&archive, dst, maxBytes, maxPluginBundleFiles)
		require.ErrorIs(t, err, errExtractLimitExceeded)

		entries, err := os.ReadDir(dst)
		require.NoError(t, err)
		assert.Len(t, entries, maxPluginBundleFiles)
	})

	t.Run("directories and skipped entries count towards the file limit", func(t *testing.T) {
		dst := t.TempDir()

		archive := makeArchive(t, []*tar.Header{
			{Name: "dir", Typeflag: tar.TypeDir},
			{Name: "link", Typeflag: tar.TypeSymlink, Linkname: "dir"},
			{Name: "dir/file.txt", Typeflag: tar.TypeReg},
		})
		err := extractTarGz(&archive, dst, maxBytes, 2)
		require.ErrorIs(t, err, errExtractLimitExceeded)
		assertDirectoryContents(t, dst, []string{"", "dir"})
	})

	t.Run("total size limit", func(t *testing.T) {
		// Each file's contents are its name, so the archive holds 9 + 10 bytes.
		files := func() []*tar.Header {
			return []*tar.Header{
				{Name: "first.txt", Typeflag: tar.TypeReg},
				{Name: "second.txt", Typeflag: tar.TypeReg},
			}
		}

		t.Run("at the limit", func(t *testing.T) {
			dst := t.TempDir()
			archive := makeArchive(t, files())
			err := extractTarGz(&archive, dst, 19, maxPluginBundleFiles)
			require.NoError(t, err)
			assertDirectoryContents(t, dst, []string{"", "first.txt", "second.txt"})
		})

		t.Run("over the limit stops before writing the file that crosses it", func(t *testing.T) {
			dst := t.TempDir()
			archive := makeArchive(t, files())
			err := extractTarGz(&archive, dst, 18, maxPluginBundleFiles)
			require.ErrorIs(t, err, errExtractLimitExceeded)
			assertDirectoryContents(t, dst, []string{"", "first.txt"})
		})
	})

	t.Run("entry size that would overflow the running total", func(t *testing.T) {
		var archive bytes.Buffer
		gzWriter := gzip.NewWriter(&archive)
		tarWriter := tar.NewWriter(gzWriter)
		require.NoError(t, tarWriter.WriteHeader(&tar.Header{Name: "plugin.json", Typeflag: tar.TypeReg, Size: 1, Mode: 0600}))
		_, err := tarWriter.Write([]byte("{"))
		require.NoError(t, err)
		require.NoError(t, tarWriter.WriteHeader(&tar.Header{Name: "huge.bin", Typeflag: tar.TypeReg, Size: math.MaxInt64, Mode: 0600}))
		require.NoError(t, gzWriter.Close())

		dst := t.TempDir()
		err = extractTarGz(&archive, dst, maxBytes, maxPluginBundleFiles)
		require.ErrorIs(t, err, errExtractLimitExceeded)
		assertDirectoryContents(t, dst, []string{"", "plugin.json"})
	})

	t.Run("gzip bomb", func(t *testing.T) {
		const size = 64 * 1024 * 1024
		var archive bytes.Buffer
		gzWriter, err := gzip.NewWriterLevel(&archive, gzip.BestCompression)
		require.NoError(t, err)
		tarWriter := tar.NewWriter(gzWriter)
		require.NoError(t, tarWriter.WriteHeader(&tar.Header{Name: "zeros.bin", Typeflag: tar.TypeReg, Size: size, Mode: 0600}))
		_, err = tarWriter.Write(make([]byte, size))
		require.NoError(t, err)
		require.NoError(t, tarWriter.Close())
		require.NoError(t, gzWriter.Close())
		require.Less(t, archive.Len(), size/100)

		dst := t.TempDir()
		err = extractTarGz(&archive, dst, size-1, maxPluginBundleFiles)
		require.ErrorIs(t, err, errExtractLimitExceeded)
		assertDirectoryContents(t, dst, []string{""})
	})

	t.Run("paths escaping into sibling directories", func(t *testing.T) {
		for name, pattern := range map[string]string{
			"parent then sibling":            "../%sevil/x",
			"child then parent then sibling": "a/../../%sx/y",
		} {
			t.Run(name, func(t *testing.T) {
				parent := t.TempDir()
				dst, err := os.MkdirTemp(parent, "plugintmp")
				require.NoError(t, err)

				archive := makeArchive(t, []*tar.Header{
					{Name: fmt.Sprintf(pattern, filepath.Base(dst)), Typeflag: tar.TypeReg},
				})
				err = extractTarGz(&archive, dst, maxBytes, maxPluginBundleFiles)
				require.Error(t, err)

				assertDirectoryContents(t, parent, []string{"", filepath.Base(dst)})
			})
		}
	})

	testCases := []struct {
		Files         []*tar.Header
		ExpectedError bool
		ExpectedFiles []string
	}{
		{
			[]*tar.Header{{Name: "../test/path", Typeflag: tar.TypeDir}},
			true,
			nil,
		},
		{
			[]*tar.Header{{Name: "../../test/path", Typeflag: tar.TypeDir}},
			true,
			nil,
		},
		{
			[]*tar.Header{{Name: "../../test/../path", Typeflag: tar.TypeDir}},
			true,
			nil,
		},
		{
			[]*tar.Header{{Name: "test/../../path", Typeflag: tar.TypeDir}},
			true,
			nil,
		},
		{
			[]*tar.Header{{Name: "test/path/../..", Typeflag: tar.TypeDir}},
			false,
			[]string{""},
		},
		{
			[]*tar.Header{{Name: "test", Typeflag: tar.TypeDir}},
			false,
			[]string{"", "test"},
		},
		{
			[]*tar.Header{
				{Name: "test", Typeflag: tar.TypeDir},
				{Name: "test/path", Typeflag: tar.TypeDir},
			},
			false,
			[]string{"", "test", "test/path"},
		},
		{
			[]*tar.Header{
				{Name: "test", Typeflag: tar.TypeDir},
				{Name: "test/path/", Typeflag: tar.TypeDir},
			},
			false,
			[]string{"", "test", "test/path"},
		},
		{
			[]*tar.Header{
				{Name: "test", Typeflag: tar.TypeDir},
				{Name: "test/path", Typeflag: tar.TypeDir},
				{Name: "test/path/file.ext", Typeflag: tar.TypeReg},
			},
			false,
			[]string{"", "test", "test/path", "test/path/file.ext"},
		},
		{
			[]*tar.Header{
				{Name: "/../../file.ext", Typeflag: tar.TypeReg},
			},
			true,
			nil,
		},
		{
			[]*tar.Header{
				{Name: "/../../link", Typeflag: tar.TypeLink},
			},
			false,
			[]string{""},
		},
		{
			[]*tar.Header{
				{Name: "..file", Typeflag: tar.TypeReg},
			},
			false,
			[]string{"", "..file"},
		},
	}

	for i, testCase := range testCases {
		t.Run(fmt.Sprintf("test-%d", i), func(t *testing.T) {
			dst, err := os.MkdirTemp("", "TestExtractTarGz")
			require.NoError(t, err)
			defer os.RemoveAll(dst)

			archive := makeArchive(t, testCase.Files)
			err = extractTarGz(&archive, dst, maxBytes, maxPluginBundleFiles)
			if testCase.ExpectedError {
				require.Error(t, err)
			} else {
				require.NoError(t, err)
				assertDirectoryContents(t, dst, testCase.ExpectedFiles)
			}
		})
	}
}
