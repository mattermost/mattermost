// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

package runner_test

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"slices"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/mattermost/mattermost/server/v8/platform/services/pluginv2/runner"
	"github.com/mattermost/mattermost/server/v8/platform/services/pluginv2/transport"
)

// startTarget records what the runner does with the plugin.
type startTarget struct {
	healthTarget
	activate                 func(ctx context.Context) error
	stayInterval             time.Duration
	activations              atomic.Int32
	deactivations, processes atomic.Int32
}

func (s *startTarget) Start() error { s.processes.Add(1); return nil }
func (s *startTarget) OnActivate(ctx context.Context) error {
	s.activations.Add(1)
	if s.activate != nil {
		return s.activate(ctx)
	}
	return nil
}
func (s *startTarget) OnDeactivate() error        { s.deactivations.Add(1); return nil }
func (s *startTarget) ImplementedHooks() []string { return []string{"OnActivate"} }

type answerCore struct {
	mu     sync.Mutex
	asked  []string
	starts []transport.RunnerStart
	answer func(method string, times int) (transport.RunnerAnswer, error)
}

func (c *answerCore) CallLegacyAPI(_ context.Context, method string, payload []byte) ([]byte, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	var start transport.RunnerStart
	if err := json.Unmarshal(payload, &start); err != nil {
		return nil, err
	}
	c.asked, c.starts = append(c.asked, method), append(c.starts, start)
	times := 0
	for _, m := range c.asked {
		if m == method {
			times++
		}
	}
	answer, err := c.answer(method, times)
	if err != nil {
		return nil, err
	}
	return json.Marshal(answer)
}

func (c *answerCore) methods() []string {
	c.mu.Lock()
	defer c.mu.Unlock()
	return slices.Clone(c.asked)
}

func runTarget(t *testing.T, target *startTarget, core *answerCore) (r *runner.Runner, h *v1TestHarness, stop context.CancelFunc, result chan error) {
	t.Helper()
	h = newV1TestHarness(t, "com.example.start", newFakeCoreAPI("https://mm.example.test", nil))
	target.Handler = http.NotFoundHandler()
	r = runner.NewRunner(runner.Config{
		TLSAddr: "127.0.0.1:0", ProbeAddr: "127.0.0.1:0", Reloader: h.pluginRel, CoreSAN: h.coreSAN, Target: target,
		StayInterval: target.stayInterval,
	})
	require.NoError(t, r.Start())
	t.Cleanup(func() { _ = r.Drain(context.Background()) })
	ctx, stop := context.WithCancel(t.Context())
	t.Cleanup(stop)
	result = make(chan error, 1)
	go func() { result <- r.Run(ctx, core, "1.2.3") }()
	return r, h, stop, result
}

func wait(t *testing.T, result chan error) error {
	t.Helper()
	select {
	case err := <-result:
		return err
	case <-time.After(20 * time.Second):
		require.Fail(t, "the runner did not stop")
		return nil
	}
}

func deactivateRunner(t *testing.T, r *runner.Runner, h *v1TestHarness) error {
	t.Helper()
	res := transport.NewEndpointResolver(transport.ResolverConfig{Mode: transport.ModeEndpointSlice})
	defer res.Close()
	res.UpdateEndpoints([]string{r.TLSAddr()})
	client := transport.NewBridgeClient(h.pluginID, h.pluginSAN, h.coreRel, res)
	defer func() { _ = client.Close() }()
	return client.DeactivateAll(t.Context())
}

var yes = transport.RunnerAnswer{Yes: true}

func TestThePluginIsActivatedOnlyWhenCoreSaysYes(t *testing.T) {
	target := &startTarget{}
	core := &answerCore{answer: func(method string, times int) (transport.RunnerAnswer, error) {
		switch {
		case method == transport.MethodRunnerStopping:
			return transport.RunnerAnswer{}, nil
		case method != transport.MethodRunnerMayActivate:
			return yes, nil
		case times == 1:
			return transport.RunnerAnswer{}, errors.New("Core does not answer")
		case times == 2:
			require.Zero(t, target.activations.Load())
			return transport.RunnerAnswer{}, nil
		}
		return yes, nil
	}}
	r, _, stop, result := runTarget(t, target, core)
	require.Equal(t, http.StatusServiceUnavailable, httpGetStatus(t, "http://"+r.ProbeAddr()+"/readyz"))
	require.Equal(t, http.StatusOK, httpGetStatus(t, "http://"+r.ProbeAddr()+"/livez"), "a waiting pod must not be restarted")
	require.Eventually(t, func() bool { return len(core.methods()) == 4 }, 10*time.Second, 10*time.Millisecond)
	require.Equal(t, []string{transport.MethodRunnerMayActivate, transport.MethodRunnerMayActivate, transport.MethodRunnerMayActivate, transport.MethodRunnerActivated}, core.methods())
	require.Equal(t, http.StatusOK, httpGetStatus(t, "http://"+r.ProbeAddr()+"/readyz"))
	require.EqualValues(t, 1, target.processes.Load())

	first, last := core.starts[0], core.starts[3]
	require.Equal(t, "1.2.3", first.Version)
	require.Equal(t, []string{"OnActivate"}, first.Hooks)
	require.NotEmpty(t, first.Run)
	require.Equal(t, first.Run, last.Run)

	stop()
	require.NoError(t, wait(t, result))
	require.Zero(t, target.deactivations.Load(), "a pod that moves does not deactivate the plugin")
	require.NotContains(t, core.methods(), transport.MethodRunnerStopped)
}

func TestTheLastPodDeactivatesThePluginWhenItStops(t *testing.T) {
	target := &startTarget{}
	core := &answerCore{answer: func(string, int) (transport.RunnerAnswer, error) { return yes, nil }}
	_, _, stop, result := runTarget(t, target, core)
	require.Eventually(t, func() bool { return len(core.methods()) == 2 }, 5*time.Second, 10*time.Millisecond)
	stop()
	require.NoError(t, wait(t, result))
	require.EqualValues(t, 1, target.deactivations.Load())
	require.Equal(t, []string{transport.MethodRunnerStopping, transport.MethodRunnerStopped}, core.methods()[2:])
	require.Equal(t, core.starts[0].Run, core.starts[2].Run)
}

func TestAPodThatCannotAskDoesNotDeactivateThePlugin(t *testing.T) {
	target := &startTarget{}
	core := &answerCore{answer: func(method string, _ int) (transport.RunnerAnswer, error) {
		if method == transport.MethodRunnerStopping {
			return yes, errors.New("Core does not answer")
		}
		return yes, nil
	}}
	_, _, stop, result := runTarget(t, target, core)
	require.Eventually(t, func() bool { return len(core.methods()) == 2 }, 5*time.Second, 10*time.Millisecond)
	stop()
	require.NoError(t, wait(t, result))
	require.Zero(t, target.deactivations.Load())
}

func TestAnActiveRunnerStartsOverWhenCoreRefusesIt(t *testing.T) {
	target := &startTarget{stayInterval: 20 * time.Millisecond}
	core := &answerCore{answer: func(method string, times int) (transport.RunnerAnswer, error) {
		switch {
		case method != transport.MethodRunnerMayStay || times == 2:
			return yes, nil
		case times == 1:
			return transport.RunnerAnswer{}, errors.New("Core restarts")
		}
		return transport.RunnerAnswer{Refused: "the plugin runs on the servers"}, nil
	}}
	_, _, _, result := runTarget(t, target, core)
	require.NoError(t, wait(t, result))
	require.Zero(t, target.deactivations.Load(), "OnDeactivate would break the copy on the servers")
	require.Equal(t, []string{transport.MethodRunnerMayStay, transport.MethodRunnerMayStay, transport.MethodRunnerMayStay}, core.methods()[2:])
}

func TestARefusedPluginStaysInactive(t *testing.T) {
	target := &startTarget{}
	core := &answerCore{answer: func(string, int) (transport.RunnerAnswer, error) {
		return transport.RunnerAnswer{Refused: "not approved"}, nil
	}}
	_, _, stop, result := runTarget(t, target, core)
	require.Eventually(t, func() bool { return len(core.methods()) == 1 }, 5*time.Second, 10*time.Millisecond)
	stop()
	require.NoError(t, wait(t, result))
	require.Zero(t, target.activations.Load())
}

func TestTheRunnerTellsCoreAboutAFailedActivation(t *testing.T) {
	for name, tc := range map[string]struct {
		answer   transport.RunnerAnswer
		activate func(ctx context.Context) error
		want     string
	}{
		"the plugin fails":  {yes, func(context.Context) error { return errors.New("no database") }, "no database"},
		"it takes too long": {transport.RunnerAnswer{Yes: true, LimitMS: 100}, func(ctx context.Context) error { <-ctx.Done(); return ctx.Err() }, "deadline"},
	} {
		t.Run(name, func(t *testing.T) {
			core := &answerCore{answer: func(string, int) (transport.RunnerAnswer, error) { return tc.answer, nil }}
			_, _, _, result := runTarget(t, &startTarget{activate: tc.activate}, core)
			require.ErrorContains(t, wait(t, result), tc.want)
			require.Equal(t, []string{transport.MethodRunnerMayActivate, transport.MethodRunnerFailed}, core.methods())
			require.Contains(t, core.starts[1].Error, tc.want)
		})
	}
}

func TestTheRunnerStopsWhenCoreHasGivenItUp(t *testing.T) {
	core := &answerCore{answer: func(method string, _ int) (transport.RunnerAnswer, error) {
		if method == transport.MethodRunnerActivated {
			return transport.RunnerAnswer{Refused: "too late"}, nil
		}
		return yes, nil
	}}
	_, _, _, result := runTarget(t, &startTarget{}, core)
	require.ErrorContains(t, wait(t, result), "too late")
}

func TestDeactivatingARunner(t *testing.T) {
	t.Run("that is active", func(t *testing.T) {
		target := &startTarget{}
		core := &answerCore{answer: func(string, int) (transport.RunnerAnswer, error) { return yes, nil }}
		r, h, _, result := runTarget(t, target, core)
		require.Eventually(t, func() bool { return len(core.methods()) == 2 }, 5*time.Second, 10*time.Millisecond)
		require.NoError(t, deactivateRunner(t, r, h))
		require.EqualValues(t, 1, target.deactivations.Load())
		require.NoError(t, wait(t, result))
	})

	t.Run("that activates", func(t *testing.T) {
		started := make(chan struct{})
		target := &startTarget{activate: func(ctx context.Context) error { close(started); <-ctx.Done(); return ctx.Err() }}
		core := &answerCore{answer: func(string, int) (transport.RunnerAnswer, error) { return yes, nil }}
		r, h, _, result := runTarget(t, target, core)
		<-started
		require.NoError(t, deactivateRunner(t, r, h))
		require.Error(t, wait(t, result))
		require.Equal(t, http.StatusServiceUnavailable, httpGetStatus(t, "http://"+r.ProbeAddr()+"/readyz"))
	})

	t.Run("that waits makes an earlier yes invalid", func(t *testing.T) {
		target := &startTarget{}
		asked, release := make(chan struct{}), make(chan struct{})
		core := &answerCore{answer: func(method string, times int) (transport.RunnerAnswer, error) {
			if times == 1 && method == transport.MethodRunnerMayActivate {
				close(asked)
				<-release
				return yes, nil
			}
			return transport.RunnerAnswer{}, nil
		}}
		r, h, stop, result := runTarget(t, target, core)
		<-asked
		require.NoError(t, deactivateRunner(t, r, h))
		close(release)
		require.Eventually(t, func() bool { return len(core.methods()) == 2 }, 5*time.Second, 10*time.Millisecond)
		require.Zero(t, target.activations.Load())
		stop()
		require.NoError(t, wait(t, result))
	})
}
