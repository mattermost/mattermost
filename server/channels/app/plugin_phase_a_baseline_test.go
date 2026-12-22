// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

package app

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"testing"

	"github.com/stretchr/testify/require"
	"go.opentelemetry.io/otel"
	sdktrace "go.opentelemetry.io/otel/sdk/trace"
	"go.opentelemetry.io/otel/sdk/trace/tracetest"

	"github.com/mattermost/mattermost/server/public/model"
	"github.com/mattermost/mattermost/server/public/plugin"
	"github.com/mattermost/mattermost/server/v8/platform/shared/tracing"
)

const phaseATestPluginSource = `
package main

import (
	"github.com/mattermost/mattermost/server/public/model"
	"github.com/mattermost/mattermost/server/public/plugin"
)

type PhaseAPlugin struct {
	plugin.MattermostPlugin
}

func (p *PhaseAPlugin) MessageWillBePosted(c *plugin.Context, post *model.Post) (*model.Post, string) {
	if post.Props == nil {
		post.Props = model.StringInterface{}
	}
	post.Props["phase_a_seen"] = "true"
	return post, ""
}

func main() {
	plugin.ClientMain(&PhaseAPlugin{})
}
`

func TestPhaseAWatchdogAndTracingE2E(t *testing.T) {
	prevTP := otel.GetTracerProvider()
	prevProp := otel.GetTextMapPropagator()
	t.Cleanup(func() {
		otel.SetTracerProvider(prevTP)
		otel.SetTextMapPropagator(prevProp)
	})

	exp := tracetest.NewInMemoryExporter()
	enable := true
	ratio := 1.0
	serviceName := "mattermost-phase-a-e2e"
	shutdown, err := tracing.Init(
		model.TracingSettings{
			Enable:        &enable,
			SamplingRatio: &ratio,
			ServiceName:   &serviceName,
		},
		sdktrace.WithSyncer(exp),
	)
	require.NoError(t, err)
	t.Cleanup(func() { _ = shutdown(context.Background()) })

	th := Setup(t).InitBasic(t)

	tearDown, pluginIDs, activationErrors := SetAppEnvironmentWithPlugins(t, []string{phaseATestPluginSource}, th.App, th.NewPluginAPI)
	defer tearDown()
	require.Len(t, activationErrors, 1)
	require.NoError(t, activationErrors[0])

	parentCtx, parentSpan := otel.GetTracerProvider().Tracer("phase-a-e2e").Start(context.Background(), "http.createPost")
	rctx := th.Context.WithContext(parentCtx)

	created, _, appErr := th.App.CreatePost(rctx, &model.Post{
		UserId:    th.BasicUser.Id,
		ChannelId: th.BasicChannel.Id,
		Message:   "phase-a-secret-post-body",
	}, th.BasicChannel, model.CreatePostFlags{})
	parentSpan.End()

	require.Nil(t, appErr)
	require.Equal(t, "true", created.GetProp("phase_a_seen"))

	spans := exp.GetSpans()
	var foundParent, foundHook bool
	var parentTraceID, parentSpanID string
	for _, s := range spans {
		for _, attr := range s.Attributes {
			require.NotContains(t, attr.Value.Emit(), "phase-a-secret-post-body")
		}
		if s.Name == "http.createPost" {
			foundParent = true
			parentTraceID = s.SpanContext.TraceID().String()
			parentSpanID = s.SpanContext.SpanID().String()
		}
	}
	require.True(t, foundParent, "expected parent http.createPost span")

	for _, s := range spans {
		if s.Name == "plugin.hook.MessageWillBePosted" || s.Name == "plugin.hook.MessageWillBePostedWithRPCErr" {
			if s.SpanContext.TraceID().String() == parentTraceID && s.Parent.SpanID().String() == parentSpanID {
				foundHook = true
			}
		}
	}
	require.True(t, foundHook, "expected child plugin.hook.MessageWillBePosted span linked to parent trace (pluginID=%s)", pluginIDs[0])
}

func setupBenchPluginEnv(b *testing.B, th *TestHelper, count int) (*plugin.Environment, func()) {
	b.Helper()
	pluginDir := b.TempDir()
	webappDir := b.TempDir()

	env, err := plugin.NewEnvironment(th.NewPluginAPI, NewDriverImpl(th.App.Srv()), pluginDir, webappDir, th.App.Log(), nil)
	require.NoError(b, err)

	var compiledPath string
	for i := range count {
		pluginID := model.NewId()
		dir := filepath.Join(pluginDir, pluginID)
		require.NoError(b, os.MkdirAll(dir, 0700))
		backend := filepath.Join(dir, "backend.exe")
		if i == 0 {
			srcFile := filepath.Join(b.TempDir(), "main.go")
			require.NoError(b, os.WriteFile(srcFile, []byte(phaseATestPluginSource), 0600))
			_, thisFile, _, ok := runtime.Caller(0)
			require.True(b, ok)
			cmd := exec.Command("go", "build", "-o", backend, srcFile)
			cmd.Dir = filepath.Join(filepath.Dir(thisFile), "..", "..", "public")
			out, buildErr := cmd.CombinedOutput()
			require.NoError(b, buildErr, "go build failed: %s", string(out))
			compiledPath = backend
		} else {
			data, readErr := os.ReadFile(compiledPath)
			require.NoError(b, readErr)
			require.NoError(b, os.WriteFile(backend, data, 0700))
		}
		require.NoError(b, os.WriteFile(filepath.Join(dir, "plugin.json"), []byte(`{"id":"`+pluginID+`","server":{"executable":"backend.exe"}}`), 0600))
		_, _, actErr := env.Activate(pluginID)
		require.NoError(b, actErr)
	}

	return env, env.Shutdown
}

func BenchmarkPhaseAMode1HookBaseline(b *testing.B) {
	prevTP := otel.GetTracerProvider()
	prevProp := otel.GetTextMapPropagator()
	b.Cleanup(func() {
		otel.SetTracerProvider(prevTP)
		otel.SetTextMapPropagator(prevProp)
	})

	th := Setup(b).InitBasic(b)
	post := &model.Post{
		Id:        model.NewId(),
		UserId:    th.BasicUser.Id,
		ChannelId: th.BasicChannel.Id,
		Message:   "hello baseline world",
	}

	runBench := func(b *testing.B, env *plugin.Environment) {
		pctx := pluginContext(th.Context)
		b.ResetTimer()
		for b.Loop() {
			env.RunMultiPluginHook(func(hooks plugin.Hooks, _ *model.Manifest) bool {
				_, _ = hooks.MessageWillBePosted(pctx, post)
				return true
			}, plugin.MessageWillBePostedID)
		}
	}

	b.Run("0_interceptors", func(b *testing.B) {
		enable := false
		_, _ = tracing.Init(model.TracingSettings{Enable: &enable})
		env, cleanup := setupBenchPluginEnv(b, th, 0)
		defer cleanup()
		runBench(b, env)
	})

	env1, cleanup1 := setupBenchPluginEnv(b, th, 1)

	b.Run("1_interceptor_watchdog_off_trace_off", func(b *testing.B) {
		modeOff := model.PluginSettingsHookTimeoutModeOff
		env1.SetHookWatchdogConfig(model.PluginSettings{HookTimeoutMode: &modeOff})
		enable := false
		_, _ = tracing.Init(model.TracingSettings{Enable: &enable})
		runBench(b, env1)
	})

	b.Run("1_interceptor_watchdog_log_trace_off", func(b *testing.B) {
		modeLog := model.PluginSettingsHookTimeoutModeLog
		env1.SetHookWatchdogConfig(model.PluginSettings{HookTimeoutMode: &modeLog})
		enable := false
		_, _ = tracing.Init(model.TracingSettings{Enable: &enable})
		runBench(b, env1)
	})

	b.Run("1_interceptor_watchdog_log_trace_1pct", func(b *testing.B) {
		modeLog := model.PluginSettingsHookTimeoutModeLog
		env1.SetHookWatchdogConfig(model.PluginSettings{HookTimeoutMode: &modeLog})
		enable := true
		ratio := 0.01
		shutdown, _ := tracing.Init(model.TracingSettings{Enable: &enable, SamplingRatio: &ratio})
		defer func() { _ = shutdown(context.Background()) }()
		runBench(b, env1)
	})

	b.Run("1_interceptor_watchdog_log_trace_100pct", func(b *testing.B) {
		modeLog := model.PluginSettingsHookTimeoutModeLog
		env1.SetHookWatchdogConfig(model.PluginSettings{HookTimeoutMode: &modeLog})
		enable := true
		ratio := 1.0
		shutdown, _ := tracing.Init(model.TracingSettings{Enable: &enable, SamplingRatio: &ratio})
		defer func() { _ = shutdown(context.Background()) }()
		runBench(b, env1)
	})

	cleanup1()

	env3, cleanup3 := setupBenchPluginEnv(b, th, 3)
	defer cleanup3()

	b.Run("3_interceptors_watchdog_log_trace_off", func(b *testing.B) {
		modeLog := model.PluginSettingsHookTimeoutModeLog
		env3.SetHookWatchdogConfig(model.PluginSettings{HookTimeoutMode: &modeLog})
		enable := false
		_, _ = tracing.Init(model.TracingSettings{Enable: &enable})
		runBench(b, env3)
	})
}

func TestServerTracingSettings(t *testing.T) {
	prevTP := otel.GetTracerProvider()
	prevProp := otel.GetTextMapPropagator()
	t.Cleanup(func() {
		otel.SetTracerProvider(prevTP)
		otel.SetTextMapPropagator(prevProp)
	})

	disabled := SetupConfig(t, func(*model.Config) {})
	require.Nil(t, disabled.Server.shutdownTracing)
	require.Same(t, prevTP, otel.GetTracerProvider())

	enabled := SetupConfig(t, func(cfg *model.Config) {
		cfg.TracingSettings.Enable = model.NewPointer(true)
		cfg.TracingSettings.SamplingRatio = model.NewPointer(1.0)
	})
	require.NotNil(t, enabled.Server.shutdownTracing)
	_, span := otel.GetTracerProvider().Tracer("test").Start(context.Background(), "op")
	defer span.End()
	require.True(t, span.SpanContext().IsValid())
}
