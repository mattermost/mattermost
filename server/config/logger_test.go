// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

package config

import (
	"encoding/json"
	"fmt"
	"maps"
	"net"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/mattermost/mattermost/server/public/model"
	"github.com/mattermost/mattermost/server/public/shared/mlog"
)

func TestMloggerConfigFromAuditConfig(t *testing.T) {
	auditSettings := model.ExperimentalAuditSettings{
		FileEnabled: new(true),
		FileName:    new("audit.log"),
	}

	t.Run("validate default audit settings", func(t *testing.T) {
		cfg, err := MloggerConfigFromAuditConfig(auditSettings, nil)
		require.NoError(t, err, "audit config should not error")
		require.Len(t, cfg, 1, "default audit config should have one target")

		targetCfg := cfg["_defAudit"]

		// check general
		assert.Equal(t, targetCfg.Type, "file")
		assert.Equal(t, targetCfg.Format, "json")
		assert.ElementsMatch(t, targetCfg.Levels, []mlog.Level{mlog.LvlAuditAPI, mlog.LvlAuditContent, mlog.LvlAuditPerms, mlog.LvlAuditCLI})

		// check format options
		optionsExpected := map[string]any{
			"disable_timestamp":  false,
			"disable_msg":        true,
			"disable_stacktrace": true,
			"disable_level":      true,
		}
		var optionsReceived map[string]any
		err = json.Unmarshal(targetCfg.FormatOptions, &optionsReceived)
		require.NoError(t, err, "unmarshal should not fail")
		assert.Equal(t, optionsExpected, optionsReceived)
	})
}

func TestGetLogRootPath(t *testing.T) {
	t.Run("returns MM_LOG_PATH when set", func(t *testing.T) {
		// Create a temp directory to use as MM_LOG_PATH
		dir, err := os.MkdirTemp("", "logroot")
		require.NoError(t, err)
		t.Cleanup(func() {
			os.RemoveAll(dir)
		})

		t.Setenv("MM_LOG_PATH", dir)

		result := GetLogRootPath()
		absDir, _ := filepath.Abs(dir)
		assert.Equal(t, absDir, result)
	})

	t.Run("finds logs directory relative to binary when MM_LOG_PATH not set", func(t *testing.T) {
		// When MM_LOG_PATH is not set, GetLogRootPath falls back to FindDir("logs"),
		// which searches for a "logs" directory relative to the working directory
		// and the binary location. Create a logs directory relative to the test
		// binary to verify this behavior.
		t.Setenv("MM_LOG_PATH", "")

		// Get the test binary location
		exe, err := os.Executable()
		require.NoError(t, err)
		exe, err = filepath.EvalSymlinks(exe)
		require.NoError(t, err)
		binaryDir := filepath.Dir(exe)

		// Create a "logs" directory next to the binary
		logsDir := filepath.Join(binaryDir, "logs")
		err = os.MkdirAll(logsDir, 0755)
		require.NoError(t, err)
		t.Cleanup(func() {
			os.RemoveAll(logsDir)
		})

		result := GetLogRootPath()

		// Result should be an absolute path
		assert.True(t, filepath.IsAbs(result), "GetLogRootPath should return an absolute path, got: %s", result)

		// FindDir searches working directory first, then binary directory.
		// The result should be either the logs directory we created or another
		// logs directory found earlier in the search path. Either way, it should
		// be a valid directory path ending in "logs".
		assert.True(t, filepath.Base(result) == "logs" || result == "./",
			"GetLogRootPath should return a logs directory path, got: %s", result)
	})
}

func TestValidateLogFilePath(t *testing.T) {
	t.Run("valid path within root", func(t *testing.T) {
		root, err := os.MkdirTemp("", "logroot")
		require.NoError(t, err)
		t.Cleanup(func() {
			os.RemoveAll(root)
		})

		validFile := filepath.Join(root, "app.log")
		err = os.WriteFile(validFile, []byte("test"), 0644)
		require.NoError(t, err)

		err = ValidateLogFilePath(validFile, root)
		assert.NoError(t, err)
	})

	t.Run("valid path in subdirectory", func(t *testing.T) {
		root, err := os.MkdirTemp("", "logroot")
		require.NoError(t, err)
		t.Cleanup(func() {
			os.RemoveAll(root)
		})

		subdir := filepath.Join(root, "subdir")
		err = os.MkdirAll(subdir, 0755)
		require.NoError(t, err)

		validFile := filepath.Join(subdir, "app.log")
		err = os.WriteFile(validFile, []byte("test"), 0644)
		require.NoError(t, err)

		err = ValidateLogFilePath(validFile, root)
		assert.NoError(t, err)
	})

	t.Run("rejects absolute path outside root", func(t *testing.T) {
		root, err := os.MkdirTemp("", "logroot")
		require.NoError(t, err)
		t.Cleanup(func() {
			os.RemoveAll(root)
		})

		outsideDir, err := os.MkdirTemp("", "outside")
		require.NoError(t, err)
		t.Cleanup(func() {
			os.RemoveAll(outsideDir)
		})

		outsideFile := filepath.Join(outsideDir, "secret.txt")
		err = os.WriteFile(outsideFile, []byte("secret"), 0644)
		require.NoError(t, err)

		err = ValidateLogFilePath(outsideFile, root)
		assert.Error(t, err)
		assert.Contains(t, err.Error(), "outside logging root")
	})

	t.Run("rejects path traversal attack", func(t *testing.T) {
		root, err := os.MkdirTemp("", "logroot")
		require.NoError(t, err)
		t.Cleanup(func() {
			os.RemoveAll(root)
		})

		traversalPath := filepath.Join(root, "..", "..", "etc", "passwd")

		err = ValidateLogFilePath(traversalPath, root)
		assert.Error(t, err)
		assert.Contains(t, err.Error(), "outside logging root")
	})

	t.Run("rejects symlink pointing outside root", func(t *testing.T) {
		root, err := os.MkdirTemp("", "logroot")
		require.NoError(t, err)
		t.Cleanup(func() {
			os.RemoveAll(root)
		})

		outsideDir, err := os.MkdirTemp("", "outside")
		require.NoError(t, err)
		t.Cleanup(func() {
			os.RemoveAll(outsideDir)
		})

		// Create a file outside the root
		outsideFile := filepath.Join(outsideDir, "secret.txt")
		err = os.WriteFile(outsideFile, []byte("secret"), 0644)
		require.NoError(t, err)

		// Create a symlink inside root pointing to the outside file
		symlinkPath := filepath.Join(root, "sneaky.log")
		err = os.Symlink(outsideFile, symlinkPath)
		require.NoError(t, err)

		err = ValidateLogFilePath(symlinkPath, root)
		assert.Error(t, err)
		assert.Contains(t, err.Error(), "outside logging root")
	})

	t.Run("allows non-existent file path within root", func(t *testing.T) {
		root, err := os.MkdirTemp("", "logroot")
		require.NoError(t, err)
		t.Cleanup(func() {
			os.RemoveAll(root)
		})

		// File doesn't exist but path is within root
		nonExistentFile := filepath.Join(root, "future.log")

		err = ValidateLogFilePath(nonExistentFile, root)
		assert.NoError(t, err)
	})

	t.Run("rejects a dangling symlink escaping root", func(t *testing.T) {
		root, err := os.MkdirTemp("", "logroot")
		require.NoError(t, err)
		t.Cleanup(func() {
			os.RemoveAll(root)
		})

		outsideDir, err := os.MkdirTemp("", "outside")
		require.NoError(t, err)
		t.Cleanup(func() {
			os.RemoveAll(outsideDir)
		})

		// Target is deliberately never created, so the link resolves to nothing.
		link := filepath.Join(root, "dangling.log")
		err = os.Symlink(filepath.Join(outsideDir, "absent.log"), link)
		require.NoError(t, err)

		err = ValidateLogFilePath(link, root)
		assert.Error(t, err)
		assert.Contains(t, err.Error(), "unresolved symlink")
	})

	t.Run("rejects a path deeper than the resolver limit", func(t *testing.T) {
		root, err := os.MkdirTemp("", "logroot")
		require.NoError(t, err)
		t.Cleanup(func() {
			os.RemoveAll(root)
		})

		deep := filepath.Join(root, strings.Repeat("a/", maxLogPathDepth+10)+"app.log")

		err = ValidateLogFilePath(deep, root)
		assert.Error(t, err)
		assert.Contains(t, err.Error(), "maximum directory depth")
	})

	t.Run("rejects non-existent file path outside root", func(t *testing.T) {
		root, err := os.MkdirTemp("", "logroot")
		require.NoError(t, err)
		t.Cleanup(func() {
			os.RemoveAll(root)
		})

		outsideDir, err := os.MkdirTemp("", "outside")
		require.NoError(t, err)
		t.Cleanup(func() {
			os.RemoveAll(outsideDir)
		})

		err = ValidateLogFilePath(filepath.Join(outsideDir, "future.log"), root)
		assert.Error(t, err)
		assert.Contains(t, err.Error(), "outside logging root")
	})

	t.Run("rejects non-existent file under a symlinked directory escaping root", func(t *testing.T) {
		root, err := os.MkdirTemp("", "logroot")
		require.NoError(t, err)
		t.Cleanup(func() {
			os.RemoveAll(root)
		})

		outsideDir, err := os.MkdirTemp("", "outside")
		require.NoError(t, err)
		t.Cleanup(func() {
			os.RemoveAll(outsideDir)
		})

		err = os.Symlink(outsideDir, filepath.Join(root, "escape"))
		require.NoError(t, err)

		err = ValidateLogFilePath(filepath.Join(root, "escape", "future.log"), root)
		assert.Error(t, err)
		assert.Contains(t, err.Error(), "outside logging root")
	})

	t.Run("allows paths when root itself is reached through a symlink", func(t *testing.T) {
		realRoot, err := os.MkdirTemp("", "logroot")
		require.NoError(t, err)
		t.Cleanup(func() {
			os.RemoveAll(realRoot)
		})

		linkDir, err := os.MkdirTemp("", "link")
		require.NoError(t, err)
		t.Cleanup(func() {
			os.RemoveAll(linkDir)
		})

		// Reach the same directory through a symlink, as /var -> /private/var does.
		symlinkedRoot := filepath.Join(linkDir, "logs")
		err = os.Symlink(realRoot, symlinkedRoot)
		require.NoError(t, err)

		err = os.WriteFile(filepath.Join(realRoot, "app.log"), []byte("test"), 0644)
		require.NoError(t, err)

		assert.NoError(t, ValidateLogFilePath(filepath.Join(symlinkedRoot, "app.log"), symlinkedRoot))
		assert.NoError(t, ValidateLogFilePath(filepath.Join(symlinkedRoot, "future.log"), symlinkedRoot))

		assert.NoError(t, ValidateLogFilePath(filepath.Join(realRoot, "app.log"), symlinkedRoot))
		assert.NoError(t, ValidateLogFilePath(filepath.Join(symlinkedRoot, "app.log"), realRoot))
	})
}

// deliveryTargetJSON is an advanced logging config whose only target is bound to the
// audit-delivery level.
var deliveryTargetJSON = json.RawMessage(`{"my-delivery":{"type":"file","format":"json","levels":[{"id":104,"name":"audit-delivery"}],"options":{"filename":"delivery.log"}}}`)

// noneAuditTargetJSON binds audit-api and audit-delivery to a target of type "none", which
// logr never builds.
const noneAuditTargetJSON = `{"a":{"type":"none","levels":[{"id":100,"name":"audit-api"},{"id":104,"name":"audit-delivery"}]}}`

func setAdditionalAuditTargets(t *testing.T, value string) {
	t.Helper()
	t.Setenv(AdditionalAuditTargetsEnv, value)
}

func TestIsAuditLoggingActive(t *testing.T) {
	auditTargetJSON := json.RawMessage(`{"my-audit":{"type":"file","format":"json","levels":[{"id":100,"name":"audit-api"}],"options":{"filename":"audit.log"}}}`)
	stdTargetJSON := json.RawMessage(`{"my-log":{"type":"file","format":"json","levels":[{"id":4,"name":"info"}],"options":{"filename":"info.log"}}}`)
	malformedJSON := json.RawMessage(`{not valid json`)

	tests := []struct {
		name                 string
		fileEnabled          bool
		fileName             string
		advancedLoggingJSON  json.RawMessage
		additionalTargets    string
		allowAdvancedLogging bool
		expected             bool
	}{
		{
			name:                 "A - file audit enabled (license independent)",
			fileEnabled:          true,
			fileName:             "audit.log",
			allowAdvancedLogging: false,
			expected:             true,
		},
		{
			name:                 "B - advanced audit target, licensed",
			fileEnabled:          false,
			advancedLoggingJSON:  auditTargetJSON,
			allowAdvancedLogging: true,
			expected:             true,
		},
		{
			name:                 "B - advanced audit target, unlicensed",
			fileEnabled:          false,
			advancedLoggingJSON:  auditTargetJSON,
			allowAdvancedLogging: false,
			expected:             false,
		},
		{
			name:                 "C - valid advanced config, no audit level",
			fileEnabled:          false,
			advancedLoggingJSON:  stdTargetJSON,
			allowAdvancedLogging: true,
			expected:             false,
		},
		{
			name:                 "D - nothing configured",
			fileEnabled:          false,
			allowAdvancedLogging: true,
			expected:             false,
		},
		{
			name:                 "malformed advanced JSON",
			fileEnabled:          false,
			advancedLoggingJSON:  malformedJSON,
			allowAdvancedLogging: true,
			expected:             false,
		},
		{
			// audit-delivery is in MLvlAuditAll but not in the basic audit file target, so
			// a delivery-only config is not general audit logging.
			name:                 "advanced target bound only to audit-delivery",
			fileEnabled:          false,
			advancedLoggingJSON:  deliveryTargetJSON,
			allowAdvancedLogging: true,
			expected:             false,
		},
		{
			// configureAudit applies env var targets regardless of license.
			name:                 "env var audit target, unlicensed",
			fileEnabled:          false,
			additionalTargets:    string(auditTargetJSON),
			allowAdvancedLogging: false,
			expected:             true,
		},
		{
			name:                 "env var audit target merged with non-audit advanced config",
			fileEnabled:          false,
			advancedLoggingJSON:  stdTargetJSON,
			additionalTargets:    string(auditTargetJSON),
			allowAdvancedLogging: true,
			expected:             true,
		},
		{
			// Like configureAudit, an env var target replaces the advanced target of the same name.
			name:                 "env var target overrides same-named advanced audit target",
			fileEnabled:          false,
			advancedLoggingJSON:  auditTargetJSON,
			additionalTargets:    `{"my-audit":{"type":"file","format":"json","levels":[{"id":4,"name":"info"}],"options":{"filename":"audit.log"}}}`,
			allowAdvancedLogging: true,
			expected:             false,
		},
		{
			name:                 "env var target with no audit level",
			fileEnabled:          false,
			additionalTargets:    string(stdTargetJSON),
			allowAdvancedLogging: true,
			expected:             false,
		},
		{
			name:                 "env var target bound only to audit-delivery",
			fileEnabled:          false,
			additionalTargets:    string(deliveryTargetJSON),
			allowAdvancedLogging: true,
			expected:             false,
		},
		{
			name:                 "malformed env var JSON",
			fileEnabled:          false,
			additionalTargets:    string(malformedJSON),
			allowAdvancedLogging: true,
			expected:             false,
		},
		{
			// configureAudit returns before Configure when additional JSON is malformed,
			// so a valid licensed advanced target is never applied either.
			name:                 "malformed env var JSON with valid licensed advanced target",
			fileEnabled:          false,
			advancedLoggingJSON:  auditTargetJSON,
			additionalTargets:    string(malformedJSON),
			allowAdvancedLogging: true,
			expected:             false,
		},
		{
			// The basic _defAudit target is dropped too when configureAudit fails.
			name:                 "malformed env var JSON with file audit enabled",
			fileEnabled:          true,
			fileName:             "audit.log",
			additionalTargets:    string(malformedJSON),
			allowAdvancedLogging: false,
			expected:             false,
		},
		{
			name:                 "env var target of unknown type",
			fileEnabled:          false,
			additionalTargets:    `{"my-audit":{"type":"bogus","format":"json","levels":[{"id":100,"name":"audit-api"}]}}`,
			allowAdvancedLogging: false,
			expected:             false,
		},
		{
			// An invalid env var target fails configureAudit as a whole, dropping _defAudit.
			name:                 "env var target of unknown type with file audit enabled",
			fileEnabled:          true,
			fileName:             "audit.log",
			additionalTargets:    `{"my-audit":{"type":"bogus","format":"json","levels":[{"id":100,"name":"audit-api"}]}}`,
			allowAdvancedLogging: false,
			expected:             false,
		},
		{
			name:                 "env var target overrides _defAudit with no audit level",
			fileEnabled:          true,
			fileName:             "audit.log",
			additionalTargets:    `{"_defAudit":{"type":"file","format":"json","levels":[{"id":4,"name":"info"}],"options":{"filename":"audit.log"}}}`,
			allowAdvancedLogging: false,
			expected:             false,
		},
		{
			name:                 "env var target of type none",
			fileEnabled:          false,
			additionalTargets:    noneAuditTargetJSON,
			allowAdvancedLogging: false,
			expected:             false,
		},
		{
			name:                 "advanced target of type None, licensed",
			fileEnabled:          false,
			advancedLoggingJSON:  json.RawMessage(`{"a":{"type":"None","levels":[{"id":100,"name":"audit-api"}]}}`),
			allowAdvancedLogging: true,
			expected:             false,
		},
		{
			name:                 "env var target of type none overrides _defAudit",
			fileEnabled:          true,
			fileName:             "audit.log",
			additionalTargets:    `{"_defAudit":{"type":"none","levels":[{"id":100,"name":"audit-api"}]}}`,
			allowAdvancedLogging: false,
			expected:             false,
		},
		{
			name:                 "env var target of type none alongside file audit",
			fileEnabled:          true,
			fileName:             "audit.log",
			additionalTargets:    noneAuditTargetJSON,
			allowAdvancedLogging: false,
			expected:             true,
		},
		{
			name:                 "env var syslog target with missing host",
			fileEnabled:          false,
			additionalTargets:    `{"a":{"type":"syslog","format":"json","levels":[{"id":100,"name":"audit-api"}],"options":{"port":514}}}`,
			allowAdvancedLogging: false,
			expected:             false,
		},
		{
			name:                 "env var syslog target with no options",
			fileEnabled:          false,
			additionalTargets:    `{"a":{"type":"syslog","format":"json","levels":[{"id":100,"name":"audit-api"}]}}`,
			allowAdvancedLogging: false,
			expected:             false,
		},
		{
			name:                 "env var syslog target with TLS and default trust",
			fileEnabled:          false,
			additionalTargets:    `{"a":{"type":"syslog","format":"json","levels":[{"id":100,"name":"audit-api"}],"options":{"host":"localhost","port":514,"tls":true}}}`,
			allowAdvancedLogging: false,
			expected:             true,
		},
		{
			// The path is on the server's filesystem, which offline packet evaluation can't read.
			name:                 "env var syslog target with TLS and cert file path",
			fileEnabled:          false,
			additionalTargets:    `{"a":{"type":"syslog","format":"json","levels":[{"id":100,"name":"audit-api"}],"options":{"host":"localhost","port":514,"tls":true,"cert":"/nonexistent/mattermost/syslog-ca.pem"}}}`,
			allowAdvancedLogging: false,
			expected:             true,
		},
		{
			name:                 "env var syslog target with TLS and unparseable cert",
			fileEnabled:          false,
			additionalTargets:    `{"a":{"type":"syslog","format":"json","levels":[{"id":100,"name":"audit-api"}],"options":{"host":"localhost","port":514,"tls":true,"cert":"bm90IGEgY2VydA=="}}}`,
			allowAdvancedLogging: false,
			expected:             false,
		},
		{
			name:                 "env var syslog target with unknown format",
			fileEnabled:          false,
			additionalTargets:    `{"a":{"type":"syslog","format":"bogus","levels":[{"id":100,"name":"audit-api"}],"options":{"host":"localhost","port":514}}}`,
			allowAdvancedLogging: false,
			expected:             false,
		},
		{
			name:                 "env var console target",
			fileEnabled:          false,
			additionalTargets:    `{"a":{"type":"console","format":"plain","levels":[{"id":100,"name":"audit-api"}],"options":{"out":"stderr"}}}`,
			allowAdvancedLogging: false,
			expected:             true,
		},
		{
			name:                 "env var console target with invalid output",
			fileEnabled:          false,
			additionalTargets:    `{"a":{"type":"console","format":"plain","levels":[{"id":100,"name":"audit-api"}],"options":{"out":"stdlog"}}}`,
			allowAdvancedLogging: false,
			expected:             false,
		},
		{
			name:                 "env var file target with no filename",
			fileEnabled:          false,
			additionalTargets:    `{"a":{"type":"file","format":"json","levels":[{"id":100,"name":"audit-api"}],"options":{}}}`,
			allowAdvancedLogging: false,
			expected:             false,
		},
		{
			name:                 "env var tcp target",
			fileEnabled:          false,
			additionalTargets:    `{"a":{"type":"tcp","format":"gelf","levels":[{"id":100,"name":"audit-api"}],"options":{"ip":"127.0.0.1","port":5000}}}`,
			allowAdvancedLogging: false,
			expected:             true,
		},
		{
			name:                 "env var tcp target with missing port",
			fileEnabled:          false,
			additionalTargets:    `{"a":{"type":"tcp","format":"json","levels":[{"id":100,"name":"audit-api"}],"options":{"ip":"127.0.0.1"}}}`,
			allowAdvancedLogging: false,
			expected:             false,
		},
		{
			name:                 "env var target with malformed format options",
			fileEnabled:          false,
			additionalTargets:    `{"a":{"type":"file","format":"json","format_options":{"enable_caller":"yes"},"levels":[{"id":100,"name":"audit-api"}],"options":{"filename":"audit.log"}}}`,
			allowAdvancedLogging: false,
			expected:             false,
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			setAdditionalAuditTargets(t, tc.additionalTargets)

			auditSettings := model.ExperimentalAuditSettings{}
			auditSettings.SetDefaults()
			*auditSettings.FileEnabled = tc.fileEnabled
			*auditSettings.FileName = tc.fileName
			auditSettings.AdvancedLoggingJSON = tc.advancedLoggingJSON

			assert.Equal(t, tc.expected, IsAuditLoggingActive(auditSettings, tc.allowAdvancedLogging))
		})
	}
}

func TestAuditActivityChecksDoNotDialSyslog(t *testing.T) {
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	require.NoError(t, err)
	t.Cleanup(func() {
		_ = listener.Close()
	})

	var dials atomic.Int32
	go func() {
		for {
			conn, err := listener.Accept()
			if err != nil {
				return
			}
			dials.Add(1)
			_ = conn.Close()
		}
	}()

	port := listener.Addr().(*net.TCPAddr).Port
	setAdditionalAuditTargets(t, fmt.Sprintf(
		`{"a":{"type":"syslog","format":"json","levels":[{"id":100,"name":"audit-api"},{"id":104,"name":"audit-delivery"}],"options":{"host":"127.0.0.1","port":%d}}}`,
		port,
	))

	auditSettings := model.ExperimentalAuditSettings{}
	auditSettings.SetDefaults()
	*auditSettings.FileEnabled = false

	assert.True(t, IsAuditLoggingActive(auditSettings, false))

	// Give a stray dial time to be accepted before checking.
	time.Sleep(100 * time.Millisecond)
	assert.Zero(t, dials.Load(), "activity checks must not connect to the syslog server")
}

func TestAdditionalAuditConfig(t *testing.T) {
	t.Run("blank", func(t *testing.T) {
		setAdditionalAuditTargets(t, "  ")

		cfg, err := AdditionalAuditConfig()
		require.NoError(t, err)
		assert.Nil(t, cfg)
	})

	t.Run("valid targets", func(t *testing.T) {
		setAdditionalAuditTargets(t, string(deliveryTargetJSON))

		cfg, err := AdditionalAuditConfig()
		require.NoError(t, err)
		require.Contains(t, cfg, "my-delivery")
		assert.Equal(t, "file", cfg["my-delivery"].Type)
		assert.Equal(t, []mlog.Level{mlog.LvlAuditDelivery}, cfg["my-delivery"].Levels)
	})

	t.Run("malformed JSON", func(t *testing.T) {
		setAdditionalAuditTargets(t, `{not valid json`)

		_, err := AdditionalAuditConfig()
		assert.Error(t, err)
	})

	t.Run("reads the env var on each call", func(t *testing.T) {
		setAdditionalAuditTargets(t, string(deliveryTargetJSON))

		cfg, err := AdditionalAuditConfig()
		require.NoError(t, err)
		require.Contains(t, cfg, "my-delivery")

		setAdditionalAuditTargets(t, "")
		cfg, err = AdditionalAuditConfig()
		require.NoError(t, err)
		assert.Nil(t, cfg)
	})
}

func TestEffectiveAuditConfig(t *testing.T) {
	auditSettings := model.ExperimentalAuditSettings{}
	auditSettings.SetDefaults()
	*auditSettings.FileEnabled = true
	*auditSettings.FileName = "audit.log"

	t.Run("env var target replaces _defAudit", func(t *testing.T) {
		setAdditionalAuditTargets(t, `{"_defAudit":{"type":"file","format":"json","levels":[{"id":4,"name":"info"}],"options":{"filename":"audit.log"}}}`)

		cfg, err := EffectiveAuditConfig(auditSettings, nil)
		require.NoError(t, err)
		require.Contains(t, cfg, "_defAudit")
		require.Len(t, cfg["_defAudit"].Levels, 1)
		assert.Equal(t, mlog.LvlInfo.ID, cfg["_defAudit"].Levels[0].ID)
	})

	t.Run("malformed env var JSON", func(t *testing.T) {
		setAdditionalAuditTargets(t, `{not valid json`)

		_, err := EffectiveAuditConfig(auditSettings, nil)
		assert.ErrorContains(t, err, "invalid additional config for audit")
	})
}

func TestIsLogPathEnforcementEnabled(t *testing.T) {
	t.Run("nil config", func(t *testing.T) {
		assert.False(t, IsLogPathEnforcementEnabled(nil))
	})

	t.Run("nil feature flags", func(t *testing.T) {
		assert.False(t, IsLogPathEnforcementEnabled(&model.Config{}))
	})

	t.Run("flag off", func(t *testing.T) {
		cfg := &model.Config{FeatureFlags: &model.FeatureFlags{}}
		cfg.FeatureFlags.SetDefaults()
		assert.False(t, IsLogPathEnforcementEnabled(cfg))
	})

	t.Run("flag on", func(t *testing.T) {
		cfg := &model.Config{FeatureFlags: &model.FeatureFlags{EnforceLogPathRoot: true}}
		assert.True(t, IsLogPathEnforcementEnabled(cfg))
	})
}

func TestValidateLogPaths(t *testing.T) {
	// root and outside are siblings so that neither is a path prefix of the other
	base := t.TempDir()
	root := filepath.Join(base, "logs")
	require.NoError(t, os.MkdirAll(root, 0700))
	outside := filepath.Join(base, "evil")
	require.NoError(t, os.MkdirAll(outside, 0700))

	fileTargetJSON := func(name, path string) json.RawMessage {
		raw, err := json.Marshal(map[string]any{
			name: map[string]any{
				"type":    "file",
				"levels":  []map[string]any{{"id": 2, "name": "error"}},
				"options": map[string]any{"filename": path},
			},
		})
		require.NoError(t, err)
		return raw
	}

	// baseCfg returns a config whose every log path is inside root.
	baseCfg := func() *model.Config {
		cfg := &model.Config{}
		cfg.SetDefaults()
		cfg.LogSettings.EnableFile = new(true)
		cfg.LogSettings.FileLocation = new(root)
		cfg.ExperimentalAuditSettings.FileEnabled = new(false)
		cfg.ExperimentalAuditSettings.FileName = new(filepath.Join(root, "audit.log"))
		return cfg
	}

	t.Run("nil config", func(t *testing.T) {
		assert.NoError(t, ValidateLogPaths(nil, nil, root))
	})

	t.Run("clean config", func(t *testing.T) {
		cfg := baseCfg()
		cfg.ExperimentalAuditSettings.FileEnabled = new(true)
		cfg.LogSettings.AdvancedLoggingJSON = fileTargetJSON("ok", filepath.Join(root, "adv.log"))
		cfg.ExperimentalAuditSettings.AdvancedLoggingJSON = fileTargetJSON("ok-audit", filepath.Join(root, "adv-audit.log"))

		assert.NoError(t, ValidateLogPaths(cfg, nil, root))
	})

	t.Run("LogSettings.FileLocation outside root", func(t *testing.T) {
		cfg := baseCfg()
		cfg.LogSettings.FileLocation = new(outside)

		err := ValidateLogPaths(cfg, nil, root)
		require.Error(t, err)
		assert.Contains(t, err.Error(), "LogSettings.FileLocation")
		assert.Contains(t, err.Error(), GetLogFileLocation(outside))
		assert.Contains(t, err.Error(), "outside logging root")
	})

	t.Run("LogSettings.FileLocation skipped when EnableFile is false", func(t *testing.T) {
		cfg := baseCfg()
		cfg.LogSettings.EnableFile = new(false)
		cfg.LogSettings.FileLocation = new(outside)

		assert.NoError(t, ValidateLogPaths(cfg, nil, root))
	})

	t.Run("LogSettings.AdvancedLoggingJSON outside root", func(t *testing.T) {
		cfg := baseCfg()
		cfg.LogSettings.AdvancedLoggingJSON = fileTargetJSON("evil", filepath.Join(outside, "out.log"))

		err := ValidateLogPaths(cfg, nil, root)
		require.Error(t, err)
		assert.Contains(t, err.Error(), `LogSettings.AdvancedLoggingJSON target "evil"`)
		assert.Contains(t, err.Error(), filepath.Join(outside, "out.log"))
	})

	t.Run("AdvancedLoggingJSON file type is case-insensitive", func(t *testing.T) {
		// logr lowercases type before building targets; mixed case must still be enforced
		raw, err := json.Marshal(map[string]any{
			"evil": map[string]any{
				"type":    "File",
				"levels":  []map[string]any{{"id": 2, "name": "error"}},
				"options": map[string]any{"filename": filepath.Join(outside, "out.log")},
			},
		})
		require.NoError(t, err)

		cfg := baseCfg()
		cfg.LogSettings.AdvancedLoggingJSON = raw

		err = ValidateLogPaths(cfg, nil, root)
		require.Error(t, err)
		assert.Contains(t, err.Error(), `LogSettings.AdvancedLoggingJSON target "evil"`)
	})

	t.Run("ExperimentalAuditSettings.FileName outside root", func(t *testing.T) {
		cfg := baseCfg()
		cfg.ExperimentalAuditSettings.FileEnabled = new(true)
		cfg.ExperimentalAuditSettings.FileName = new(filepath.Join(outside, "audit.log"))

		err := ValidateLogPaths(cfg, nil, root)
		require.Error(t, err)
		assert.Contains(t, err.Error(), "ExperimentalAuditSettings.FileName")
		assert.Contains(t, err.Error(), filepath.Join(outside, "audit.log"))
	})

	t.Run("ExperimentalAuditSettings.FileName skipped when FileEnabled is false", func(t *testing.T) {
		cfg := baseCfg()
		cfg.ExperimentalAuditSettings.FileEnabled = new(false)
		cfg.ExperimentalAuditSettings.FileName = new(filepath.Join(outside, "audit.log"))

		assert.NoError(t, ValidateLogPaths(cfg, nil, root))
	})

	t.Run("ExperimentalAuditSettings.AdvancedLoggingJSON outside root", func(t *testing.T) {
		cfg := baseCfg()
		cfg.ExperimentalAuditSettings.AdvancedLoggingJSON = fileTargetJSON("evil-audit", filepath.Join(outside, "out.log"))

		err := ValidateLogPaths(cfg, nil, root)
		require.Error(t, err)
		assert.Contains(t, err.Error(), `ExperimentalAuditSettings.AdvancedLoggingJSON target "evil-audit"`)
	})

	t.Run("non-file targets are ignored", func(t *testing.T) {
		cfg := baseCfg()
		cfg.LogSettings.AdvancedLoggingJSON = json.RawMessage(`{"console": {"type": "console", "levels": [{"id": 2, "name": "error"}], "options": {"out": "stdout"}}}`)

		assert.NoError(t, ValidateLogPaths(cfg, nil, root))
	})

	t.Run("malformed AdvancedLoggingJSON is skipped", func(t *testing.T) {
		cfg := baseCfg()
		cfg.LogSettings.AdvancedLoggingJSON = json.RawMessage(`{"broken": `)
		cfg.ExperimentalAuditSettings.AdvancedLoggingJSON = json.RawMessage(`{"broken": `)

		assert.NoError(t, ValidateLogPaths(cfg, nil, root))
	})

	t.Run("reports the first offending field in config order", func(t *testing.T) {
		cfg := baseCfg()
		cfg.LogSettings.FileLocation = new(outside)
		cfg.LogSettings.AdvancedLoggingJSON = fileTargetJSON("evil", filepath.Join(outside, "out.log"))
		cfg.ExperimentalAuditSettings.FileEnabled = new(true)
		cfg.ExperimentalAuditSettings.FileName = new(filepath.Join(outside, "audit.log"))

		err := ValidateLogPaths(cfg, nil, root)
		require.Error(t, err)
		assert.Contains(t, err.Error(), "LogSettings.FileLocation")
	})

	t.Run("reports a deterministic target when several in one section are bad", func(t *testing.T) {
		raw, err := json.Marshal(map[string]any{
			"zeta":  map[string]any{"type": "file", "levels": []map[string]any{{"id": 2, "name": "error"}}, "options": map[string]any{"filename": filepath.Join(outside, "z.log")}},
			"alpha": map[string]any{"type": "file", "levels": []map[string]any{{"id": 2, "name": "error"}}, "options": map[string]any{"filename": filepath.Join(outside, "a.log")}},
		})
		require.NoError(t, err)

		cfg := baseCfg()
		cfg.LogSettings.AdvancedLoggingJSON = raw

		for range 20 {
			err := ValidateLogPaths(cfg, nil, root)
			require.Error(t, err)
			assert.Contains(t, err.Error(), `target "alpha"`, "the alphabetically first bad target should always be reported")
		}
	})
}

func TestIsWithinDir(t *testing.T) {
	sep := string(filepath.Separator)
	dir := sep + "opt" + sep + "mattermost"

	assert.True(t, isWithinDir(dir, dir), "the directory itself is inside")
	assert.True(t, isWithinDir(dir+sep+"plugins"+sep+"x", dir))
	assert.False(t, isWithinDir(sep+"opt", dir), "a parent is outside")
	assert.False(t, isWithinDir(dir+"-other"+sep+"x", dir), "a sibling with a common prefix is outside")
	assert.False(t, isWithinDir(sep+"srv", dir))
}

func TestManagedDirs(t *testing.T) {
	newCfg := func(plugins, client, data string) *model.Config {
		cfg := &model.Config{}
		cfg.SetDefaults()
		cfg.PluginSettings.Directory = new(plugins)
		cfg.PluginSettings.ClientDirectory = new(client)
		cfg.FileSettings.Directory = new(data)
		return cfg
	}

	t.Run("failed lookups add nothing", func(t *testing.T) {
		assert.Empty(t, foundDir("./", false))
		assert.Equal(t, "/x", foundDir("/x", true))
	})

	t.Run("empty settings add nothing", func(t *testing.T) {
		dirs := managedDirs(newCfg("", " ", ""), nil)
		assert.NotContains(t, dirs, "")
		assert.NotContains(t, dirs, " ")
	})

	t.Run("config and active directories contribute", func(t *testing.T) {
		dirs := managedDirs(newCfg("/new/plugins", "/new/client", "/new/data"), []string{"/old/plugins", "/etc/mattermost"})
		assert.Subset(t, dirs, []string{"/new/plugins", "/new/client", "/new/data", "/old/plugins", "/etc/mattermost"})
	})

	t.Run("no active directories adds none", func(t *testing.T) {
		dirs := managedDirs(newCfg("/new/plugins", "/new/client", "/new/data"), nil)
		assert.Contains(t, dirs, "/new/plugins")
		assert.NotContains(t, dirs, "/old/plugins")
	})

	t.Run("export and compliance directories are managed", func(t *testing.T) {
		cfg := newCfg("/p", "/c", "/d")
		cfg.FileSettings.ExportDirectory = new("/export")
		cfg.ComplianceSettings.Directory = new("/compliance")
		assert.Subset(t, managedDirs(cfg, nil), []string{"/export", "/compliance"})
	})

	t.Run("nil config sets no directories", func(t *testing.T) {
		assert.Empty(t, ConfigurableManagedDirs(nil))
	})

	t.Run("executable directory is managed", func(t *testing.T) {
		exe, err := os.Executable()
		require.NoError(t, err)
		assert.Contains(t, managedDirs(newCfg("/p", "/c", "/d"), nil), filepath.Dir(exe))
	})

	t.Run("duplicates are removed", func(t *testing.T) {
		cfg := newCfg("/same", "/same", "/same")
		assert.Equal(t, 1, strings.Count(strings.Join(managedDirs(cfg, []string{"/same"}), "\n"), "/same"))
	})
}

func TestValidateLogPathsManagedDirs(t *testing.T) {
	// root is wide, like MM_LOG_PATH=/opt, and contains the plugin directory
	root := t.TempDir()
	pluginDir := filepath.Join(root, "mattermost", "plugins")
	logDir := filepath.Join(root, "mattermost", "logs")
	require.NoError(t, os.MkdirAll(pluginDir, 0700))
	require.NoError(t, os.MkdirAll(logDir, 0700))

	fileTargetJSON := func(path string) json.RawMessage {
		raw, err := json.Marshal(map[string]any{
			"t": map[string]any{
				"type":    "file",
				"levels":  []map[string]any{{"id": 2, "name": "error"}},
				"options": map[string]any{"filename": path},
			},
		})
		require.NoError(t, err)
		return raw
	}

	cfgWith := func(plugins string) *model.Config {
		cfg := &model.Config{}
		cfg.SetDefaults()
		cfg.LogSettings.EnableFile = new(true)
		cfg.LogSettings.FileLocation = new(logDir)
		cfg.ExperimentalAuditSettings.FileEnabled = new(false)
		cfg.PluginSettings.Directory = new(plugins)
		return cfg
	}

	pluginBinary := filepath.Join(pluginDir, "x", "plugin")

	t.Run("target outside managed directories is accepted", func(t *testing.T) {
		cfg := cfgWith(pluginDir)
		cfg.LogSettings.AdvancedLoggingJSON = fileTargetJSON(filepath.Join(logDir, "mattermost.log"))
		assert.NoError(t, ValidateLogPaths(cfg, nil, root))
	})

	t.Run("each field rejects a target inside the plugin directory", func(t *testing.T) {
		cases := map[string]func(*model.Config){
			"LogSettings.FileLocation": func(cfg *model.Config) {
				cfg.LogSettings.FileLocation = new(pluginDir)
			},
			"LogSettings.AdvancedLoggingJSON": func(cfg *model.Config) {
				cfg.LogSettings.AdvancedLoggingJSON = fileTargetJSON(pluginBinary)
			},
			"ExperimentalAuditSettings.FileName": func(cfg *model.Config) {
				cfg.ExperimentalAuditSettings.FileEnabled = new(true)
				cfg.ExperimentalAuditSettings.FileName = new(pluginBinary)
			},
			"ExperimentalAuditSettings.AdvancedLoggingJSON": func(cfg *model.Config) {
				cfg.ExperimentalAuditSettings.AdvancedLoggingJSON = fileTargetJSON(pluginBinary)
			},
		}
		for field, mutate := range cases {
			t.Run(field, func(t *testing.T) {
				cfg := cfgWith(pluginDir)
				mutate(cfg)

				err := ValidateLogPaths(cfg, nil, root)
				require.Error(t, err)
				assert.Contains(t, err.Error(), field)
				assert.Contains(t, err.Error(), "inside server-managed directory")
				assert.Contains(t, err.Error(), pluginDir)
			})
		}
	})

	t.Run("target equal to a managed directory is rejected", func(t *testing.T) {
		cfg := cfgWith(pluginDir)
		cfg.LogSettings.AdvancedLoggingJSON = fileTargetJSON(pluginDir)
		assert.Error(t, ValidateLogPaths(cfg, nil, root))
	})

	t.Run("target inside an active plugin directory is rejected when the new config moves it", func(t *testing.T) {
		newCfg := cfgWith(filepath.Join(root, "elsewhere"))
		newCfg.LogSettings.AdvancedLoggingJSON = fileTargetJSON(pluginBinary)

		assert.NoError(t, ValidateLogPaths(newCfg, nil, root))
		assert.Error(t, ValidateLogPaths(newCfg, []string{pluginDir}, root))
	})

	t.Run("target inside the new plugin directory is rejected when the active directories differ", func(t *testing.T) {
		newCfg := cfgWith(pluginDir)
		newCfg.LogSettings.AdvancedLoggingJSON = fileTargetJSON(pluginBinary)

		assert.Error(t, ValidateLogPaths(newCfg, []string{filepath.Join(root, "elsewhere")}, root))
	})

	t.Run("compliance directory is managed", func(t *testing.T) {
		complianceDir := filepath.Join(root, "mattermost", "compliance")
		cfg := cfgWith(pluginDir)
		cfg.ComplianceSettings.Directory = new(complianceDir)
		cfg.LogSettings.AdvancedLoggingJSON = fileTargetJSON(filepath.Join(complianceDir, "compliance", "export.zip"))
		assert.Error(t, ValidateLogPaths(cfg, nil, root))
	})

	t.Run("data directory is managed", func(t *testing.T) {
		dataDir := filepath.Join(root, "mattermost", "data")
		cfg := cfgWith(pluginDir)
		cfg.FileSettings.Directory = new(dataDir)
		cfg.LogSettings.AdvancedLoggingJSON = fileTargetJSON(filepath.Join(dataDir, "out.log"))
		assert.Error(t, ValidateLogPaths(cfg, nil, root))
	})

	t.Run("managed directory containing the logging root is skipped", func(t *testing.T) {
		cfg := cfgWith(root)
		cfg.LogSettings.AdvancedLoggingJSON = fileTargetJSON(filepath.Join(logDir, "adv.log"))
		assert.NoError(t, ValidateLogPaths(cfg, nil, root))
	})

	t.Run("managed directory equal to the logging root is skipped", func(t *testing.T) {
		cfg := cfgWith(logDir)
		cfg.LogSettings.AdvancedLoggingJSON = fileTargetJSON(filepath.Join(logDir, "adv.log"))
		assert.NoError(t, ValidateLogPaths(cfg, nil, logDir))
	})

	t.Run("target reaching the plugin directory through a symlink is rejected", func(t *testing.T) {
		link := filepath.Join(logDir, "link")
		if err := os.Symlink(pluginDir, link); err != nil {
			t.Skipf("symlinks unavailable: %v", err)
		}
		// the link lives inside root, so only the managed-directory check can reject it
		cfg := cfgWith(pluginDir)
		cfg.LogSettings.AdvancedLoggingJSON = fileTargetJSON(filepath.Join(link, "x", "plugin"))

		err := ValidateLogPaths(cfg, nil, root)
		require.Error(t, err)
		assert.Contains(t, err.Error(), "inside server-managed directory")
	})

	t.Run("managed directory behind a symlink is resolved", func(t *testing.T) {
		link := filepath.Join(root, "plugins-link")
		if err := os.Symlink(pluginDir, link); err != nil {
			t.Skipf("symlinks unavailable: %v", err)
		}
		cfg := cfgWith(link)
		cfg.LogSettings.AdvancedLoggingJSON = fileTargetJSON(pluginBinary)
		assert.Error(t, ValidateLogPaths(cfg, nil, root))
	})

	t.Run("relative managed directory is made absolute", func(t *testing.T) {
		wd, err := os.Getwd()
		require.NoError(t, err)

		cfg := cfgWith("./plugins")
		cfg.LogSettings.EnableFile = new(false)
		cfg.LogSettings.AdvancedLoggingJSON = fileTargetJSON(filepath.Join(wd, "plugins", "x", "plugin"))

		err = ValidateLogPaths(cfg, nil, wd)
		require.Error(t, err)
		assert.Contains(t, err.Error(), "inside server-managed directory")
	})
}

func TestValidateLogFilePathSymlinkResolution(t *testing.T) {
	t.Run("accepts an existing file under a symlinked root", func(t *testing.T) {
		base := t.TempDir()

		realRoot := filepath.Join(base, "real-logs")
		require.NoError(t, os.MkdirAll(realRoot, 0700))

		linkedRoot := filepath.Join(base, "linked-logs")
		require.NoError(t, os.Symlink(realRoot, linkedRoot))

		logFile := filepath.Join(realRoot, "mattermost.log")
		require.NoError(t, os.WriteFile(logFile, []byte("ok"), 0600))

		// the root is reached through the symlink, the file through the real path
		assert.NoError(t, ValidateLogFilePath(logFile, linkedRoot))
		// ...and the other way around
		assert.NoError(t, ValidateLogFilePath(filepath.Join(linkedRoot, "mattermost.log"), realRoot))
	})

	t.Run("rejects a not-yet-created file whose parent symlinks out of the root", func(t *testing.T) {
		base := t.TempDir()

		root := filepath.Join(base, "logs")
		require.NoError(t, os.MkdirAll(root, 0700))
		outside := filepath.Join(base, "evil")
		require.NoError(t, os.MkdirAll(outside, 0700))

		// a symlink inside the root pointing out of it
		require.NoError(t, os.Symlink(outside, filepath.Join(root, "escape")))

		// the file does not exist yet, so only its parent can be resolved
		err := ValidateLogFilePath(filepath.Join(root, "escape", "out.log"), root)
		require.Error(t, err)
		assert.Contains(t, err.Error(), "outside logging root")
	})

	t.Run("accepts a not-yet-created file in a not-yet-created subdirectory of the root", func(t *testing.T) {
		base := t.TempDir()

		root := filepath.Join(base, "logs")
		require.NoError(t, os.MkdirAll(root, 0700))

		assert.NoError(t, ValidateLogFilePath(filepath.Join(root, "nested", "deeper", "out.log"), root))
	})

	t.Run("rejects a path outside a root that does not exist yet", func(t *testing.T) {
		base := t.TempDir()

		err := ValidateLogFilePath(filepath.Join(base, "evil", "out.log"), filepath.Join(base, "missing-root"))
		require.Error(t, err)
		assert.Contains(t, err.Error(), "outside logging root")
	})
}

func TestRemoveDuplicateFileTargets(t *testing.T) {
	fileTarget := func(t *testing.T, filename string) mlog.TargetCfg {
		t.Helper()
		opts, err := json.Marshal(map[string]any{"filename": filename})
		require.NoError(t, err)
		return mlog.TargetCfg{Type: "file", Format: "json", Levels: []mlog.Level{mlog.LvlError}, Options: opts}
	}

	// appLoggerCfg builds the app logger's targets the way the server does, with the default
	// file target writing to dir/mattermost.log and adv as the advanced logging config.
	appLoggerCfg := func(t *testing.T, enableFile bool, dir string, adv mlog.LoggerConfiguration) mlog.LoggerConfiguration {
		t.Helper()
		settings := model.LogSettings{}
		settings.SetDefaults()
		settings.EnableConsole = new(false)
		settings.EnableFile = new(enableFile)
		settings.FileLocation = new(dir)

		var src LogConfigSrc
		if adv != nil {
			raw, err := json.Marshal(adv)
			require.NoError(t, err)
			src, err = newJSONSrc(raw)
			require.NoError(t, err)
		}
		cfg, err := MloggerConfigFromLoggerConfig(&settings, src, GetLogFileLocation)
		require.NoError(t, err)
		return cfg
	}

	auditLoggerCfg := func(t *testing.T, fileName string, adv mlog.LoggerConfiguration) mlog.LoggerConfiguration {
		t.Helper()
		settings := model.ExperimentalAuditSettings{}
		settings.SetDefaults()
		settings.FileEnabled = new(fileName != "")
		settings.FileName = new(fileName)

		var src LogConfigSrc
		if adv != nil {
			raw, err := json.Marshal(adv)
			require.NoError(t, err)
			src, err = newJSONSrc(raw)
			require.NoError(t, err)
		}
		cfg, err := EffectiveAuditConfig(settings, src)
		require.NoError(t, err)
		return cfg
	}

	app := func(cfg mlog.LoggerConfiguration) NamedLoggerConfig {
		return NamedLoggerConfig{Name: AppLoggerName, Cfg: cfg}
	}
	audit := func(cfg mlog.LoggerConfiguration) NamedLoggerConfig {
		return NamedLoggerConfig{Name: AuditLoggerName, Cfg: cfg}
	}

	t.Run("default file target alone is kept", func(t *testing.T) {
		cfg := appLoggerCfg(t, true, t.TempDir(), nil)

		assert.Empty(t, RemoveDuplicateFileTargets(app(cfg)))
		assert.Contains(t, cfg, defFileTargetName)
	})

	t.Run("advanced target on mattermost.log is kept when the default file target is off", func(t *testing.T) {
		dir := t.TempDir()
		cfg := appLoggerCfg(t, false, dir, mlog.LoggerConfiguration{
			"main": fileTarget(t, filepath.Join(dir, LogFilename)),
		})

		assert.Empty(t, RemoveDuplicateFileTargets(app(cfg)))
		assert.Contains(t, cfg, "main")
	})

	t.Run("targets on different files are all kept", func(t *testing.T) {
		dir := t.TempDir()
		appCfg := appLoggerCfg(t, true, dir, mlog.LoggerConfiguration{
			"other": fileTarget(t, filepath.Join(dir, "other.log")),
		})
		auditCfg := auditLoggerCfg(t, filepath.Join(dir, "audit.log"), nil)

		assert.Empty(t, RemoveDuplicateFileTargets(app(appCfg), audit(auditCfg)))
		assert.Len(t, appCfg, 2)
		assert.Len(t, auditCfg, 1)
	})

	t.Run("advanced target on the default file is removed and the default kept", func(t *testing.T) {
		dir := t.TempDir()
		logFile := filepath.Join(dir, LogFilename)
		cfg := appLoggerCfg(t, true, dir, mlog.LoggerConfiguration{
			// sorts before _defFile, so the default must win by being the basic target
			"Adv": fileTarget(t, logFile),
		})

		removed := RemoveDuplicateFileTargets(app(cfg))

		require.Len(t, removed, 1)
		assert.Equal(t, DuplicateFileTarget{
			Logger:     AppLoggerName,
			Target:     "Adv",
			Filename:   logFile,
			KeptLogger: AppLoggerName,
			KeptTarget: defFileTargetName,
		}, removed[0])
		assert.Contains(t, cfg, defFileTargetName)
		assert.NotContains(t, cfg, "Adv")
	})

	t.Run("relative path matches the absolute default", func(t *testing.T) {
		wd, err := os.Getwd()
		require.NoError(t, err)
		dir, err := os.MkdirTemp(wd, "dup-logs-")
		require.NoError(t, err)
		t.Cleanup(func() { os.RemoveAll(dir) })

		rel, err := filepath.Rel(wd, filepath.Join(dir, LogFilename))
		require.NoError(t, err)
		cfg := appLoggerCfg(t, true, dir, mlog.LoggerConfiguration{
			"relative": fileTarget(t, "./"+rel),
		})

		removed := RemoveDuplicateFileTargets(app(cfg))

		require.Len(t, removed, 1)
		assert.Equal(t, "relative", removed[0].Target)
	})

	t.Run("not-yet-created file through a symlinked directory is a duplicate", func(t *testing.T) {
		dir := t.TempDir()
		link := filepath.Join(t.TempDir(), "link")
		require.NoError(t, os.Symlink(dir, link))

		cfg := appLoggerCfg(t, true, dir, mlog.LoggerConfiguration{
			"via-link": fileTarget(t, filepath.Join(link, LogFilename)),
		})
		_, statErr := os.Stat(filepath.Join(dir, LogFilename))
		require.True(t, os.IsNotExist(statErr))

		removed := RemoveDuplicateFileTargets(app(cfg))

		require.Len(t, removed, 1)
		assert.Equal(t, "via-link", removed[0].Target)
	})

	t.Run("existing file reached through a symlink is a duplicate", func(t *testing.T) {
		dir := t.TempDir()
		logFile := filepath.Join(dir, LogFilename)
		require.NoError(t, os.WriteFile(logFile, nil, 0600))
		link := filepath.Join(dir, "current.log")
		require.NoError(t, os.Symlink(logFile, link))

		cfg := appLoggerCfg(t, true, dir, mlog.LoggerConfiguration{
			"symlink": fileTarget(t, link),
		})

		removed := RemoveDuplicateFileTargets(app(cfg))

		require.Len(t, removed, 1)
		assert.Equal(t, "symlink", removed[0].Target)
	})

	t.Run("hard link to an existing file is a duplicate", func(t *testing.T) {
		dir := t.TempDir()
		logFile := filepath.Join(dir, LogFilename)
		require.NoError(t, os.WriteFile(logFile, nil, 0600))
		hardLink := filepath.Join(dir, "hard.log")
		require.NoError(t, os.Link(logFile, hardLink))

		cfg := appLoggerCfg(t, true, dir, mlog.LoggerConfiguration{
			"hardlink": fileTarget(t, hardLink),
		})

		removed := RemoveDuplicateFileTargets(app(cfg))

		require.Len(t, removed, 1)
		assert.Equal(t, "hardlink", removed[0].Target)
	})

	t.Run("audit file on the app log file is removed from the audit logger", func(t *testing.T) {
		dir := t.TempDir()
		appCfg := appLoggerCfg(t, true, dir, nil)
		auditCfg := auditLoggerCfg(t, filepath.Join(dir, LogFilename), nil)

		removed := RemoveDuplicateFileTargets(app(appCfg), audit(auditCfg))

		require.Len(t, removed, 1)
		assert.Equal(t, AuditLoggerName, removed[0].Logger)
		assert.Equal(t, defAuditTargetName, removed[0].Target)
		assert.Equal(t, AppLoggerName, removed[0].KeptLogger)
		assert.Equal(t, defFileTargetName, removed[0].KeptTarget)
		assert.Contains(t, appCfg, defFileTargetName)
		assert.Empty(t, auditCfg)
	})

	t.Run("advanced audit target on the default audit file is removed", func(t *testing.T) {
		dir := t.TempDir()
		auditFile := filepath.Join(dir, "audit.log")
		auditCfg := auditLoggerCfg(t, auditFile, mlog.LoggerConfiguration{
			"adv-audit": fileTarget(t, auditFile),
		})

		removed := RemoveDuplicateFileTargets(app(appLoggerCfg(t, true, dir, nil)), audit(auditCfg))

		require.Len(t, removed, 1)
		assert.Equal(t, "adv-audit", removed[0].Target)
		assert.Contains(t, auditCfg, defAuditTargetName)
	})

	t.Run("advanced targets sharing a file keep the first by name", func(t *testing.T) {
		dir := t.TempDir()
		shared := filepath.Join(dir, "shared.log")
		cfg := appLoggerCfg(t, false, dir, mlog.LoggerConfiguration{
			"b": fileTarget(t, shared),
			"a": fileTarget(t, shared),
			"c": fileTarget(t, shared),
		})

		removed := RemoveDuplicateFileTargets(app(cfg))

		require.Len(t, removed, 2)
		assert.Equal(t, "b", removed[0].Target)
		assert.Equal(t, "c", removed[1].Target)
		assert.Equal(t, "a", removed[0].KeptTarget)
		assert.Equal(t, "a", removed[1].KeptTarget)
		assert.Equal(t, []string{"a"}, slices.Collect(maps.Keys(cfg)))
	})

	t.Run("file type is matched case-insensitively", func(t *testing.T) {
		dir := t.TempDir()
		target := fileTarget(t, filepath.Join(dir, LogFilename))
		target.Type = "FILE"
		cfg := appLoggerCfg(t, true, dir, mlog.LoggerConfiguration{"upper": target})

		removed := RemoveDuplicateFileTargets(app(cfg))

		require.Len(t, removed, 1)
		assert.Equal(t, "upper", removed[0].Target)
	})

	t.Run("targets that are not files are ignored", func(t *testing.T) {
		dir := t.TempDir()
		console := mlog.TargetCfg{Type: "console", Options: json.RawMessage(`{"out": "stdout"}`), Levels: []mlog.Level{mlog.LvlError}}
		cfg := appLoggerCfg(t, true, dir, mlog.LoggerConfiguration{"console-1": console, "console-2": console})

		assert.Empty(t, RemoveDuplicateFileTargets(app(cfg)))
		assert.Len(t, cfg, 3)
	})
}

func TestResolveLogFileKeepsSymlinkOrderBeforeDotDot(t *testing.T) {
	root, err := filepath.EvalSymlinks(t.TempDir())
	require.NoError(t, err)

	deep := filepath.Join(root, "sub", "deep")
	require.NoError(t, os.MkdirAll(deep, 0o755))
	if err := os.Symlink(deep, filepath.Join(root, "link")); err != nil {
		t.Skipf("symlinks unavailable: %v", err)
	}

	viaLink := filepath.Join(root, "link") + string(filepath.Separator) + ".." + string(filepath.Separator) + "app.log"

	assert.Equal(t, filepath.Join(root, "sub", "app.log"), resolveLogFile(viaLink).path)
	assert.True(t, resolveLogFile(viaLink).same(resolveLogFile(filepath.Join(root, "sub", "app.log"))))
	assert.False(t, resolveLogFile(viaLink).same(resolveLogFile(filepath.Join(root, "app.log"))))
}
