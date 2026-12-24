// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

package runner

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"time"

	"google.golang.org/grpc/health/grpc_health_v1"

	"github.com/mattermost/mattermost/server/public/model"
	"github.com/mattermost/mattermost/server/v8/platform/services/pluginv2/transport"
)

const (
	askInterval        = time.Second
	askIntervalRefused = 10 * time.Second
	askTimeout         = 10 * time.Second

	// confirmLimit is how long the runner tries to tell Core about an activation that had a limit.
	// Core gives the plugin up 30 seconds after the limit.
	confirmLimit = 15 * time.Second

	// These have to fit with the drain into the time Kubernetes gives the pod to stop.
	stoppingTimeout   = 5 * time.Second
	deactivationLimit = 10 * time.Second
)

type runState int

const (
	stateWaiting runState = iota
	stateActivating
	stateActive
	stateStopped
)

// StartableTarget is an optional interface for a PluginTarget whose process can run before the
// plugin is activated.
type StartableTarget interface {
	Start() error
}

// Core is how the runner talks to Core about its start; *gateway.Client implements it.
type Core interface {
	CallLegacyAPI(ctx context.Context, method string, payload []byte) ([]byte, error)
}

// Run starts the plugin's process, activates the plugin when Core allows it, and returns when the
// plugin should stop: after ctx ended or Core deactivated the plugin without an error, and with one
// if the plugin failed. The caller then calls Drain.
func (r *Runner) Run(ctx context.Context, core Core, version string) error {
	if st, ok := r.cfg.Target.(StartableTarget); ok {
		if err := st.Start(); err != nil {
			return err
		}
	}
	r.startWatch()

	start := transport.RunnerStart{Version: version, Run: model.NewId()}
	start.Host, _ = os.Hostname()
	if it, ok := r.cfg.Target.(ImplementedTarget); ok {
		start.Hooks = it.ImplementedHooks()
	}

	limit, err := r.waitForTurn(ctx, core, start)
	if err != nil || limit < 0 {
		return err
	}
	if err = r.activateWithin(ctx, limit); err != nil {
		start.Error = err.Error()
		if _, askErr := ask(context.WithoutCancel(ctx), core, transport.MethodRunnerFailed, start); askErr != nil {
			r.cfg.Logf("tell Core that the plugin failed: %v", askErr)
		}
		return err
	}
	if err = r.confirm(ctx, core, start, limit); err != nil {
		return err
	}
	return r.stayActive(ctx, core, start)
}

func (r *Runner) stayActive(ctx context.Context, core Core, start transport.RunnerStart) error {
	ticker := time.NewTicker(r.cfg.StayInterval)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			r.deactivateIfAlone(context.WithoutCancel(ctx), core, start)
			return nil
		case <-r.deactivated:
			return nil
		case <-r.failed:
			return r.failure
		case <-ticker.C:
			// Without an answer the plugin goes on, so that it survives a restart of Core.
			answer, err := ask(ctx, core, transport.MethodRunnerMayStay, start)
			if err == nil && answer.Refused != "" {
				// OnDeactivate could break the copy that has taken over.
				r.cfg.Logf("the runner starts over: %s", answer.Refused)
				return nil
			}
		}
	}
}

// deactivateIfAlone calls OnDeactivate when the pod stops, unless another pod runs the plugin.
func (r *Runner) deactivateIfAlone(ctx context.Context, core Core, start transport.RunnerStart) {
	askCtx, cancel := context.WithTimeout(ctx, stoppingTimeout)
	defer cancel()
	if answer, err := ask(askCtx, core, transport.MethodRunnerStopping, start); err != nil || !answer.Yes {
		return
	}
	done := make(chan error, 1)
	go func() { done <- r.deactivate() }()
	select {
	case err := <-done:
		if err != nil {
			r.cfg.Logf("deactivate the plugin: %v", err)
		}
	case <-time.After(deactivationLimit):
		r.cfg.Logf("the plugin did not deactivate within %s", deactivationLimit)
	}
	askCtx, cancel = context.WithTimeout(ctx, stoppingTimeout)
	defer cancel()
	if _, err := ask(askCtx, core, transport.MethodRunnerStopped, start); err != nil {
		r.cfg.Logf("tell Core that the plugin is not active: %v", err)
	}
}

// waitForTurn returns how long the activation may take, 0 for no limit, or -1 if ctx ended.
func (r *Runner) waitForTurn(ctx context.Context, core Core, start transport.RunnerStart) (time.Duration, error) {
	var lastReason string
	for {
		r.mu.Lock()
		before := r.deactivations
		r.mu.Unlock()

		answer, err := ask(ctx, core, transport.MethodRunnerMayActivate, start)
		pause, reason := askInterval, "waiting for Core to stop its copy of the plugin"
		switch {
		case err != nil:
			reason = err.Error()
		case answer.Refused != "":
			pause, reason = askIntervalRefused, answer.Refused
		case answer.Yes && r.beginActivation(before):
			return time.Duration(answer.LimitMS) * time.Millisecond, nil
		}
		if reason != lastReason {
			r.cfg.Logf("the plugin is not active yet: %s", reason)
			lastReason = reason
		}

		select {
		case <-ctx.Done():
			return -1, nil
		case <-r.failed:
			return 0, r.failure
		case <-time.After(pause):
		}
	}
}

// beginActivation fails if Core deactivated the plugin after it was asked, because the answer is then
// out of date.
func (r *Runner) beginActivation(deactivations int) bool {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.deactivations != deactivations || r.state != stateWaiting {
		return false
	}
	r.state = stateActivating
	return true
}

func (r *Runner) activateWithin(ctx context.Context, limit time.Duration) error {
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()
	if limit > 0 {
		var cancelLimit context.CancelFunc
		ctx, cancelLimit = context.WithTimeout(ctx, limit)
		defer cancelLimit()
	}
	r.mu.Lock()
	r.cancelActivation = cancel
	stopped := r.state != stateActivating
	r.mu.Unlock()
	if stopped {
		return errDeactivated
	}
	if err := r.cfg.Target.OnActivate(ctx); err != nil {
		return err
	}
	if !r.setActive() {
		return errDeactivated
	}
	return nil
}

var errDeactivated = errors.New("Core deactivated the plugin while it started")

// confirm tells Core that the plugin is active. Without an answer in time the plugin must stop,
// because Core then runs its own copy again.
func (r *Runner) confirm(ctx context.Context, core Core, start transport.RunnerStart, limit time.Duration) error {
	giveUp := time.Now().Add(confirmLimit)
	for {
		answer, err := ask(ctx, core, transport.MethodRunnerActivated, start)
		if err == nil && answer.Yes {
			return nil
		}
		if err == nil {
			return fmt.Errorf("Core does not accept the activated plugin: %s", answer.Refused)
		}
		if limit > 0 && time.Now().After(giveUp) {
			return fmt.Errorf("tell Core that the plugin is active: %w", err)
		}
		r.cfg.Logf("tell Core that the plugin is active: %v", err)
		select {
		case <-ctx.Done():
			return nil
		case <-r.deactivated:
			return nil
		case <-r.failed:
			return r.failure
		case <-time.After(askInterval):
		}
	}
}

func ask(ctx context.Context, core Core, method string, start transport.RunnerStart) (transport.RunnerAnswer, error) {
	ctx, cancel := context.WithTimeout(ctx, askTimeout)
	defer cancel()
	var answer transport.RunnerAnswer
	payload, err := json.Marshal(start)
	if err != nil {
		return answer, err
	}
	raw, err := core.CallLegacyAPI(ctx, method, payload)
	if err != nil {
		return answer, err
	}
	return answer, json.Unmarshal(raw, &answer)
}

// setActive makes the runner accept calls, unless it has been stopped.
func (r *Runner) setActive() bool {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.state == stateStopped || r.draining.Load() {
		return false
	}
	r.state = stateActive
	r.ready.Store(true)
	r.setServingStatus(grpc_health_v1.HealthCheckResponse_SERVING)
	return true
}

func (r *Runner) setNotReady() {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.ready.Store(false)
	r.setServingStatus(grpc_health_v1.HealthCheckResponse_NOT_SERVING)
}

// deactivate handles DeactivateCluster. When it returns, the plugin is not active, and does not
// become active before Core allows it again.
func (r *Runner) deactivate() error {
	r.mu.Lock()
	r.deactivations++
	state, cancel := r.state, r.cancelActivation
	if state == stateActivating || state == stateActive {
		r.state = stateStopped
	}
	r.mu.Unlock()

	switch state {
	case stateActivating:
		defer close(r.deactivated)
		if cancel != nil {
			cancel()
		}
		if st, ok := r.cfg.Target.(StoppableTarget); ok {
			return st.Stop()
		}
	case stateActive:
		defer close(r.deactivated)
		r.setNotReady()
		return r.cfg.Target.OnDeactivate()
	case stateStopped:
		// The first call may still wait for the plugin.
		<-r.deactivated
	}
	return nil
}
