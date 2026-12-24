// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

package loader_test

import (
	"bytes"
	"debug/elf"
	"encoding/binary"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/mattermost/mattermost/server/v8/platform/services/pluginv2/loader"
)

// buildBinary compiles a program that prints its architecture.
func buildBinary(t *testing.T, goarch string) []byte {
	t.Helper()
	dir := t.TempDir()
	src := filepath.Join(dir, "main.go")
	require.NoError(t, os.WriteFile(src, []byte("package main\nimport \"runtime\"\nfunc main() { println(\"started\", runtime.GOARCH) }\n"), 0600))
	out := filepath.Join(dir, "plugin")
	cmd := exec.Command("go", "build", "-o", out, src)
	cmd.Env = append(os.Environ(), "CGO_ENABLED=0", "GOOS=linux", "GOARCH="+goarch)
	msg, err := cmd.CombinedOutput()
	require.NoError(t, err, string(msg))
	body, err := os.ReadFile(out)
	require.NoError(t, err)
	return body
}

// withDynamicLinker returns a binary header that asks for a dynamic linker.
func withDynamicLinker(t *testing.T, machine elf.Machine, linker string) []byte {
	t.Helper()
	const headerSize, progSize = 64, 56
	interp := append([]byte(linker), 0)
	header := elf.Header64{
		Type: uint16(elf.ET_EXEC), Machine: uint16(machine), Version: uint32(elf.EV_CURRENT),
		Phoff: headerSize, Ehsize: headerSize, Phentsize: progSize, Phnum: 1,
	}
	copy(header.Ident[:], []byte{0x7f, 'E', 'L', 'F', byte(elf.ELFCLASS64), byte(elf.ELFDATA2LSB), byte(elf.EV_CURRENT)})
	var buf bytes.Buffer
	require.NoError(t, binary.Write(&buf, binary.LittleEndian, header))
	require.NoError(t, binary.Write(&buf, binary.LittleEndian, elf.Prog64{
		Type: uint32(elf.PT_INTERP), Off: headerSize + progSize, Filesz: uint64(len(interp)), Memsz: uint64(len(interp)),
	}))
	buf.Write(interp)
	return buf.Bytes()
}

func TestLinkExecutable(t *testing.T) {
	if runtime.GOOS != "linux" || (runtime.GOARCH != "amd64" && runtime.GOARCH != "arm64") {
		t.Skip("the loader runs on linux/amd64 and linux/arm64")
	}
	otherArch, machine := "arm64", elf.EM_X86_64
	if runtime.GOARCH == "arm64" {
		otherArch, machine = "amd64", elf.EM_AARCH64
	}
	native, other := buildBinary(t, runtime.GOARCH), buildBinary(t, otherArch)
	executables := func(byArch string) string {
		return fmt.Sprintf(`{"id": "demo", "server": {"executables": {%s}}}`, byArch)
	}
	both := executables(fmt.Sprintf(`"linux-%s": "bin/here", "linux-%s": "bin/there"`, runtime.GOARCH, otherArch))
	single := `{"id": "demo", "server": {"executable": "bin/here"}}`

	for name, tc := range map[string]struct {
		entries []tarEntry
		wantErr string
	}{
		"own names, top-level directory, no execute bit": {entries: []tarEntry{
			{name: "demo/plugin.json", body: []byte(both)},
			{name: "demo/bin/here", mode: 0644, body: native},
			{name: "demo/bin/there", mode: 0755, body: other},
		}},
		"single executable, no top-level directory": {entries: []tarEntry{
			{name: "plugin.json", body: []byte(single)},
			{name: "bin/here", mode: 0755, body: native},
		}},
		"none for this architecture": {
			entries: []tarEntry{
				{name: "demo/plugin.json", body: []byte(executables(fmt.Sprintf(`"linux-%s": "bin/there"`, otherArch)))},
				{name: "demo/bin/there", mode: 0755, body: other},
			},
			wantErr: `the manifest of "demo" names none for linux/` + runtime.GOARCH,
		},
		"file is missing": {
			entries: []tarEntry{{name: "demo/plugin.json", body: []byte(single)}},
			wantErr: `"bin/here" of "demo" for linux/` + runtime.GOARCH,
		},
		"built for another architecture": {
			entries: []tarEntry{
				{name: "demo/plugin.json", body: []byte(single)},
				{name: "demo/bin/here", mode: 0755, body: other},
			},
			wantErr: "the binary is built for",
		},
		"needs a libc that the image does not have": {
			entries: []tarEntry{
				{name: "demo/plugin.json", body: []byte(single)},
				{name: "demo/bin/here", mode: 0755, body: withDynamicLinker(t, machine, "/lib/ld-missing.so")},
			},
			wantErr: "does not have its dynamic linker /lib/ld-missing.so",
		},
		"outside the bundle": {
			entries: []tarEntry{{name: "demo/plugin.json", body: []byte(`{"id": "demo", "server": {"executable": "../../bin/sh"}}`)}},
			wantErr: "escapes target directory",
		},
		"no manifest": {
			entries: []tarEntry{{name: "demo/bin/here", mode: 0755, body: native}},
			wantErr: "no plugin manifest",
		},
		"two manifests": {
			entries: []tarEntry{{name: "a/plugin.json", body: []byte(single)}, {name: "b/plugin.json", body: []byte(single)}},
			wantErr: "more than one plugin manifest",
		},
	} {
		t.Run(name, func(t *testing.T) {
			dir := t.TempDir()
			archive, _ := buildTarGz(t, tc.entries)
			require.NoError(t, loader.SafeExtractTarGz(bytes.NewReader(archive), dir, 0, 0))
			link := filepath.Join(dir, ".executable")

			err := loader.LinkExecutable(dir, link)
			if tc.wantErr != "" {
				require.ErrorContains(t, err, tc.wantErr)
				require.NoFileExists(t, link)
				return
			}
			require.NoError(t, err)
			require.NoError(t, loader.LinkExecutable(dir, link), "a restarted init container runs again")

			out, err := exec.Command(link).CombinedOutput()
			require.NoError(t, err)
			require.Equal(t, "started "+runtime.GOARCH+"\n", string(out))
		})
	}
}

func TestLinkRoot(t *testing.T) {
	manifest := []byte(`{"id": "github"}`)
	for name, prefix := range map[string]string{"top-level directory": "GitHub-2.0/", "no top-level directory": ""} {
		t.Run(name, func(t *testing.T) {
			dir := t.TempDir()
			archive, _ := buildTarGz(t, []tarEntry{
				{name: prefix + "plugin.json", body: manifest},
				{name: prefix + "assets/profile.png", body: []byte("png")},
			})
			require.NoError(t, loader.SafeExtractTarGz(bytes.NewReader(archive), dir, 0, 0))
			link := filepath.Join(dir, ".root")
			require.NoError(t, loader.LinkRoot(dir, link))
			require.NoError(t, loader.LinkRoot(dir, link), "a restarted init container runs again")
			require.FileExists(t, filepath.Join(link, "assets", "profile.png"))
		})
	}

	dir := t.TempDir()
	require.ErrorContains(t, loader.LinkRoot(dir, filepath.Join(dir, ".root")), "no plugin manifest")
}
