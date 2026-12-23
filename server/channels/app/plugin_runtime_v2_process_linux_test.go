// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

//go:build linux

package app

import (
	"net/http"
	"net/http/httptest"
	"os"
	"strconv"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/mattermost/mattermost/server/public/model"
	"github.com/mattermost/mattermost/server/public/plugin"
	"github.com/mattermost/mattermost/server/public/shared/mlog"
)

// kill ends the plugin's process like a crash would.
func (p *policyPlugin) kill(t *testing.T) {
	t.Helper()
	entries, err := os.ReadDir(p.pidDir)
	require.NoError(t, err)
	for _, e := range entries {
		pid, err := strconv.Atoi(e.Name())
		require.NoError(t, err)
		_ = syscall.Kill(pid, syscall.SIGKILL)
	}
}

func startPolicyPlugin(t *testing.T, th *TestHelper) *policyPlugin {
	t.Helper()
	p := setupPolicyPlugin(t, th, nil, "ServeHTTP")
	p.approve(t)
	_, err := p.activate()
	require.NoError(t, err)
	p.requireRunning(t, 1)
	return p
}

func (p *policyPlugin) request(wait string) *httptest.ResponseRecorder {
	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodGet, "/slow?wait="+wait, nil)
	if err := p.th.App.ch.GetPluginRuntime().V2().ServeHTTP(p.bundle.Manifest.Id, &plugin.Context{}, rec, req); err != nil {
		rec.Code = http.StatusNotFound
	}
	return rec
}

func TestMode3PluginLogsReachTheServerLog(t *testing.T) {
	th := Setup(t)
	buf := &mlog.Buffer{}
	require.NoError(t, mlog.AddWriterTarget(th.TestLogger, buf, true, mlog.StdAll...))
	p := startPolicyPlugin(t, th)
	require.Equal(t, http.StatusOK, p.request("0s").Code)

	require.Eventually(t, func() bool {
		require.NoError(t, th.TestLogger.Flush())
		for line := range strings.Lines(buf.String()) {
			if strings.Contains(line, `"msg":"request started"`) {
				require.Contains(t, line, `"level":"warn"`)
				require.Contains(t, line, `"plugin_id":"com.example.policy"`)
				require.Contains(t, line, `"source":"plugin_stderr"`)
				require.Contains(t, line, `"path":"/slow"`)
				return true
			}
		}
		return false
	}, 5*time.Second, 50*time.Millisecond)
}

func TestPluginLogWriterKeepsMemoryBounded(t *testing.T) {
	logger := mlog.CreateConsoleTestLogger(t)
	buf := &mlog.Buffer{}
	require.NoError(t, mlog.AddWriterTarget(logger, buf, true, mlog.StdAll...))
	w := &pluginLogWriter{logger: logger}

	_, err := w.Write([]byte("two\nlines, the second in "))
	require.NoError(t, err)
	_, err = w.Write([]byte("parts\n"))
	require.NoError(t, err)
	require.Equal(t, "two\nlines, the second in parts", w.tail())

	chunk := []byte(strings.Repeat("x", 10_000))
	for range 100 {
		_, err := w.Write(chunk)
		require.NoError(t, err)
	}
	require.LessOrEqual(t, cap(w.line), 2*mode3MaxLogLine)
	require.LessOrEqual(t, cap(w.last), 2*mode3LogTail)

	w.flush()
	require.NoError(t, logger.Flush())
	require.Contains(t, buf.String(), `"msg":"two"`)
	require.Contains(t, buf.String(), `"msg":"lines, the second in parts"`)
	require.Equal(t, 1_000_000, strings.Count(buf.String(), "x"))
}

func TestCrashedMode3PluginIsRestarted(t *testing.T) {
	th := Setup(t)
	p := startPolicyPlugin(t, th)
	id := p.bundle.Manifest.Id
	rt := th.App.ch.GetPluginRuntime()
	env := th.App.GetPluginsEnvironment()
	env.TogglePluginHealthCheckJob(true)
	t.Cleanup(func() { env.TogglePluginHealthCheckJob(false) })
	job := env.GetPluginHealthCheckJob()

	crash := func() {
		t.Helper()
		p.kill(t)
		require.Eventually(t, func() bool { return !rt.IsActive(id) }, 5*time.Second, 10*time.Millisecond)
		st := p.status(t)
		require.Equal(t, model.PluginStateFailedToStayRunning, st.State)
		require.Contains(t, st.Error, "killed")
	}

	// A healthy plugin is left alone.
	job.CheckPlugin(id)
	require.Equal(t, 1, p.starts(t))

	for restarts := 1; restarts < plugin.HealthCheckNumRestartsLimit; restarts++ {
		crash()
		job.CheckPlugin(id)
		require.Equal(t, model.PluginStateRunning, p.status(t).State)
		require.Equal(t, restarts+1, p.starts(t))
		require.Equal(t, http.StatusOK, p.request("0s").Code)
	}

	// The same limit as for v1 plugins.
	crash()
	job.CheckPlugin(id)
	require.Equal(t, model.PluginStateFailedToStayRunning, p.status(t).State)
	require.Equal(t, plugin.HealthCheckNumRestartsLimit, p.starts(t))
	job.CheckPlugin(id)
	require.Equal(t, plugin.HealthCheckNumRestartsLimit, p.starts(t))

	require.Nil(t, th.App.EnablePlugin(id))
	require.Eventually(t, func() bool { return rt.IsActive(id) }, 10*time.Second, 50*time.Millisecond)
	p.requireRunning(t, 1)
}

func TestEnablingACrashedMode3PluginStartsIt(t *testing.T) {
	th := Setup(t)
	p := startPolicyPlugin(t, th)
	p.kill(t)
	p.requireRunning(t, 0)
	require.Eventually(t, func() bool { return p.status(t).State == model.PluginStateFailedToStayRunning }, 5*time.Second, 10*time.Millisecond)

	activated, err := p.activate()
	require.NoError(t, err)
	require.True(t, activated)
	p.requireRunning(t, 1)
}

func TestHealthCheckDoesNotStartADisabledPlugin(t *testing.T) {
	th := Setup(t)
	p := startPolicyPlugin(t, th)
	v2 := th.App.ch.GetPluginRuntime().V2()
	v2.mu.RLock()
	failed := v2.plugins[p.bundle.Manifest.Id]
	v2.mu.RUnlock()

	require.True(t, v2.Deactivate(p.bundle.Manifest.Id))
	_, activated, err := v2.activate(failed.bundle, failed.mode, failed)
	require.NoError(t, err)
	require.False(t, activated)
	require.NoError(t, mode3HealthCheck{rt: v2}.RestartPlugin(p.bundle.Manifest.Id))
	require.Equal(t, 1, p.starts(t))
	p.requireRunning(t, 0)
}

func TestStoppingAMode3PluginLetsRequestsFinish(t *testing.T) {
	const wait = 7 * time.Second // longer than the limit during a server shutdown
	for name, tc := range map[string]struct {
		serverStops bool
		code        int
	}{
		"plugin disabled": {code: http.StatusOK},
		"server stops":    {serverStops: true, code: http.StatusBadGateway},
	} {
		t.Run(name, func(t *testing.T) {
			th := Setup(t)
			p := startPolicyPlugin(t, th)
			buf := &mlog.Buffer{}
			require.NoError(t, mlog.AddWriterTarget(th.TestLogger, buf, true, mlog.StdAll...))

			got := make(chan *httptest.ResponseRecorder, 1)
			go func() { got <- p.request(wait.String()) }()
			require.Eventually(t, func() bool {
				_ = th.TestLogger.Flush()
				return strings.Contains(buf.String(), "request started")
			}, 5*time.Second, 20*time.Millisecond)

			start := time.Now()
			if tc.serverStops {
				th.Server.SetDraining(true)
				th.App.ch.GetPluginRuntime().Shutdown()
				require.Less(t, time.Since(start), wait)
			} else {
				require.True(t, th.App.ch.GetPluginRuntime().Deactivate(p.bundle.Manifest.Id))
			}
			rec := <-got
			require.Equal(t, tc.code, rec.Code)
			if tc.code == http.StatusOK {
				require.Equal(t, "done", rec.Body.String())
			}
			p.requireRunning(t, 0)
		})
	}
}
