// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

package assets

import (
	"os"
	"path"
	"path/filepath"
	"strings"
)

// LocalFileBackend implements FileBackend on a local directory.
type LocalFileBackend struct {
	root string
}

func NewLocalFileBackend(root string) (*LocalFileBackend, error) {
	if err := os.MkdirAll(root, 0750); err != nil {
		return nil, err
	}
	return &LocalFileBackend{root: root}, nil
}

func (b *LocalFileBackend) fullPath(rel string) (string, error) {
	clean := path.Clean("/" + strings.ReplaceAll(rel, "\\", "/"))
	clean = strings.TrimPrefix(clean, "/")
	if clean == "" || strings.HasPrefix(clean, "..") {
		return "", ErrInvalidAssetPath
	}
	return filepath.Join(b.root, filepath.FromSlash(clean)), nil
}

func (b *LocalFileBackend) WriteFile(relPath string, data []byte) error {
	fp, err := b.fullPath(relPath)
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(fp), 0750); err != nil {
		return err
	}
	return os.WriteFile(fp, data, 0640)
}

func (b *LocalFileBackend) ReadFile(relPath string) ([]byte, error) {
	fp, err := b.fullPath(relPath)
	if err != nil {
		return nil, err
	}
	data, err := os.ReadFile(fp)
	if err != nil {
		if os.IsNotExist(err) {
			return nil, ErrAssetNotFound
		}
		return nil, err
	}
	return data, nil
}

func (b *LocalFileBackend) RemoveFile(relPath string) error {
	fp, err := b.fullPath(relPath)
	if err != nil {
		return err
	}
	if err := os.Remove(fp); err != nil && !os.IsNotExist(err) {
		return err
	}
	return nil
}

func (b *LocalFileBackend) FileExists(relPath string) (bool, error) {
	fp, err := b.fullPath(relPath)
	if err != nil {
		return false, err
	}
	_, err = os.Stat(fp)
	if err == nil {
		return true, nil
	}
	if os.IsNotExist(err) {
		return false, nil
	}
	return false, err
}
