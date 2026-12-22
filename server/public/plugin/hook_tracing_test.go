// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

package plugin

import (
	"bytes"
	"context"
	"encoding/gob"
	"errors"
	"net/http"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/mattermost/mattermost/server/public/model"
)

type testHookTracer struct {
	sampled bool
	calls   []string
}

func (tr *testHookTracer) StartPluginHook(_ context.Context, pluginID, hookName string) func(string) {
	if !tr.sampled {
		return nil
	}
	return func(result string) {
		tr.calls = append(tr.calls, pluginID+" "+hookName+" "+result)
	}
}

type testTracedHooks struct {
	Hooks
	HooksWithRPCErr
	fails  bool
	post   *model.Post
	reason string
	appErr *model.AppError
	got    *Context
}

func (h *testTracedHooks) call(c *Context) {
	h.got = c
	if h.fails {
		c.hookCallFailed()
	}
}

func (h *testTracedHooks) MessageHasBeenPosted(c *Context, _ *model.Post) { h.call(c) }

func (h *testTracedHooks) MessageWillBePosted(c *Context, _ *model.Post) (*model.Post, string) {
	h.call(c)
	return h.post, h.reason
}

func (h *testTracedHooks) MessageWillBeUpdated(c *Context, _, _ *model.Post) (*model.Post, string) {
	h.call(c)
	return h.post, h.reason
}

func (h *testTracedHooks) MessageWillBePostedWithRPCErr(c *Context, _ *model.Post) (*model.Post, string, error) {
	h.call(c)
	if h.fails {
		return nil, "", errors.New("failed")
	}
	return h.post, h.reason, nil
}

func (h *testTracedHooks) ExecuteCommand(c *Context, _ *model.CommandArgs) (*model.CommandResponse, *model.AppError) {
	h.call(c)
	return nil, h.appErr
}

func (h *testTracedHooks) ServeHTTP(c *Context, _ http.ResponseWriter, _ *http.Request) { h.call(c) }

func (h *testTracedHooks) ServeMetrics(c *Context, _ http.ResponseWriter, _ *http.Request) { h.call(c) }

func TestHookTracing(t *testing.T) {
	posted := func(h *hooksTimerLayer, c *Context) { h.MessageHasBeenPosted(c, nil) }
	willBePosted := func(h *hooksTimerLayer, c *Context) { _, _ = h.MessageWillBePosted(c, nil) }
	withRPCErr := func(h *hooksTimerLayer, c *Context) { _, _, _ = h.MessageWillBePostedWithRPCErr(c, nil) }
	willBeUpdated := func(h *hooksTimerLayer, c *Context) { _, _ = h.MessageWillBeUpdated(c, nil, nil) }
	command := func(h *hooksTimerLayer, c *Context) { _, _ = h.ExecuteCommand(c, nil) }

	for name, tc := range map[string]struct {
		impl     testTracedHooks
		call     func(*hooksTimerLayer, *Context)
		expected []string
	}{
		"success":                      {call: posted, expected: []string{"id MessageHasBeenPosted ok"}},
		"failed call without a result": {impl: testTracedHooks{fails: true}, call: posted, expected: []string{"id MessageHasBeenPosted call_failed"}},
		"rejected":                     {impl: testTracedHooks{reason: "no"}, call: willBePosted, expected: []string{"id MessageWillBePosted rejected"}},
		"hand-written, success":        {call: withRPCErr, expected: []string{"id MessageWillBePostedWithRPCErr ok"}},
		"hand-written, rejected":       {impl: testTracedHooks{reason: "no"}, call: withRPCErr, expected: []string{"id MessageWillBePostedWithRPCErr rejected"}},
		"hand-written, failed call":    {impl: testTracedHooks{fails: true}, call: withRPCErr, expected: []string{"id MessageWillBePostedWithRPCErr call_failed"}},
		"update rejected, no reason":   {call: willBeUpdated, expected: []string{"id MessageWillBeUpdated rejected"}},
		"update accepted":              {impl: testTracedHooks{post: &model.Post{}}, call: willBeUpdated, expected: []string{"id MessageWillBeUpdated ok"}},
		"plugin returns an error":      {impl: testTracedHooks{appErr: &model.AppError{}}, call: command, expected: []string{"id ExecuteCommand error"}},
		"ServeHTTP":                    {call: func(h *hooksTimerLayer, c *Context) { h.ServeHTTP(c, nil, nil) }},
		"ServeMetrics":                 {call: func(h *hooksTimerLayer, c *Context) { h.ServeMetrics(c, nil, nil) }},
	} {
		t.Run(name, func(t *testing.T) {
			tracer := &testHookTracer{sampled: true}
			layer := &hooksTimerLayer{pluginID: "id", hooksImpl: &tc.impl, hooksWithRPCErrImpl: &tc.impl, tracer: tracer}
			c := &Context{RequestId: "request"}
			SetHookParentContext(c, context.Background())

			tc.call(layer, c)
			assert.Equal(t, tc.expected, tracer.calls)
			assert.Equal(t, "request", tc.impl.got.RequestId)
			assert.Nil(t, c.hookCall)
		})
	}

	for name, tc := range map[string]struct {
		tracer hookTracer
		parent context.Context
	}{
		"no tracer":   {parent: context.Background()},
		"no parent":   {tracer: &testHookTracer{sampled: true}},
		"not sampled": {tracer: &testHookTracer{}, parent: context.Background()},
	} {
		t.Run(name, func(t *testing.T) {
			impl := &testTracedHooks{}
			layer := &hooksTimerLayer{hooksImpl: impl, tracer: tc.tracer}
			c := &Context{hookParent: tc.parent}
			layer.MessageHasBeenPosted(c, nil)
			assert.Same(t, c, impl.got)
			if tracer, ok := tc.tracer.(*testHookTracer); ok {
				assert.Empty(t, tracer.calls)
			}
		})
	}

	t.Run("hook that the plugin doesn't implement", func(t *testing.T) {
		tracer := &testHookTracer{sampled: true}
		client := &hooksRPCClient{}
		layer := &hooksTimerLayer{hooksImpl: client, hooksWithRPCErrImpl: client, tracer: tracer}
		c := &Context{hookParent: context.Background()}
		_, _, err := layer.MessageWillBePostedWithRPCErr(c, nil)
		require.NoError(t, err)
		assert.Empty(t, tracer.calls)
	})
}

func TestHookParentIsNotSent(t *testing.T) {
	encode := func(c *Context) []byte {
		var b bytes.Buffer
		require.NoError(t, gob.NewEncoder(&b).Encode(Z_MessageHasBeenPostedArgs{A: c, B: &model.Post{Id: "id"}}))
		return b.Bytes()
	}
	type key struct{}

	plain := &Context{RequestId: "request"}
	traced := &Context{RequestId: "request", hookCall: &hookCall{failed: true}}
	SetHookParentContext(traced, context.WithValue(context.Background(), key{}, "value"))
	assert.Equal(t, encode(plain), encode(traced))
}
