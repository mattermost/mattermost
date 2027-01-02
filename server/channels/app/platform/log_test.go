// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

package platform

import (
	"bytes"
	"encoding/json"
	"fmt"
	"os"
	"path"
	"strings"
	"testing"

	"github.com/mattermost/mattermost/server/public/model"
	"github.com/mattermost/mattermost/server/public/shared/mlog"
	"github.com/mattermost/mattermost/server/public/shared/request"
	"github.com/mattermost/mattermost/server/v8/channels/testlib"
	"github.com/mattermost/mattermost/server/v8/config"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestGetMattermostLog(t *testing.T) {
	t.Skip("Skipped due to flakiness — tracked in https://mattermost.atlassian.net/browse/MM-70639")
	mainHelper.Parallel(t)

	th := Setup(t)

	// disable mattermost log file setting in config so we should get an warning
	th.Service.UpdateConfig(func(cfg *model.Config) {
		*cfg.LogSettings.EnableFile = false
	})

	fileData, err := th.Service.GetLogFile(th.Context)
	assert.Nil(t, fileData)
	assert.ErrorContains(t, err, "Unable to retrieve mattermost logs because LogSettings.EnableFile is set to false")

	dir, err := os.MkdirTemp("", "")
	require.NoError(t, err)
	t.Cleanup(func() {
		// MM-62438: Disable file target before cleaning up
		// to avoid a race between removing the directory and the file
		// getting written again.
		th.Service.UpdateConfig(func(cfg *model.Config) {
			*cfg.LogSettings.EnableFile = false
		})
		th.Service.Logger().Flush()

		err = os.RemoveAll(dir)
		assert.NoError(t, err)
	})

	// Override log root path to allow log file reads from our temp directory
	th.Service.SetLogRootPathOverride(dir)

	// Enable log file but point to an empty directory to get an error trying to read the file.
	// FileLevel "fatal" stops the file target from ever creating mattermost.log, which would
	// otherwise defeat the missing-file assertion below (MM-70639).
	th.Service.UpdateConfig(func(cfg *model.Config) {
		*cfg.LogSettings.EnableFile = true
		*cfg.LogSettings.FileLocation = dir
		*cfg.LogSettings.FileLevel = "fatal"
	})

	logLocation := config.GetLogFileLocation(dir)

	// There is no mattermost.log file yet, so this fails
	fileData, err = th.Service.GetLogFile(th.Context)
	assert.Nil(t, fileData)
	assert.ErrorContains(t, err, "failed read mattermost log file at path "+logLocation)

	// Happy path where we get a log file and no warning
	d1 := []byte("hello\ngo\n")
	err = os.WriteFile(logLocation, d1, 0777)
	require.NoError(t, err)

	fileData, err = th.Service.GetLogFile(th.Context)
	require.NoError(t, err)
	require.NotNil(t, fileData)
	assert.Equal(t, "mattermost.log", fileData.Filename)
	assert.Positive(t, len(fileData.Body))

	// Test path validation: FileLocation outside MM_LOG_PATH should be blocked
	t.Run("path validation prevents reading files outside log directory", func(t *testing.T) {
		// Create a directory outside the allowed log root
		outsideDir, err := os.MkdirTemp("", "outside")
		require.NoError(t, err)
		t.Cleanup(func() {
			// MM-62438: stop the file target before removing temp dirs.
			th.Service.UpdateConfig(func(cfg *model.Config) {
				*cfg.LogSettings.EnableFile = false
				*cfg.LogSettings.FileLocation = dir
			})
			th.Service.Logger().Flush()
			err = os.RemoveAll(outsideDir)
			require.NoError(t, err)
		})

		// Create a file that would be read if validation fails
		outsideLogLocation := config.GetLogFileLocation(outsideDir)
		err = os.WriteFile(outsideLogLocation, []byte("secret data"), 0644)
		require.NoError(t, err)

		// Set FileLocation to the outside directory (log root override is still 'dir')
		th.Service.UpdateConfig(func(cfg *model.Config) {
			*cfg.LogSettings.FileLocation = outsideDir
		})
		th.Service.Logger().Flush()

		// Should be blocked by path validation
		fileData, err = th.Service.GetLogFile(th.Context)
		assert.Nil(t, fileData)
		assert.Error(t, err)
		assert.Contains(t, err.Error(), "outside allowed logging directory")
	})
}

// Covers PlatformService.validateLogFilePath (used by GetLogFile) without enabling
// file logging, which is the MM-70639 logger file-target race.
func TestValidateLogFilePathWithRootOverride(t *testing.T) {
	ps := &PlatformService{}

	logDir, err := os.MkdirTemp("", "logs")
	require.NoError(t, err)
	t.Cleanup(func() {
		require.NoError(t, os.RemoveAll(logDir))
	})
	ps.SetLogRootPathOverride(logDir)

	t.Run("allows path within override root", func(t *testing.T) {
		inRoot := path.Join(logDir, "mattermost.log")
		require.NoError(t, os.WriteFile(inRoot, []byte("ok"), 0644))
		assert.NoError(t, ps.validateLogFilePath(inRoot))
	})

	t.Run("rejects path outside override root", func(t *testing.T) {
		outsideDir, err := os.MkdirTemp("", "outside")
		require.NoError(t, err)
		t.Cleanup(func() {
			require.NoError(t, os.RemoveAll(outsideDir))
		})

		outsideFile := path.Join(outsideDir, "secret.log")
		require.NoError(t, os.WriteFile(outsideFile, []byte("secret"), 0644))

		err = ps.validateLogFilePath(outsideFile)
		require.Error(t, err)
		assert.Contains(t, err.Error(), "outside logging root")
	})
}

func TestGetLogsSkipSendPathValidation(t *testing.T) {
	mainHelper.Parallel(t)

	th := Setup(t)

	t.Run("path validation prevents reading files outside log directory", func(t *testing.T) {
		// Create a directory to use as the allowed log root
		logDir, err := os.MkdirTemp("", "logs")
		require.NoError(t, err)
		t.Cleanup(func() {
			err = os.RemoveAll(logDir)
			require.NoError(t, err)
		})

		// Override log root path to restrict log file access to logDir
		th.Service.SetLogRootPathOverride(logDir)

		// Create a directory outside the allowed log root
		outsideDir, err := os.MkdirTemp("", "outside")
		require.NoError(t, err)
		t.Cleanup(func() {
			// The file target must be gone first or a late record recreates mattermost.log mid-RemoveAll (MM-70918).
			th.Service.UpdateConfig(func(cfg *model.Config) {
				*cfg.LogSettings.EnableFile = false
			})
			th.Service.Logger().Flush()
			err = os.RemoveAll(outsideDir)
			require.NoError(t, err)
		})

		// Create a log file outside the allowed root that should not be readable
		outsideLogLocation := config.GetLogFileLocation(outsideDir)
		err = os.WriteFile(outsideLogLocation, []byte("secret data\n"), 0644)
		require.NoError(t, err)

		// Point FileLocation to the outside directory. FileLevel "fatal" keeps the file target
		// from writing into outsideDir; GetLogsSkipSend does not consult it.
		th.Service.UpdateConfig(func(cfg *model.Config) {
			*cfg.LogSettings.EnableFile = true
			*cfg.LogSettings.FileLocation = outsideDir
			*cfg.LogSettings.FileLevel = "fatal"
		})

		// Should be blocked by path validation
		lines, appErr := th.Service.GetLogsSkipSend(th.Context, 0, 10, &model.LogFilter{})
		assert.Nil(t, lines)
		require.NotNil(t, appErr)
		assert.Equal(t, "api.admin.file_read_error", appErr.Id)
	})
}

func TestGetAdvancedLogs(t *testing.T) {
	mainHelper.Parallel(t)

	th := Setup(t)

	t.Run("log messages from advanced logging settings get returned", func(t *testing.T) {
		dir, err := os.MkdirTemp("", "logs")
		require.NoError(t, err)
		t.Cleanup(func() {
			// Drop the file targets before removing dir so a late record cannot recreate std.log (MM-62438).
			th.Service.UpdateConfig(func(c *model.Config) {
				c.LogSettings.AdvancedLoggingJSON = nil
			})
			require.NoError(t, th.Service.Logger().Flush())
			th.Service.SetLogRootPathOverride("")

			err = os.RemoveAll(dir)
			require.NoError(t, err)
		})

		// Override log root path to allow advanced logging to write to our temp directory
		th.Service.SetLogRootPathOverride(dir)

		// Setup log files for each setting
		optLDAP := map[string]string{
			"filename": path.Join(dir, "ldap.log"),
		}
		dataLDAP, err := json.Marshal(optLDAP)
		require.NoError(t, err)

		optStd := map[string]string{
			"filename": path.Join(dir, "std.log"),
		}
		dataStd, err := json.Marshal(optStd)
		require.NoError(t, err)

		// LogSettings config
		logCfg := mlog.LoggerConfiguration{
			"ldap-file": mlog.TargetCfg{
				Type:   "file",
				Format: "json",
				Levels: []mlog.Level{
					mlog.LvlLDAPError,
					mlog.LvlLDAPWarn,
					mlog.LvlLDAPInfo,
					mlog.LvlLDAPDebug,
				},
				Options: dataLDAP,
			},
			"std": mlog.TargetCfg{
				Type:   "file",
				Format: "json",
				Levels: []mlog.Level{
					mlog.LvlError,
				},
				Options: dataStd,
			},
		}
		logCfgData, err := json.Marshal(logCfg)
		require.NoError(t, err)

		th.Service.UpdateConfig(func(c *model.Config) {
			c.LogSettings.AdvancedLoggingJSON = logCfgData
			// Audit logs are not testable as they are part of the server, not the platform
		})

		// Write some logs and ensure they're flushed
		logger := th.Service.Logger()

		logger.LogM([]mlog.Level{mlog.LvlLDAPInfo}, "Some LDAP info")
		logger.Error("Some Error")

		// Flush logger and wait a bit for filesystem
		err = logger.Flush()
		require.NoError(t, err)

		// Get and verify logs
		fileDatas, err := th.Service.GetAdvancedLogs(th.Context)
		require.NoError(t, err)
		for _, fd := range fileDatas {
			t.Log(fd.Filename)
		}
		require.Len(t, fileDatas, 2)

		// Helper to find file data by name
		findFile := func(name string) *model.FileData {
			for _, fd := range fileDatas {
				if fd.Filename == name {
					return fd
				}
			}
			return nil
		}

		// Check each log file
		ldapFile := findFile("ldap.log")
		require.NotNil(t, ldapFile)
		testlib.AssertLog(t, bytes.NewBuffer(ldapFile.Body), mlog.LvlLDAPInfo.Name, "Some LDAP info")

		stdFile := findFile("std.log")
		require.NotNil(t, stdFile)
		testlib.AssertLog(t, bytes.NewBuffer(stdFile.Body), mlog.LvlError.Name, "Some Error")
	})

	t.Run("No logs returned when AdvancedLoggingJSON is empty", func(t *testing.T) {
		// Confirm no logs get returned
		fileDatas, err := th.Service.GetAdvancedLogs(th.Context)
		require.NoError(t, err)
		require.Len(t, fileDatas, 0)
	})
}

func TestGetAdvancedLogsPathValidation(t *testing.T) {
	mainHelper.Parallel(t)

	// Isolated service so the live logger never targets these files (MM-62438).
	logDir, err := os.MkdirTemp("", "logs")
	require.NoError(t, err)
	t.Cleanup(func() {
		err = os.RemoveAll(logDir)
		require.NoError(t, err)
	})

	outsideDir, err := os.MkdirTemp("", "outside")
	require.NoError(t, err)
	t.Cleanup(func() {
		err = os.RemoveAll(outsideDir)
		require.NoError(t, err)
	})

	ps := newLogPathTestService(t, logDir, func(*model.Config) {})
	rctx := request.TestContext(t)

	setAdvancedLoggingJSON := func(data json.RawMessage) {
		cfg := ps.Config().Clone()
		cfg.LogSettings.AdvancedLoggingJSON = data
		_, _, setErr := ps.configStore.Set(cfg)
		require.NoError(t, setErr)
		require.JSONEq(t, string(data), string(ps.Config().LogSettings.AdvancedLoggingJSON))
	}

	secretFile := path.Join(outsideDir, "secret.txt")
	err = os.WriteFile(secretFile, []byte("secret data"), 0644)
	require.NoError(t, err)

	// Create a valid log file inside the log directory
	validLog := path.Join(logDir, "valid.log")
	err = os.WriteFile(validLog, []byte("valid log data"), 0644)
	require.NoError(t, err)

	// Test 1: Attempt to read file outside log directory using absolute path
	optOutside := map[string]string{
		"filename": secretFile,
	}
	dataOutside, err := json.Marshal(optOutside)
	require.NoError(t, err)

	logCfgOutside := mlog.LoggerConfiguration{
		"malicious": mlog.TargetCfg{
			Type:    "file",
			Format:  "json",
			Levels:  []mlog.Level{mlog.LvlError},
			Options: dataOutside,
		},
	}
	logCfgDataOutside, err := json.Marshal(logCfgOutside)
	require.NoError(t, err)

	setAdvancedLoggingJSON(logCfgDataOutside)

	fileDatas, err := ps.GetAdvancedLogs(rctx)
	// Should return error indicating path is outside allowed directory
	require.Error(t, err)
	require.Contains(t, err.Error(), "outside allowed logging directory")
	require.Len(t, fileDatas, 0)

	// Test 2: Attempt path traversal attack
	traversalPath := path.Join(logDir, "..", "..", "etc", "passwd")
	optTraversal := map[string]string{
		"filename": traversalPath,
	}
	dataTraversal, err := json.Marshal(optTraversal)
	require.NoError(t, err)

	logCfgTraversal := mlog.LoggerConfiguration{
		"traversal": mlog.TargetCfg{
			Type:    "file",
			Format:  "json",
			Levels:  []mlog.Level{mlog.LvlError},
			Options: dataTraversal,
		},
	}
	logCfgDataTraversal, err := json.Marshal(logCfgTraversal)
	require.NoError(t, err)

	setAdvancedLoggingJSON(logCfgDataTraversal)

	fileDatas, err = ps.GetAdvancedLogs(rctx)
	// Should return error for path traversal attempt
	require.Error(t, err)
	require.Contains(t, err.Error(), "outside")
	require.Len(t, fileDatas, 0)

	// Test 3: Valid path within log directory should work
	optValid := map[string]string{
		"filename": validLog,
	}
	dataValid, err := json.Marshal(optValid)
	require.NoError(t, err)

	logCfgValid := mlog.LoggerConfiguration{
		"valid": mlog.TargetCfg{
			Type:    "file",
			Format:  "json",
			Levels:  []mlog.Level{mlog.LvlError},
			Options: dataValid,
		},
	}
	logCfgDataValid, err := json.Marshal(logCfgValid)
	require.NoError(t, err)

	setAdvancedLoggingJSON(logCfgDataValid)

	fileDatas, err = ps.GetAdvancedLogs(rctx)
	require.NoError(t, err)
	require.Len(t, fileDatas, 1)
	require.Equal(t, "valid.log", fileDatas[0].Filename)
	require.Equal(t, []byte("valid log data"), fileDatas[0].Body)
}

// newLogPathTestService builds a minimal PlatformService backed by an in-memory config store,
// with its log root pinned to root so the test does not depend on MM_LOG_PATH.
func newLogPathTestService(t testing.TB, root string, mutate func(*model.Config)) *PlatformService {
	t.Helper()

	configStore := config.NewTestMemoryStore()
	// feature flag writes are dropped by the store unless read-only FF mode is disabled
	configStore.SetReadOnlyFF(false)

	cfg := configStore.Get().Clone()
	mutate(cfg)
	_, _, err := configStore.Set(cfg)
	require.NoError(t, err)

	ps := &PlatformService{configStore: configStore}
	ps.SetLogRootPathOverride(root)

	return ps
}

func TestInitLoggingLogPathEnforcement(t *testing.T) {
	// root and outside are siblings so neither is a path prefix of the other
	base := t.TempDir()
	root := path.Join(base, "logs")
	require.NoError(t, os.MkdirAll(root, 0700))
	outside := path.Join(base, "evil")
	require.NoError(t, os.MkdirAll(outside, 0700))

	outsideFile := path.Join(outside, "out.log")

	withOutOfRootTarget := func(enforce bool) func(*model.Config) {
		return func(cfg *model.Config) {
			*cfg.LogSettings.EnableFile = false
			*cfg.LogSettings.EnableConsole = false
			cfg.LogSettings.AdvancedLoggingJSON = json.RawMessage(`{"evil": {"type": "file", "format": "json", "levels": [{"id": 2, "name": "error"}], "options": {"filename": "` + outsideFile + `"}}}`)
			cfg.FeatureFlags.EnforceLogPathRoot = enforce
		}
	}

	t.Run("flag on aborts with an error and never opens the target", func(t *testing.T) {
		require.NoError(t, os.RemoveAll(outsideFile))

		ps := newLogPathTestService(t, root, withOutOfRootTarget(true))
		require.True(t, config.IsLogPathEnforcementEnabled(ps.Config()), "feature flag should have been persisted")

		err := ps.initLogging()
		require.Error(t, err)
		assert.Contains(t, err.Error(), "outside logging root")
		assert.Contains(t, err.Error(), outsideFile)

		_, statErr := os.Stat(outsideFile)
		assert.True(t, os.IsNotExist(statErr), "the out-of-root target must not be created")
	})

	t.Run("flag on leaves previously configured targets untouched", func(t *testing.T) {
		inRootFile := path.Join(root, "good.log")
		require.NoError(t, os.RemoveAll(inRootFile))

		ps := newLogPathTestService(t, root, func(cfg *model.Config) {
			*cfg.LogSettings.EnableFile = false
			*cfg.LogSettings.EnableConsole = false
			cfg.LogSettings.AdvancedLoggingJSON = json.RawMessage(`{"good": {"type": "file", "format": "json", "levels": [{"id": 2, "name": "error"}], "options": {"filename": "` + inRootFile + `"}}}`)
			cfg.FeatureFlags.EnforceLogPathRoot = true
		})
		require.NoError(t, ps.initLogging())

		// now swap in an out-of-root target and reconfigure, as a config reload would
		cfg := ps.Config().Clone()
		withOutOfRootTarget(true)(cfg)
		_, _, err := ps.configStore.Set(cfg)
		require.NoError(t, err)

		require.Error(t, ps.ReconfigureLogger())

		ps.logger.Error("still writing to the original target")
		ps.logger.Flush()

		contents, readErr := os.ReadFile(inRootFile)
		require.NoError(t, readErr, "the original in-root target should still be configured")
		assert.Contains(t, string(contents), "still writing to the original target")

		_, statErr := os.Stat(outsideFile)
		assert.True(t, os.IsNotExist(statErr), "the out-of-root target must not be created")
	})

	t.Run("flag off only warns", func(t *testing.T) {
		ps := newLogPathTestService(t, root, withOutOfRootTarget(false))
		require.False(t, config.IsLogPathEnforcementEnabled(ps.Config()))

		assert.NoError(t, ps.initLogging())
	})

	t.Run("flag on with all paths inside the root succeeds", func(t *testing.T) {
		ps := newLogPathTestService(t, root, func(cfg *model.Config) {
			*cfg.LogSettings.EnableFile = true
			*cfg.LogSettings.FileLocation = root
			*cfg.LogSettings.EnableConsole = false
			cfg.LogSettings.AdvancedLoggingJSON = json.RawMessage(`{"good": {"type": "file", "format": "json", "levels": [{"id": 2, "name": "error"}], "options": {"filename": "` + path.Join(root, "adv.log") + `"}}}`)
			cfg.FeatureFlags.EnforceLogPathRoot = true
		})

		assert.NoError(t, ps.initLogging())
	})

	t.Run("flag on rejects an out-of-root audit path", func(t *testing.T) {
		ps := newLogPathTestService(t, root, func(cfg *model.Config) {
			*cfg.LogSettings.EnableFile = false
			*cfg.LogSettings.EnableConsole = false
			*cfg.ExperimentalAuditSettings.FileEnabled = true
			*cfg.ExperimentalAuditSettings.FileName = path.Join(outside, "audit.log")
			cfg.FeatureFlags.EnforceLogPathRoot = true
		})

		err := ps.initLogging()
		require.Error(t, err)
		assert.Contains(t, err.Error(), "ExperimentalAuditSettings.FileName")
	})
}

func TestInitLoggingDuplicateFileTargets(t *testing.T) {
	root := t.TempDir()
	logFile := path.Join(root, config.LogFilename)

	// The advanced target reaches the default log file through a symlinked directory.
	link := path.Join(t.TempDir(), "link")
	require.NoError(t, os.Symlink(root, link))
	duplicateTarget := json.RawMessage(`{"dup": {"type": "file", "format": "json", "levels": [{"id": 4, "name": "info"}, {"id": 2, "name": "error"}], "options": {"filename": "` + path.Join(link, config.LogFilename) + `"}}}`)

	withDefaultFile := func(cfg *model.Config) {
		*cfg.LogSettings.EnableConsole = false
		*cfg.LogSettings.EnableFile = true
		*cfg.LogSettings.FileLocation = root
	}

	assertWrittenOnce := func(t *testing.T, ps *PlatformService, msg string) string {
		t.Helper()
		ps.logger.Info(msg)
		require.NoError(t, ps.logger.Flush())

		contents, err := os.ReadFile(logFile)
		require.NoError(t, err)
		assert.Equal(t, 1, strings.Count(string(contents), msg), "only one target may write to the log file")
		return string(contents)
	}

	t.Run("startup skips the duplicate and keeps the default file target", func(t *testing.T) {
		require.NoError(t, os.RemoveAll(logFile))
		ps := newLogPathTestService(t, root, func(cfg *model.Config) {
			withDefaultFile(cfg)
			cfg.LogSettings.AdvancedLoggingJSON = duplicateTarget
		})

		require.NoError(t, ps.initLogging())

		contents := assertWrittenOnce(t, ps, "written at startup")
		assert.Contains(t, contents, config.DuplicateFileTargetWarning)
		assert.Contains(t, contents, `LogSettings target \"dup\"`)
	})

	t.Run("reload skips a duplicate added since startup", func(t *testing.T) {
		require.NoError(t, os.RemoveAll(logFile))
		ps := newLogPathTestService(t, root, withDefaultFile)
		require.NoError(t, ps.initLogging())

		cfg := ps.Config().Clone()
		cfg.LogSettings.AdvancedLoggingJSON = duplicateTarget
		_, _, err := ps.configStore.Set(cfg)
		require.NoError(t, err)
		require.NoError(t, ps.ReconfigureLogger())

		assertWrittenOnce(t, ps, "written after reload")
	})

	t.Run("reload skips a target on the file the running audit logger writes to", func(t *testing.T) {
		require.NoError(t, os.RemoveAll(logFile))
		auditFile := path.Join(root, "audit.log")
		require.NoError(t, os.RemoveAll(auditFile))
		ps := newLogPathTestService(t, root, withDefaultFile)
		require.NoError(t, ps.initLogging())
		setRunningAuditFile(t, ps, auditFile)

		cfg := ps.Config().Clone()
		cfg.LogSettings.AdvancedLoggingJSON = json.RawMessage(`{"on-audit": {"type": "file", "format": "json", "levels": [{"id": 4, "name": "info"}], "options": {"filename": "` + auditFile + `"}}}`)
		_, _, err := ps.configStore.Set(cfg)
		require.NoError(t, err)
		require.NoError(t, ps.ReconfigureLogger())

		contents := assertWrittenOnce(t, ps, "written after reload")
		assert.Contains(t, contents, `LogSettings target \"on-audit\"`)
		assert.NoFileExists(t, auditFile, "the app logger must not write to the audit logger's file")
	})
}

func TestIsLogFilteredByDate(t *testing.T) {
	filter := &model.LogFilter{
		DateFrom: "2026-10-21 10:00:00.000 +00:00",
		DateTo:   "2026-10-21 11:00:00.000 +00:00",
	}

	for _, tc := range []struct {
		timestamp string
		filtered  bool
	}{
		{"2026-10-21 09:59:59.999 Z", true},
		{"2026-10-21 10:00:00.000 Z", false},
		{"2026-10-21 10:30:00.000 Z", false},
		{"2026-10-21 11:00:00.000 Z", false},
		{"2026-10-21 11:00:00.001 Z", true},
		{"2026-10-21 12:30:00.000 +02:00", false},
		{"2026-10-21 09:30:00.000 +02:00", true},
		{"not a timestamp", false},
	} {
		t.Run(tc.timestamp, func(t *testing.T) {
			entry := &model.LogEntry{Timestamp: tc.timestamp}
			assert.Equal(t, tc.filtered, isLogFilteredByDate(request.TestContext(t), filter, entry))
		})
	}
}

func TestIsLogFilteredBySearch(t *testing.T) {
	line := []byte(`{"timestamp":"2026-10-21 10:00:00.000 Z","level":"info","msg":"User Logged In","caller":"app/login.go:42","user_id":"abc123","count":7,"ok":true,"details":{"remote":"10.0.0.1"},"note":"say \"hi\" <b>","path":"C:\\Temp","query":{"n":12345678901234567}}`)

	for _, tc := range []struct {
		search   string
		filtered bool
	}{
		{"", false},
		{"user logged", false},
		{"USER LOGGED", false},
		{"login.go", false},
		{"ABC123", false},
		{"7", false},
		{"true", false},
		{"10.0.0.1", false},
		{`"remote"`, false},
		{`say "hi"`, false},
		{"<b>", false},
		{`c:\temp`, false},
		{`{"n":12345678901234567}`, false},
		{"missing", true},
		{`"missing"`, true},
		{`say "bye"`, true},
		{"<>", true},

		// level and timestamp are left out, and keys aren't values
		{"info", true},
		{"2026-10-21", true},
		{"user_id", true},
	} {
		t.Run(tc.search, func(t *testing.T) {
			search := newLogSearch(&model.LogFilter{Search: tc.search})
			assert.Equal(t, tc.filtered, isLogFilteredByContent(search, nil, line))
		})
	}

	t.Run("non-ASCII terms ignore case", func(t *testing.T) {
		line := []byte(`{"level":"info","msg":"Größe ÜBERSCHRITTEN"}`)
		assert.False(t, isLogFilteredByContent(newLogSearch(&model.LogFilter{Search: "überschritten"}), nil, line))
		assert.False(t, isLogFilteredByContent(newLogSearch(&model.LogFilter{Search: "GRÖßE"}), nil, line))
		assert.True(t, isLogFilteredByContent(newLogSearch(&model.LogFilter{Search: "äpfel"}), nil, line))
	})

	t.Run("characters that lowercase to ASCII match either way", func(t *testing.T) {
		line := []byte(`{"level":"info","msg":"Flight to İstanbul at 300 K"}`)
		for _, term := range []string{"İstanbul", "istanbul", "300 \u212a", "300 k"} {
			search := newLogSearch(&model.LogFilter{Search: term})
			assert.False(t, search.rejectsRaw(line), term)
			assert.False(t, isLogFilteredByContent(search, nil, line), term)
		}
	})

	t.Run("unparseable lines are filtered", func(t *testing.T) {
		assert.True(t, isLogFilteredByContent(newLogSearch(&model.LogFilter{Search: "plain"}), nil, []byte("plain text line")))
	})

	t.Run("no search keeps every line", func(t *testing.T) {
		assert.Nil(t, newLogSearch(nil))
		assert.Nil(t, newLogSearch(&model.LogFilter{}))
		assert.False(t, isLogFilteredByContent(nil, nil, []byte("plain text line")))
	})
}

func TestIsLogFilteredByFields(t *testing.T) {
	line := []byte(`{"timestamp":"2026-10-21 10:00:00.000 Z","level":"info","msg":"Webhook received","caller":"app/plugin_api.go:40","plugin_id":"github","count":7,"ok":true,"details":{"remote":"10.0.0.1"},"note":"say \"hi\""}`)

	for _, tc := range []struct {
		name     string
		fields   map[string][]string
		filtered bool
	}{
		{"matching value", map[string][]string{"plugin_id": {"github"}}, false},
		{"one of several values", map[string][]string{"plugin_id": {"jira", "github"}}, false},
		{"other value", map[string][]string{"plugin_id": {"jira"}}, true},
		{"values are exact", map[string][]string{"plugin_id": {"git"}}, true},
		{"values are case-sensitive", map[string][]string{"plugin_id": {"GitHub"}}, true},
		{"missing field", map[string][]string{"user_id": {"github"}}, true},
		{"every field must match", map[string][]string{"plugin_id": {"github"}, "msg": {"Webhook received"}}, false},
		{"one field failing filters", map[string][]string{"plugin_id": {"github"}, "msg": {"Other"}}, true},
		{"numbers compare as JSON", map[string][]string{"count": {"7"}}, false},
		{"booleans compare as JSON", map[string][]string{"ok": {"true"}}, false},
		{"objects compare as JSON", map[string][]string{"details": {`{"remote":"10.0.0.1"}`}}, false},
		{"nested fields aren't top-level", map[string][]string{"remote": {"10.0.0.1"}}, true},
		{"strings are decoded", map[string][]string{"note": {`say "hi"`}}, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			fields := newLogFields(&model.LogFilter{Fields: tc.fields})
			filtered := fields.rejectsRaw(line) || isLogFilteredByContent(nil, fields, line)
			assert.Equal(t, tc.filtered, filtered)

			// The raw check only skips decoding, so it never filters a line the decoded check keeps
			if !isLogFilteredByContent(nil, fields, line) {
				assert.False(t, fields.rejectsRaw(line))
			}
		})
	}

	t.Run("the raw check skips decoding lines with other values", func(t *testing.T) {
		assert.True(t, newLogFields(&model.LogFilter{Fields: map[string][]string{"plugin_id": {"jira"}}}).rejectsRaw(line))
		assert.True(t, newLogFields(&model.LogFilter{Fields: map[string][]string{"count": {"8"}}}).rejectsRaw(line))
		assert.False(t, newLogFields(&model.LogFilter{Fields: map[string][]string{"plugin_id": {"jira", "github"}}}).rejectsRaw(line))
	})

	t.Run("combines with the search", func(t *testing.T) {
		fields := newLogFields(&model.LogFilter{Fields: map[string][]string{"plugin_id": {"github"}}})
		assert.False(t, isLogFilteredByContent(newLogSearch(&model.LogFilter{Search: "webhook"}), fields, line))
		assert.True(t, isLogFilteredByContent(newLogSearch(&model.LogFilter{Search: "missing"}), fields, line))
	})

	t.Run("keys the encoders might escape skip the raw check", func(t *testing.T) {
		line := []byte(`{"level":"info","msg":"m","a\u003cb":"x"}`)
		fields := newLogFields(&model.LogFilter{Fields: map[string][]string{"a<b": {"x"}}})
		assert.False(t, fields.rejectsRaw(line))
		assert.False(t, isLogFilteredByContent(nil, fields, line))
	})

	t.Run("unparseable lines are filtered", func(t *testing.T) {
		fields := newLogFields(&model.LogFilter{Fields: map[string][]string{"plugin_id": {"github"}}})
		assert.True(t, isLogFilteredByContent(nil, fields, []byte(`plain "plugin_id": line`)))
	})

	t.Run("no fields keep every line", func(t *testing.T) {
		assert.Nil(t, newLogFields(nil))
		assert.Nil(t, newLogFields(&model.LogFilter{}))
		assert.False(t, newLogFields(nil).rejectsRaw([]byte("plain text line")))
	})
}

func TestGetLogsSkipSendFields(t *testing.T) {
	root := t.TempDir()
	ps := newLogPathTestService(t, root, func(cfg *model.Config) {
		*cfg.LogSettings.EnableFile = true
		*cfg.LogSettings.FileLocation = root
	})
	ps.SetLogger(mlog.CreateConsoleTestLogger(t))

	// Written by the real encoder, so the raw check is tested against what it writes
	buffer := &mlog.Buffer{}
	logger, err := mlog.NewLogger()
	require.NoError(t, err)
	require.NoError(t, mlog.AddWriterTarget(logger, buffer, true, mlog.LvlInfo, mlog.LvlError))
	for i := range 9 {
		pluginLogger := logger.With(mlog.String("plugin_id", []string{"github", "mattermost-ai", "jira"}[i%3]))
		if i%2 == 0 {
			pluginLogger.Info("Webhook received", mlog.Int("seq", i))
		} else {
			pluginLogger.Error("Request failed", mlog.Int("seq", i))
		}
	}
	logger.Info("Server started", mlog.Int("seq", 9))
	require.NoError(t, logger.Shutdown())
	require.NoError(t, os.WriteFile(config.GetLogFileLocation(root), []byte(buffer.String()), 0600))

	query := func(filter *model.LogFilter) []int {
		lines, appErr := ps.GetLogsSkipSend(request.TestContext(t), 0, 10, filter)
		require.Nil(t, appErr)
		seqs := make([]int, 0, len(lines))
		for _, line := range lines {
			var entry struct {
				Seq int `json:"seq"`
			}
			require.NoError(t, json.Unmarshal([]byte(line), &entry))
			seqs = append(seqs, entry.Seq)
		}
		return seqs
	}

	assert.Equal(t, []int{0, 3, 6}, query(&model.LogFilter{Fields: map[string][]string{"plugin_id": {"github"}}}))
	assert.Equal(t, []int{0, 1, 3, 4, 6, 7}, query(&model.LogFilter{Fields: map[string][]string{"plugin_id": {"github", "mattermost-ai"}}}))

	// Combines with the level filter and the search
	assert.Equal(t, []int{3}, query(&model.LogFilter{Fields: map[string][]string{"plugin_id": {"github"}}, LogLevels: []string{"error"}}))
	assert.Equal(t, []int{1, 7}, query(&model.LogFilter{Fields: map[string][]string{"plugin_id": {"mattermost-ai"}}, Search: "failed"}))
}

func TestGetLogsSkipSendSearch(t *testing.T) {
	root := t.TempDir()
	ps := newLogPathTestService(t, root, func(cfg *model.Config) {
		*cfg.LogSettings.EnableFile = true
		*cfg.LogSettings.FileLocation = root
	})
	ps.SetLogger(mlog.CreateConsoleTestLogger(t))

	var content bytes.Buffer
	for i := range 10 {
		msg := "routine work"
		if i%3 == 0 {
			msg = "Websocket closed"
		}
		fmt.Fprintf(&content, `{"timestamp":"2026-10-21 10:00:%02d.000 Z","level":"info","msg":"%s","seq":%d}`+"\n", i, msg, i)
	}
	// Not JSON, so the API would drop it rather than return it as a match
	content.WriteString("plain websocket line\n")
	require.NoError(t, os.WriteFile(config.GetLogFileLocation(root), content.Bytes(), 0600))

	lines, appErr := ps.GetLogsSkipSend(request.TestContext(t), 0, 10, &model.LogFilter{Search: "WEBSOCKET"})
	require.Nil(t, appErr)
	require.Len(t, lines, 4)
	for i, seq := range []int{0, 3, 6, 9} {
		assert.Contains(t, lines[i], fmt.Sprintf(`"seq":%d`, seq))
	}

	// perPage counts matching lines only, starting from the newest
	lines, appErr = ps.GetLogsSkipSend(request.TestContext(t), 0, 2, &model.LogFilter{Search: "websocket"})
	require.Nil(t, appErr)
	require.Len(t, lines, 2)
	assert.Contains(t, lines[0], `"seq":6`)
	assert.Contains(t, lines[1], `"seq":9`)

	// Combines with the level filter
	lines, appErr = ps.GetLogsSkipSend(request.TestContext(t), 0, 10, &model.LogFilter{Search: "websocket", LogLevels: []string{"error"}})
	require.Nil(t, appErr)
	assert.Empty(t, lines)
}
