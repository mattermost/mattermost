// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

package app

import (
	"bytes"
	"cmp"
	"encoding/json"
	"errors"
	"fmt"
	"os/exec"
	"strings"
	"sync"
	"syscall"
	"time"

	"github.com/mattermost/mattermost/server/public/model"
	"github.com/mattermost/mattermost/server/public/plugin"
	sdk "github.com/mattermost/mattermost/server/public/pluginv2"
	"github.com/mattermost/mattermost/server/public/shared/mlog"
)

const (
	// mode3StopLimit is how long a plugin may take to finish its work before Core kills it. The SDK
	// stops waiting a little earlier.
	mode3StopLimit = sdk.DefaultDrainTimeout + 2*time.Second

	// mode3ShutdownLimit applies while the Mattermost server itself stops. The HTTP server has then
	// already waited for the open requests (ServiceSettings.ShutdownTimeoutSeconds).
	mode3ShutdownLimit = 5 * time.Second

	mode3MaxLogLine = 64 * 1024
	mode3LogTail    = 4 * 1024
)

// pluginProcess is the process of a Mode 3 plugin.
type pluginProcess struct {
	cmd    *exec.Cmd
	stderr *pluginLogWriter
	done   chan struct{} // closed when the process has ended
	err    error         // how it ended; set before done is closed
}

// startPluginProcess starts cmd and passes what it prints to the server log.
func startPluginProcess(cmd *exec.Cmd, logger *mlog.Logger) (*pluginProcess, error) {
	stdout := &pluginLogWriter{logger: logger.With(mlog.String("source", "plugin_stdout"))}
	p := &pluginProcess{
		cmd:    cmd,
		stderr: &pluginLogWriter{logger: logger.With(mlog.String("source", "plugin_stderr"))},
		done:   make(chan struct{}),
	}
	cmd.Stdout, cmd.Stderr = stdout, p.stderr
	// A process that the plugin started may keep the output open.
	cmd.WaitDelay = 2 * time.Second
	if err := cmd.Start(); err != nil {
		return nil, err
	}
	go func() {
		p.err = cmd.Wait()
		stdout.flush()
		p.stderr.flush()
		close(p.done)
	}()
	return p, nil
}

// stop asks the process to finish its work and kills it after limit.
func (p *pluginProcess) stop(limit time.Duration) {
	_ = p.cmd.Process.Signal(syscall.SIGTERM)
	select {
	case <-p.done:
	case <-time.After(limit):
		_ = p.cmd.Process.Kill()
		<-p.done
	}
}

// pluginLogWriter writes each line that a plugin prints to the server log. It keeps only an
// unfinished line and the end of the output in memory.
type pluginLogWriter struct {
	logger *mlog.Logger

	mu   sync.Mutex
	line []byte
	last []byte
}

func (w *pluginLogWriter) Write(p []byte) (int, error) {
	w.mu.Lock()
	defer w.mu.Unlock()
	n := len(p)
	w.last = append(w.last, p[max(0, n-mode3LogTail):]...)
	w.last = append([]byte(nil), w.last[max(0, len(w.last)-mode3LogTail):]...)
	for len(p) > 0 {
		end := bytes.IndexByte(p, '\n')
		part := p
		if end >= 0 {
			part = p[:end]
		}
		if room := mode3MaxLogLine - len(w.line); len(part) > room {
			w.line = append(w.line, part[:room]...)
			w.logLine()
			p = p[room:]
			continue
		}
		w.line = append(w.line, part...)
		if end < 0 {
			break
		}
		w.logLine()
		p = p[end+1:]
	}
	return n, nil
}

func (w *pluginLogWriter) flush() {
	w.mu.Lock()
	defer w.mu.Unlock()
	w.logLine()
}

// tail returns the end of the output, to explain why a plugin did not start.
func (w *pluginLogWriter) tail() string {
	w.mu.Lock()
	defer w.mu.Unlock()
	return strings.TrimSpace(string(w.last))
}

// logLine keeps the level and the message of a line that the SDK's JSON logger wrote.
func (w *pluginLogWriter) logLine() {
	line := strings.TrimSpace(string(w.line))
	w.line = nil
	if line == "" {
		return
	}
	level, msg := mlog.LvlInfo, line
	var fields []mlog.Field
	var entry map[string]any
	if line[0] == '{' && json.Unmarshal([]byte(line), &entry) == nil {
		if text, ok := entry["msg"].(string); ok {
			msg = text
			levelName, _ := entry["level"].(string)
			level = pluginLogLevel(levelName)
			delete(entry, "time")
			delete(entry, "level")
			delete(entry, "msg")
			if len(entry) > 0 {
				fields = append(fields, mlog.Any("plugin_fields", entry))
			}
		}
	}
	w.logger.Log(level, msg, fields...)
}

// pluginLogLevel reads a level of log/slog, such as "WARN" or "ERROR+2".
func pluginLogLevel(name string) mlog.Level {
	switch {
	case strings.HasPrefix(name, "DEBUG"):
		return mlog.LvlDebug
	case strings.HasPrefix(name, "WARN"):
		return mlog.LvlWarn
	case strings.HasPrefix(name, "ERROR"):
		return mlog.LvlError
	default:
		return mlog.LvlInfo
	}
}

// watchProcess marks a plugin as failed as soon as its process ends without being asked to.
func (r *V2PluginRuntime) watchProcess(mp *managedV2Plugin) {
	<-mp.process.done
	r.mu.Lock()
	crashed := r.plugins[mp.pluginID] == mp && mp.state == model.PluginStateRunning
	if crashed {
		mp.state = model.PluginStateFailedToStayRunning
		mp.lastError = fmt.Sprintf("the plugin stopped unexpectedly: %s", cmp.Or(errorText(mp.process.err), "exit status 0"))
	}
	r.mu.Unlock()
	if crashed {
		r.log().Error("A plugin stopped unexpectedly", mlog.String("plugin_id", mp.pluginID), mlog.Err(mp.process.err))
	}
}

func errorText(err error) string {
	if err == nil {
		return ""
	}
	return err.Error()
}

// stopLimit returns how long a Mode 3 plugin may take to stop.
func (r *V2PluginRuntime) stopLimit() time.Duration {
	if r.ch != nil && r.ch.srv != nil && r.ch.srv.IsDraining() {
		return mode3ShutdownLimit
	}
	return mode3StopLimit
}

// mode3HealthCheck lets the health check job of v1 plugins look after Mode 3 plugins. Kubernetes
// restarts the plugins of the other modes.
type mode3HealthCheck struct {
	rt *V2PluginRuntime
}

var _ plugin.HealthCheckTarget = mode3HealthCheck{}

// Active includes the plugins whose process has ended, because those need a restart.
func (h mode3HealthCheck) Active() []*model.BundleInfo {
	h.rt.mu.RLock()
	defer h.rt.mu.RUnlock()
	var out []*model.BundleInfo
	for _, mp := range h.rt.plugins {
		if mp.process != nil {
			out = append(out, mp.bundle)
		}
	}
	return out
}

func (h mode3HealthCheck) PerformHealthCheck(id string) error {
	h.rt.mu.RLock()
	mp := h.rt.plugins[id]
	crashed := mp != nil && mp.state == model.PluginStateFailedToStayRunning
	h.rt.mu.RUnlock()
	if crashed {
		return errors.New(mp.lastError)
	}
	var err error
	for range plugin.HealthCheckPingFailLimit {
		if err = h.rt.PerformHealthCheck(id); err == nil {
			return nil
		}
	}
	return err
}

func (h mode3HealthCheck) RestartPlugin(id string) error {
	h.rt.mu.RLock()
	mp := h.rt.plugins[id]
	h.rt.mu.RUnlock()
	if mp == nil || mp.process == nil {
		return nil
	}
	_, _, err := h.rt.activate(mp.bundle, mp.mode, mp)
	return err
}

func (h mode3HealthCheck) DeactivateFailed(id string) {
	defer h.rt.lockPlugin(id)()
	h.rt.mu.RLock()
	mp := h.rt.plugins[id]
	h.rt.mu.RUnlock()
	if mp == nil || mp.process == nil {
		return
	}
	h.rt.stopLocked(id, mode3ShutdownLimit, true)
	h.rt.mu.Lock()
	defer h.rt.mu.Unlock()
	h.rt.plugins[id].state = model.PluginStateFailedToStayRunning
	h.rt.plugins[id].lastError = cmp.Or(mp.lastError, "the plugin failed its health checks too often")
}
