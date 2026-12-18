// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

// Package packet builds a healthcheck.Snapshot from a Support Packet. It depends only on
// public/model and the healthcheck package, so mmctl can evaluate a packet with no server.
package packet

import (
	"archive/zip"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path"
	"slices"
	"strings"
	"time"

	"github.com/goccy/go-yaml"

	"github.com/mattermost/mattermost/server/public/model"
	"github.com/mattermost/mattermost/server/v8/platform/shared/healthcheck"
)

// Packet is a parsed Support Packet: the snapshot to evaluate, plus what the caller should
// tell the user about how far to trust it.
type Packet struct {
	Snapshot *healthcheck.Snapshot
	Warnings []string
}

// ReadFile reads the Support Packet at path: the zip, or a directory it was unzipped to.
func ReadFile(path string) (*Packet, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()

	info, err := f.Stat()
	if err != nil {
		return nil, err
	}
	if info.IsDir() {
		// A packet is untrusted input: os.Root keeps symlinks from reaching files outside it.
		root, err := os.OpenRoot(path)
		if err != nil {
			return nil, err
		}
		defer root.Close()
		return readFS(root.FS())
	}

	return Read(f, info.Size())
}

// Read builds a snapshot from a Support Packet zip. An error means there is nothing to
// evaluate; anything short of that is reported in Packet.Warnings.
func Read(r io.ReaderAt, size int64) (*Packet, error) {
	zr, err := zip.NewReader(r, size)
	if err != nil {
		return nil, fmt.Errorf("failed to open the Support Packet: %w", err)
	}

	return readFS(zr)
}

func readFS(fsys fs.FS) (*Packet, error) {
	fsys, err := unwrap(fsys)
	if err != nil {
		return nil, fmt.Errorf("failed to open the Support Packet: %w", err)
	}

	return readPacket(&budgetedFS{fsys: fsys, remaining: maxTotalSize})
}

// unwrap returns the packet inside a single top-level directory. Re-zipping an unzipped
// packet, as Finder's Compress does, adds one around the files, and on macOS a __MACOSX
// directory beside it. A real packet always has several entries at its root.
func unwrap(fsys fs.FS) (fs.FS, error) {
	entries, err := fs.ReadDir(fsys, ".")
	if err != nil {
		return nil, err
	}

	entries = slices.DeleteFunc(entries, func(entry fs.DirEntry) bool {
		return entry.Name() == "__MACOSX" || strings.HasPrefix(entry.Name(), ".")
	})
	if len(entries) != 1 || !entries[0].IsDir() {
		return fsys, nil
	}

	return fs.Sub(fsys, entries[0].Name())
}

func readPacket(z *budgetedFS) (*Packet, error) {
	dirs, err := nodeDirs(z.fsys)
	if err != nil {
		return nil, fmt.Errorf("failed to list the Support Packet's files: %w", err)
	}
	if len(dirs) == 0 {
		standalone, statErr := isFile(z.fsys, model.SupportPacketDiagnosticsFileName)
		if statErr != nil {
			return nil, fmt.Errorf("failed to list the Support Packet's files: %w", statErr)
		}
		if !standalone {
			return nil, fmt.Errorf("not a Support Packet: no %s found", model.SupportPacketDiagnosticsFileName)
		}
	}
	if len(dirs) > maxNodes {
		return nil, fmt.Errorf("the Support Packet has %d nodes, more than the %d this reader accepts", len(dirs), maxNodes)
	}

	nodes, warnings := readNodes(z, dirs)
	snapshot := healthcheck.NewCollectedSnapshot(nodes, nil)
	snapshot.Sections = map[model.WorkspaceSection]error{}

	// The configuration is the leader's. With no diagnostics anywhere there is no leader, but
	// the first node's config file may still be readable.
	configNode, ok := snapshot.Leader()
	if !ok {
		configNode = snapshot.Nodes()[0]
	}
	diag, ok := configNode.Diag()
	if leaderReported := ok && diag.Cluster.IsLeader; len(nodes) > 1 && !leaderReported {
		warnings = append(warnings, fmt.Sprintf("The packet does not record which node is the leader, so the configuration was read from %s. Configuration findings may not match the leader's configuration.", configNode.Hostname))
	}

	configFile := model.SupportPacketConfigFileName
	if len(dirs) > 0 {
		configFile = path.Join(configNode.Hostname, configFile)
	}
	snapshot.Config = readSection[model.SupportPacketConfig](z, snapshot.Sections, model.SectionConfig, configFile, json.Unmarshal)
	snapshot.Stats = readSection[model.SupportPacketStats](z, snapshot.Sections, model.SectionStats, model.SupportPacketStatsFileName, yaml.Unmarshal)
	snapshot.Jobs = readSection[model.SupportPacketJobList](z, snapshot.Sections, model.SectionJobs, model.SupportPacketJobsFileName, yaml.Unmarshal)
	// Packets from servers that predate the job summary, or whose summary query failed, have none.
	if snapshot.Jobs != nil && snapshot.Jobs.JobSummary != nil {
		snapshot.Sections[model.SectionJobSummary] = nil
	}
	snapshot.Plugins = readSection[model.SupportPacketPluginList](z, snapshot.Sections, model.SectionPlugins, model.SupportPacketPluginsFileName, json.Unmarshal)

	var metadata model.PacketMetadata
	found, err := z.readMember(model.PacketMetadataFileName, &metadata, yaml.Unmarshal)
	switch {
	case !found:
		warnings = append(warnings, fmt.Sprintf("The packet has no %s, so the time it was generated is unknown.", model.PacketMetadataFileName))
	case err != nil:
		warnings = append(warnings, fmt.Sprintf("%s. The time the packet was generated is unknown.", err))
	default:
		snapshot.Version.Current = metadata.ServerVersion
		if metadata.GeneratedAt > 0 {
			snapshot.CollectedAt = time.UnixMilli(metadata.GeneratedAt).UTC()
		}
	}
	// Each node's diagnostics also record the server version, so a packet without metadata
	// still has one.
	if diag, ok := configNode.Diag(); ok && snapshot.Version.Current == "" {
		snapshot.Version.Current = diag.Server.Version
	}

	generationErrors, found, err := z.readRaw(model.SupportPacketErrorFile)
	switch {
	case err != nil:
		warnings = append(warnings, fmt.Sprintf("%s.", err))
	case found:
		warnings = append(warnings, fmt.Sprintf("The server reported errors while generating the packet, so some data may be missing: %s", strings.TrimSpace(string(generationErrors))))
	}

	return &Packet{Snapshot: snapshot, Warnings: warnings}, nil
}

// nodeDirs returns the packet's node directories, sorted. Every node writes its own
// diagnostics.yaml and sanitized_config.json under its hostname; requiring both keeps plugin
// directories, which may hold a diagnostics.yaml of their own, out of the list.
func nodeDirs(fsys fs.FS) ([]string, error) {
	entries, err := fs.ReadDir(fsys, ".")
	if err != nil {
		return nil, err
	}

	var dirs []string
	for _, entry := range entries {
		if !entry.IsDir() {
			continue
		}
		hasDiagnostics, err := isFile(fsys, path.Join(entry.Name(), model.SupportPacketDiagnosticsFileName))
		if err != nil {
			return nil, err
		}
		hasConfig, err := isFile(fsys, path.Join(entry.Name(), model.SupportPacketConfigFileName))
		if err != nil {
			return nil, err
		}
		if hasDiagnostics && hasConfig {
			dirs = append(dirs, entry.Name())
		}
	}
	return dirs, nil
}

// isFile reports whether name is a regular file. A missing file is not an error.
func isFile(fsys fs.FS, name string) (bool, error) {
	info, err := fs.Stat(fsys, name)
	if errors.Is(err, fs.ErrNotExist) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	return info.Mode().IsRegular(), nil
}

// readNodes returns one node per node directory, or, with no node directories, a single node
// from the root files of a standalone packet. A node whose diagnostics.yaml does not parse
// keeps nil Diagnostics and adds a warning; the other nodes are still read.
func readNodes(z *budgetedFS, dirs []string) ([]*healthcheck.NodeSnapshot, []string) {
	var (
		nodes      []*healthcheck.NodeSnapshot
		warnings   []string
		newestSeen int
	)

	// dir is the node's directory, or "" for the root files of a standalone packet.
	read := func(hostname, dir string) *healthcheck.NodeSnapshot {
		node := &healthcheck.NodeSnapshot{Hostname: hostname}
		var diag model.SupportPacketDiagnostics
		if _, err := z.readMember(path.Join(dir, model.SupportPacketDiagnosticsFileName), &diag, yaml.Unmarshal); err != nil {
			warnings = append(warnings, fmt.Sprintf("%s. The node's diagnostics are ignored.", err))
			return node
		}

		errs := make(model.SectionErrors, len(model.AllNodeSections()))
		for _, section := range model.AllNodeSections() {
			errs[section] = nil
		}
		node.Diagnostics = &model.NodeDiagnostics{Diagnostics: &diag, Errors: errs}
		newestSeen = max(newestSeen, diag.Version)

		// Each node writes its own plugins.json, which in a standalone packet is the root one. A
		// node folder from a server that predates that has none, so the plugin rules stay unknown.
		var plugins model.SupportPacketPluginList
		found, err := z.readMember(path.Join(dir, model.SupportPacketPluginsFileName), &plugins, json.Unmarshal)
		switch {
		case err != nil:
			errs[model.SectionNodePlugins] = err
			warnings = append(warnings, fmt.Sprintf("%s. The node is left out of the plugin checks.", err))
		case found:
			node.Diagnostics.Plugins = nodePlugins(&plugins)
		default:
			delete(errs, model.SectionNodePlugins)
		}

		var cfg model.SupportPacketConfig
		found, err = z.readMember(path.Join(dir, model.SupportPacketConfigFileName), &cfg, json.Unmarshal)
		switch {
		case err != nil:
			warnings = append(warnings, fmt.Sprintf("%s. The node is left out of the config drift check.", err))
		case found && cfg.Config != nil:
			node.Diagnostics.Config = &cfg
		}
		return node
	}

	if len(dirs) == 0 {
		nodes = append(nodes, read("", ""))
	}
	for _, hostname := range dirs {
		nodes = append(nodes, read(hostname, hostname))
	}

	if newestSeen > model.CurrentSupportPacketVersion {
		warnings = append(warnings, fmt.Sprintf("The packet is from a newer server (Support Packet version %d, this build reads version %d). Upgrade mmctl: fields this build does not know may read as missing.", newestSeen, model.CurrentSupportPacketVersion))
	}

	return nodes, warnings
}

// nodePlugins turns a plugins.json into a node's plugin list. It lists a plugin as enabled only
// while the plugin runs.
func nodePlugins(list *model.SupportPacketPluginList) []model.NodePlugin {
	plugins := make([]model.NodePlugin, 0, len(list.Enabled)+len(list.Disabled))
	for _, manifest := range list.Enabled {
		plugins = append(plugins, model.NodePlugin{ID: manifest.Id, Version: manifest.Version, State: model.PluginStateRunning})
	}
	for _, manifest := range list.Disabled {
		plugins = append(plugins, model.NodePlugin{ID: manifest.Id, Version: manifest.Version, State: model.PluginStateNotRunning})
	}
	return plugins
}

// readSection decodes a workspace section file. A present file records its section, with the
// parse error if it has one; an absent file records nothing, so its accessors report ok=false.
func readSection[T any](z *budgetedFS, sections map[model.WorkspaceSection]error, section model.WorkspaceSection, name string, unmarshal func([]byte, any) error) *T {
	var v T
	found, err := z.readMember(name, &v, unmarshal)
	if !found {
		return nil
	}

	sections[section] = err
	if err != nil {
		return nil
	}
	return &v
}

// These limits keep a crafted or corrupt packet from exhausting memory. Real packet files
// are a few hundred KB at most, and real clusters have a handful of nodes.
const (
	maxMemberSize = 64 << 20
	maxTotalSize  = 256 << 20
	maxNodes      = 100
)

// budgetedFS tracks how many bytes may still be read across all files.
type budgetedFS struct {
	fsys      fs.FS
	remaining int64
}

func (z *budgetedFS) readMember(name string, v any, unmarshal func([]byte, any) error) (found bool, err error) {
	data, found, err := z.readRaw(name)
	if !found || err != nil {
		return found, err
	}

	if err = unmarshal(data, v); err != nil {
		return true, fmt.Errorf("failed to parse %s: %w", name, err)
	}
	return true, nil
}

func (z *budgetedFS) readRaw(name string) (data []byte, found bool, err error) {
	f, err := z.fsys.Open(name)
	if errors.Is(err, fs.ErrNotExist) {
		return nil, false, nil
	}
	if err != nil {
		return nil, true, fmt.Errorf("failed to read %s: %w", name, err)
	}
	defer f.Close()

	data, err = io.ReadAll(io.LimitReader(f, min(maxMemberSize, z.remaining)+1))
	z.remaining -= int64(len(data))
	if err != nil {
		return nil, true, fmt.Errorf("failed to read %s: %w", name, err)
	}
	if len(data) > maxMemberSize {
		return nil, true, fmt.Errorf("failed to read %s: larger than %d MiB", name, maxMemberSize>>20)
	}
	if z.remaining < 0 {
		return nil, true, fmt.Errorf("failed to read %s: the packet exceeds the total read limit", name)
	}
	return data, true, nil
}
