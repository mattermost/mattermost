// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

package plugin

import (
	"bufio"
	"encoding/json"
	"strings"
	"testing"

	"github.com/hashicorp/go-hclog"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/mattermost/mattermost/server/public/shared/mlog"
)

type hclogAdapterEntry struct {
	Level  string `json:"level"`
	Msg    string `json:"msg"`
	Extras string `json:"wrapped_extras"`
}

func newTestHclogAdapter(t *testing.T) (hclog.Logger, func() []hclogAdapterEntry) {
	t.Helper()

	logger, err := mlog.NewLogger()
	require.NoError(t, err)
	t.Cleanup(func() { _ = logger.Shutdown() })

	var buf mlog.Buffer
	require.NoError(t, mlog.AddWriterTarget(logger, &buf, true, mlog.StdAll...))

	adapter := &hclogAdapter{wrappedLogger: logger, extrasKey: "wrapped_extras"}

	readEntries := func() []hclogAdapterEntry {
		require.NoError(t, logger.Flush())
		var entries []hclogAdapterEntry
		scanner := bufio.NewScanner(strings.NewReader(buf.String()))
		for scanner.Scan() {
			var entry hclogAdapterEntry
			require.NoError(t, json.Unmarshal(scanner.Bytes(), &entry))
			entries = append(entries, entry)
		}
		return entries
	}

	return adapter, readEntries
}

func TestHclogAdapterLevels(t *testing.T) {
	testCases := []struct {
		name          string
		log           func(l hclog.Logger, msg string, args ...any)
		expectedLevel string
	}{
		{"Trace", hclog.Logger.Trace, "trace"},
		{"Log at Trace", func(l hclog.Logger, msg string, args ...any) { l.Log(hclog.Trace, msg, args...) }, "trace"},
		{"Debug", hclog.Logger.Debug, "debug"},
		{"Log at Debug", func(l hclog.Logger, msg string, args ...any) { l.Log(hclog.Debug, msg, args...) }, "debug"},
		{"Info", hclog.Logger.Info, "info"},
		{"Warn", hclog.Logger.Warn, "warn"},
		{"Error", hclog.Logger.Error, "error"},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			t.Run("without extras", func(t *testing.T) {
				adapter, readEntries := newTestHclogAdapter(t)

				tc.log(adapter, "message")

				entries := readEntries()
				require.Len(t, entries, 1)
				assert.Equal(t, tc.expectedLevel, entries[0].Level)
				assert.Equal(t, "message", entries[0].Msg)
				assert.Empty(t, entries[0].Extras)
			})

			t.Run("with extras", func(t *testing.T) {
				adapter, readEntries := newTestHclogAdapter(t)

				tc.log(adapter, "message", "key", "value")

				entries := readEntries()
				require.Len(t, entries, 1)
				assert.Equal(t, tc.expectedLevel, entries[0].Level)
				assert.Equal(t, "message", entries[0].Msg)
				assert.Equal(t, "keyvalue", entries[0].Extras)
			})
		})
	}
}

func TestHclogAdapterIsTrace(t *testing.T) {
	adapter, _ := newTestHclogAdapter(t)

	assert.True(t, adapter.IsTrace())
}
