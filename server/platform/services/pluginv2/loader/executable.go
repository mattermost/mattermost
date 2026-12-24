// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

package loader

import (
	"debug/elf"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"runtime"
	"strings"

	"github.com/mattermost/mattermost/server/public/model"
)

var ErrNoExecutable = errors.New("loader: the plugin has no usable server executable")

var elfMachines = map[string]elf.Machine{
	"amd64": elf.EM_X86_64,
	"arm64": elf.EM_AARCH64,
}

// LinkExecutable points linkPath at the server executable that the plugin manifest names for the
// architecture of this process. Whoever starts the plugin then needs neither the manifest nor the
// architecture of the node. It assumes that the plugin runs in the same image as the loader.
func LinkExecutable(bundleDir, linkPath string) error {
	root, manifest, err := findManifest(bundleDir)
	if err != nil {
		return err
	}
	platform := runtime.GOOS + "/" + runtime.GOARCH
	name := manifest.GetExecutableForRuntime(runtime.GOOS, runtime.GOARCH)
	if name == "" {
		return fmt.Errorf("%w: the manifest of %q names none for %s", ErrNoExecutable, manifest.Id, platform)
	}
	target, err := ResolveEntrypoint(root, name)
	if err != nil {
		return fmt.Errorf("%w: %q of %q for %s: %w", ErrNoExecutable, name, manifest.Id, platform, err)
	}
	if err = checkRunnable(target); err != nil {
		return fmt.Errorf("%w: %q of %q for %s: %w", ErrNoExecutable, name, manifest.Id, platform, err)
	}
	// Archives that were packed on Windows have no execute bit.
	if err = os.Chmod(target, 0755); err != nil {
		return fmt.Errorf("make %q executable: %w", name, err)
	}

	return replaceLink(target, linkPath)
}

// LinkRoot points linkPath at the directory that has the plugin manifest, so that whoever starts the
// plugin does not need to know if the archive has a top-level directory.
func LinkRoot(bundleDir, linkPath string) error {
	root, _, err := findManifest(bundleDir)
	if err != nil {
		return err
	}
	return replaceLink(root, linkPath)
}

func replaceLink(target, linkPath string) error {
	// A restarted init container finds the link of its last run.
	if err := os.Remove(linkPath); err != nil && !errors.Is(err, os.ErrNotExist) {
		return fmt.Errorf("replace link: %w", err)
	}
	if err := os.Symlink(target, linkPath); err != nil {
		return fmt.Errorf("create link: %w", err)
	}
	return nil
}

// findManifest looks in bundleDir and in the directories directly below it, because a plugin
// archive usually has one top-level directory.
func findManifest(bundleDir string) (string, *model.Manifest, error) {
	absDir, err := filepath.Abs(bundleDir)
	if err != nil {
		return "", nil, err
	}
	entries, err := os.ReadDir(absDir)
	if err != nil {
		return "", nil, fmt.Errorf("read bundle dir: %w", err)
	}
	dirs := []string{absDir}
	for _, entry := range entries {
		if entry.IsDir() && !strings.HasPrefix(entry.Name(), ".") {
			dirs = append(dirs, filepath.Join(absDir, entry.Name()))
		}
	}

	var root string
	var found *model.Manifest
	for _, dir := range dirs {
		manifest, _, err := model.FindManifest(dir)
		if errors.Is(err, os.ErrNotExist) {
			continue
		}
		if err != nil {
			return "", nil, fmt.Errorf("read plugin manifest in %q: %w", dir, err)
		}
		if dir == absDir {
			return dir, manifest, nil
		}
		if found != nil {
			return "", nil, fmt.Errorf("the bundle has more than one plugin manifest: in %q and %q", root, dir)
		}
		root, found = dir, manifest
	}
	if found == nil {
		return "", nil, errors.New("the bundle has no plugin manifest")
	}
	return root, found, nil
}

// checkRunnable finds the problems that the kernel reports only as "exec format error" or, for a
// missing libc, as "no such file or directory".
func checkRunnable(path string) error {
	f, err := elf.Open(path)
	if err != nil {
		return fmt.Errorf("not a Linux binary: %w", err)
	}
	defer f.Close()

	if want, ok := elfMachines[runtime.GOARCH]; ok && f.Machine != want {
		return fmt.Errorf("the binary is built for %s", f.Machine)
	}
	for _, prog := range f.Progs {
		if prog.Type != elf.PT_INTERP {
			continue
		}
		raw, err := io.ReadAll(prog.Open())
		if err != nil {
			return fmt.Errorf("read the binary's dynamic linker: %w", err)
		}
		linker := strings.TrimRight(string(raw), "\x00")
		if _, err := os.Stat(linker); err != nil {
			return fmt.Errorf("the binary is not static and this image does not have its dynamic linker %s; build it with CGO_ENABLED=0", linker)
		}
	}
	return nil
}
