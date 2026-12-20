// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

package sdk

import (
	"os"
	"path/filepath"
	"strings"
)

var mode3EnvAllowlist = map[string]struct{}{
	"PATH":          {},
	"HOME":          {},
	"TMPDIR":        {},
	"TZ":            {},
	"LANG":          {},
	"LC_ALL":        {},
	"SSL_CERT_FILE": {},
	"SSL_CERT_DIR":  {},
}

// BuildMode3ChildEnv constructs a strict allowlist-only environment for Mode 3 Linux child
// processes so Core MM_SQLSETTINGS_DATASOURCE, replica DSNs, and cache passwords can NEVER
// leak into the child process (GC5 #2).
func BuildMode3ChildEnv(parentEnv []string, explicitPluginVars map[string]string) []string {
	out := make([]string, 0, len(mode3EnvAllowlist)+len(explicitPluginVars))
	for _, kv := range parentEnv {
		k, _, ok := strings.Cut(kv, "=")
		if !ok {
			continue
		}
		if _, allowed := mode3EnvAllowlist[k]; allowed {
			out = append(out, kv)
		}
	}
	for k, v := range explicitPluginVars {
		out = append(out, k+"="+v)
	}
	return out
}

// WriteDSNFile0600 atomically writes a Mode 3 runtime DSN file with 0600 permissions (S14).
func WriteDSNFile0600(path, dsn string) error {
	dir := filepath.Dir(path)
	if err := os.MkdirAll(dir, 0700); err != nil {
		return err
	}
	tmp := path + ".tmp"
	if err := os.WriteFile(tmp, []byte(dsn), 0600); err != nil {
		return err
	}
	if err := os.Chmod(tmp, 0600); err != nil {
		return err
	}
	return os.Rename(tmp, path)
}

// SystemdHardeningTemplate is the recommended systemd service template for Mode 3 remote plugins.
const SystemdHardeningTemplate = `[Unit]
Description=Mattermost Plugin v2 (%i)
After=network-online.target

[Service]
Type=simple
NoNewPrivileges=true
PrivateTmp=true
ProtectSystem=strict
ProtectHome=true
ProtectKernelTunables=true
ProtectControlGroups=true
RestrictNamespaces=true
LockPersonality=true
MemoryDenyWriteExecute=true
ReadOnlyPaths=/
ReadWritePaths=/run/mattermost-plugins/%i
UMask=0077
Restart=on-failure
RestartSec=2s
`
