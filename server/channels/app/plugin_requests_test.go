// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

package app

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/gorilla/mux"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/mattermost/mattermost/server/public/model"
	"github.com/mattermost/mattermost/server/public/plugin"
	"github.com/mattermost/mattermost/server/public/shared/mlog"
	"github.com/mattermost/mattermost/server/v8/channels/testlib"
	"github.com/mattermost/mattermost/server/v8/channels/utils/fileutils"
)

func TestServePluginPublicRequest(t *testing.T) {
	installPlugin := func(t *testing.T, th *TestHelper, pluginID string) {
		t.Helper()

		path, _ := fileutils.FindDir("tests")
		fileReader, err := os.Open(filepath.Join(path, fmt.Sprintf("%s.tar.gz", pluginID)))
		require.NoError(t, err)
		defer fileReader.Close()

		_, appErr := th.App.WriteFile(fileReader, getBundleStorePath(pluginID))
		checkNoError(t, appErr)

		appErr = th.App.SyncPlugins()
		checkNoError(t, appErr)

		env := th.App.GetPluginsEnvironment()
		require.NotNil(t, env)

		// Check if installed
		pluginStatus, err := env.Statuses()
		require.NoError(t, err)
		found := false
		for _, pluginStatus := range pluginStatus {
			if pluginStatus.PluginId == pluginID {
				found = true
			}
		}
		require.True(t, found, "failed to find plugin %s in plugin statuses", pluginID)

		appErr = th.App.EnablePlugin(pluginID)
		checkNoError(t, appErr)

		t.Cleanup(func() {
			appErr = th.App.ch.RemovePlugin(pluginID)
			checkNoError(t, appErr)
		})
	}

	t.Run("returns not found when plugins environment is nil", func(t *testing.T) {
		th := Setup(t)
		th.App.UpdateConfig(func(cfg *model.Config) { *cfg.PluginSettings.Enable = true })

		req, err := http.NewRequest(http.MethodGet, "/plugins/plugin_id/public/file.txt", nil)
		require.NoError(t, err)

		rr := httptest.NewRecorder()
		handler := http.HandlerFunc(th.App.ch.ServePluginPublicRequest)
		handler.ServeHTTP(rr, req)

		assert.Equal(t, http.StatusNotFound, rr.Code)
	})

	t.Run("resolves path for valid plugin", func(t *testing.T) {
		th := Setup(t)
		th.App.UpdateConfig(func(cfg *model.Config) { *cfg.PluginSettings.Enable = true })

		path, _ := fileutils.FindDir("tests")
		fileReader, err := os.Open(filepath.Join(path, "testplugin.tar.gz"))
		require.NoError(t, err)
		defer fileReader.Close()

		installPlugin(t, th, "testplugin")

		req, err := http.NewRequest(http.MethodGet, "/plugins/testplugin/public/file.txt", nil)
		require.NoError(t, err)

		rr := httptest.NewRecorder()
		th.App.ch.srv.Router.ServeHTTP(rr, req)

		assert.Equal(t, http.StatusOK, rr.Code)
		body, err := io.ReadAll(rr.Body)
		require.NoError(t, err)
		require.Equal(t, "Hello World!", string(body))
	})

	t.Run("resolves path for valid plugin when subpath configured", func(t *testing.T) {
		// SiteURL must be set before server init so the Router is created with the correct subpath prefix.
		// Using UpdateConfig after Setup would not rebuild the Router.
		th := SetupConfig(t, func(cfg *model.Config) {
			cfg.ServiceSettings.SiteURL = new("http://localhost:8065/subpath")
		})

		installPlugin(t, th, "testplugin")

		req, err := http.NewRequest(http.MethodGet, "/subpath/plugins/testplugin/public/file.txt", nil)
		require.NoError(t, err)

		rr := httptest.NewRecorder()
		th.App.ch.srv.RootRouter.ServeHTTP(rr, req)

		assert.Equal(t, http.StatusOK, rr.Code)
		body, err := io.ReadAll(rr.Body)
		require.NoError(t, err)
		assert.Equal(t, "Hello World!", string(body))
	})

	t.Run("fails for invalid plugin", func(t *testing.T) {
		th := Setup(t)
		th.App.UpdateConfig(func(cfg *model.Config) { *cfg.PluginSettings.Enable = true })

		req, err := http.NewRequest(http.MethodGet, "/plugins/invalidplugin/public/file.txt", nil)
		require.NoError(t, err)

		rr := httptest.NewRecorder()
		th.App.ch.srv.Router.ServeHTTP(rr, req)

		assert.Equal(t, http.StatusNotFound, rr.Code)
	})

	t.Run("fails attempting to break out of path", func(t *testing.T) {
		// SiteURL must be set before server init so the Router is created with the correct subpath prefix.
		// Using UpdateConfig after Setup would not rebuild the Router.
		th := SetupConfig(t, func(cfg *model.Config) {
			cfg.ServiceSettings.SiteURL = new("http://localhost:8065/subpath")
		})

		installPlugin(t, th, "testplugin")
		installPlugin(t, th, "testplugin2")

		req, err := http.NewRequest(http.MethodGet, "/subpath/plugins/testplugin/public/../../testplugin2/file.txt", nil)
		require.NoError(t, err)

		rr := httptest.NewRecorder()
		th.App.ch.srv.RootRouter.ServeHTTP(rr, req)

		require.Equal(t, http.StatusMovedPermanently, rr.Code)
		assert.Equal(t, "/subpath/plugins/testplugin2/file.txt", rr.Header()["Location"][0])
	})
}

// TestUnauthRequestsMFAWarningFix tests the fix for https://mattermost.atlassian.net/browse/MM-63805.
func TestUnauthRequestsMFAWarningFix(t *testing.T) {
	th := Setup(t)

	// Enable MFA and require it
	th.App.UpdateConfig(func(cfg *model.Config) {
		*cfg.ServiceSettings.EnableMultifactorAuthentication = true
		*cfg.ServiceSettings.EnforceMultifactorAuthentication = true
	})
	th.App.Srv().SetLicense(model.NewTestLicense())

	// Setup a buffer to capture logs
	buffer := &mlog.Buffer{}
	err := mlog.AddWriterTarget(th.TestLogger, buffer, true, mlog.StdAll...)
	require.NoError(t, err)

	// Test the fix by simulating an unauthenticated request (no token at all)
	unauthReq := httptest.NewRequest(http.MethodGet, "/plugins/foo/bar", nil)
	unauthReq = mux.SetURLVars(unauthReq, map[string]string{"plugin_id": "foo"})

	// Handler function for the plugin request
	handlerCalled := false
	handler := func(_ *plugin.Context, _ http.ResponseWriter, r *http.Request) {
		handlerCalled = true
		// Verify URL path was properly stripped
		require.Equal(t, "/bar", r.URL.Path)
		// Verify no user ID header (indicating the request is unauthenticated)
		require.Empty(t, r.Header.Get("Mattermost-User-Id"))
	}

	// Call servePluginRequest directly
	th.App.ch.servePluginRequest(nil, unauthReq, handler)

	// Verify the handler was actually called
	require.True(t, handlerCalled, "Plugin request handler should be called")

	// Check the logs for the MFA warning
	err = th.TestLogger.Flush()
	require.NoError(t, err)
	entries := testlib.ParseLogEntries(t, buffer)
	for _, e := range entries {
		if e.Msg == "Treating session as unauthenticated since MFA required" {
			assert.Fail(t, "MFA warning should not be logged for unauthenticated requests")
		}
		if e.Msg == "Token in plugin request is invalid. Treating request as unauthenticated" {
			assert.Fail(t, "MFA warning should not be logged for unauthenticated requests")
		}
	}
}

func TestServePluginRequest(t *testing.T) {
	mainHelper.Parallel(t)
	th := Setup(t).InitBasic(t)

	session, err := th.App.CreateSession(th.Context, &model.Session{
		UserId: th.BasicUser.Id,
	})
	require.Nil(t, err)

	t.Run("Plugins are disabled", func(t *testing.T) {
		th.App.UpdateConfig(func(cfg *model.Config) { *cfg.PluginSettings.Enable = false })
		t.Cleanup(func() {
			th.App.UpdateConfig(func(cfg *model.Config) { *cfg.PluginSettings.Enable = true })
		})

		w := httptest.NewRecorder()
		r := httptest.NewRequest(http.MethodGet, "/plugins/foo/bar", nil)
		th.App.ch.ServePluginRequest(w, r)
		assert.Equal(t, http.StatusNotImplemented, w.Result().StatusCode)
	})

	t.Run("unauthenticated request", func(t *testing.T) {
		req := httptest.NewRequest(http.MethodGet, "/plugins/testplugin/endpoint", nil)
		req = mux.SetURLVars(req, map[string]string{"plugin_id": "testplugin"})
		rr := httptest.NewRecorder()

		handlerCalled := false
		mockHandler := func(ctx *plugin.Context, w http.ResponseWriter, r *http.Request) {
			handlerCalled = true
			assert.Empty(t, r.Header.Get("Mattermost-User-Id"))
			assert.Empty(t, ctx.SessionId)
			assert.NotEmpty(t, ctx.RequestId)
		}

		th.App.ch.servePluginRequest(rr, req, mockHandler)
		require.True(t, handlerCalled)
	})

	t.Run("bearer token authentication", func(t *testing.T) {
		req := httptest.NewRequest(http.MethodGet, "/plugins/testplugin/endpoint", nil)
		req = mux.SetURLVars(req, map[string]string{"plugin_id": "testplugin"})
		req.Header.Set(model.HeaderAuth, model.HeaderBearer+" "+session.Token)
		rr := httptest.NewRecorder()

		handlerCalled := false
		mockHandler := func(ctx *plugin.Context, w http.ResponseWriter, r *http.Request) {
			handlerCalled = true
			assert.Equal(t, th.BasicUser.Id, r.Header.Get("Mattermost-User-Id"))
			assert.Equal(t, session.Id, ctx.SessionId)
		}

		th.App.ch.servePluginRequest(rr, req, mockHandler)
		require.True(t, handlerCalled)

		// Test again with lower case header prefix
		handlerCalled = false
		req.Header.Set(model.HeaderAuth, "bearer "+session.Token)
		th.App.ch.servePluginRequest(rr, req, mockHandler)
		require.True(t, handlerCalled)
	})

	t.Run("token header authentication", func(t *testing.T) {
		req := httptest.NewRequest(http.MethodGet, "/plugins/testplugin/endpoint", nil)
		req = mux.SetURLVars(req, map[string]string{"plugin_id": "testplugin"})
		req.Header.Set(model.HeaderAuth, model.HeaderToken+" "+session.Token)
		rr := httptest.NewRecorder()

		handlerCalled := false
		mockHandler := func(ctx *plugin.Context, w http.ResponseWriter, r *http.Request) {
			handlerCalled = true
			assert.Equal(t, th.BasicUser.Id, r.Header.Get("Mattermost-User-Id"))
			assert.Equal(t, session.Id, ctx.SessionId)
		}

		th.App.ch.servePluginRequest(rr, req, mockHandler)
		require.True(t, handlerCalled)

		// Test again with upper case header prefix
		handlerCalled = false
		req.Header.Set(model.HeaderAuth, "TOKEN "+session.Token)
		th.App.ch.servePluginRequest(rr, req, mockHandler)
		require.True(t, handlerCalled)
	})

	t.Run("cookie authentication", func(t *testing.T) {
		req := httptest.NewRequest(http.MethodGet, "/plugins/testplugin/endpoint", nil)
		req = mux.SetURLVars(req, map[string]string{"plugin_id": "testplugin"})
		req.AddCookie(&http.Cookie{
			Name:  model.SessionCookieToken,
			Value: session.Token,
		})
		rr := httptest.NewRecorder()

		handlerCalled := false
		mockHandler := func(ctx *plugin.Context, w http.ResponseWriter, r *http.Request) {
			handlerCalled = true
			assert.Equal(t, th.BasicUser.Id, r.Header.Get("Mattermost-User-Id"))
			assert.Equal(t, session.Id, ctx.SessionId)
		}

		th.App.ch.servePluginRequest(rr, req, mockHandler)
		require.True(t, handlerCalled)
	})

	t.Run("query parameter authentication", func(t *testing.T) {
		req := httptest.NewRequest(http.MethodGet, "/plugins/testplugin/endpoint?access_token="+session.Token, nil)
		req = mux.SetURLVars(req, map[string]string{"plugin_id": "testplugin"})
		rr := httptest.NewRecorder()

		handlerCalled := false
		mockHandler := func(ctx *plugin.Context, w http.ResponseWriter, r *http.Request) {
			handlerCalled = true
			assert.Equal(t, th.BasicUser.Id, r.Header.Get("Mattermost-User-Id"))
			assert.Equal(t, session.Id, ctx.SessionId)
			// Verify access_token is removed from query parameters
			assert.Empty(t, r.URL.Query().Get("access_token"))
		}

		th.App.ch.servePluginRequest(rr, req, mockHandler)
		require.True(t, handlerCalled)
	})

	t.Run("invalid token - treats as unauthenticated", func(t *testing.T) {
		const invalidToken = "notarealtoken-abc123"

		buffer := &mlog.Buffer{}
		err := mlog.AddWriterTarget(th.TestLogger, buffer, true, mlog.StdAll...)
		require.NoError(t, err)

		req := httptest.NewRequest(http.MethodGet, "/plugins/testplugin/endpoint", nil)
		req = mux.SetURLVars(req, map[string]string{"plugin_id": "testplugin"})
		req.Header.Set(model.HeaderAuth, model.HeaderBearer+" "+invalidToken)
		rr := httptest.NewRecorder()

		handlerCalled := false
		mockHandler := func(ctx *plugin.Context, w http.ResponseWriter, r *http.Request) {
			handlerCalled = true
			assert.Empty(t, r.Header.Get("Mattermost-User-Id"))
			assert.Empty(t, ctx.SessionId)
		}

		th.App.ch.servePluginRequest(rr, req, mockHandler)
		require.True(t, handlerCalled)

		err = th.TestLogger.Flush()
		require.NoError(t, err)

		logOutput := buffer.String()
		assert.NotContains(t, logOutput, invalidToken)

		foundInvalidTokenLog := false
		for _, e := range testlib.ParseLogEntries(t, strings.NewReader(logOutput)) {
			if e.Msg == "Token in plugin request is invalid. Treating request as unauthenticated" {
				foundInvalidTokenLog = true
				break
			}
		}
		require.True(t, foundInvalidTokenLog, "expected invalid-token debug log")
	})

	t.Run("MFA required - treats as unauthenticated", func(t *testing.T) {
		// Enable MFA requirement
		th.App.UpdateConfig(func(cfg *model.Config) {
			*cfg.ServiceSettings.EnableMultifactorAuthentication = true
			*cfg.ServiceSettings.EnforceMultifactorAuthentication = true
		})
		th.App.Srv().SetLicense(model.NewTestLicense())
		t.Cleanup(func() {
			th.App.UpdateConfig(func(cfg *model.Config) {
				*cfg.ServiceSettings.EnableMultifactorAuthentication = false
				*cfg.ServiceSettings.EnforceMultifactorAuthentication = false
			})
		})

		buffer := &mlog.Buffer{}
		require.NoError(t, mlog.AddWriterTarget(th.TestLogger, buffer, true, mlog.StdAll...))

		req := httptest.NewRequest(http.MethodGet, "/plugins/testplugin/endpoint", nil)
		req = mux.SetURLVars(req, map[string]string{"plugin_id": "testplugin"})
		req.Header.Set(model.HeaderAuth, model.HeaderBearer+" "+session.Token)
		rr := httptest.NewRecorder()

		handlerCalled := false
		mockHandler := func(ctx *plugin.Context, w http.ResponseWriter, r *http.Request) {
			handlerCalled = true
			assert.Empty(t, r.Header.Get("Mattermost-User-Id"))
			assert.Empty(t, ctx.SessionId)
		}

		th.App.ch.servePluginRequest(rr, req, mockHandler)
		require.True(t, handlerCalled)

		require.NoError(t, th.TestLogger.Flush())
		var mfaLines []string
		for line := range strings.SplitSeq(buffer.String(), "\n") {
			if strings.Contains(line, `"msg":"Treating session as unauthenticated since MFA required"`) {
				mfaLines = append(mfaLines, line)
			}
		}
		require.Len(t, mfaLines, 1)
		line := mfaLines[0]
		assert.Contains(t, line, `"level":"debug"`)
		assert.Equal(t, 1, strings.Count(line, `"plugin_id":"testplugin"`))
		assert.Equal(t, 1, strings.Count(line, `"user_id":"`+th.BasicUser.Id+`"`))
		assert.Equal(t, 1, strings.Count(line, `"error":"`))
	})

	t.Run("header and cookie cleanup", func(t *testing.T) {
		req := httptest.NewRequest(http.MethodGet, "/plugins/testplugin/endpoint", nil)
		req = mux.SetURLVars(req, map[string]string{"plugin_id": "testplugin"})
		req.Header.Set(model.HeaderAuth, model.HeaderBearer+" "+session.Token)
		req.Header.Set("Mattermost-Plugin-ID", model.CoreServerPluginID)
		req.Header.Set("Mattermost-User-Id", "evil-user")
		req.AddCookie(&http.Cookie{Name: "other_cookie", Value: "keep_me"})
		req.AddCookie(&http.Cookie{Name: "another_cookie", Value: "keep_me_too"})
		req.Header.Set("Referer", "https://evil.com")
		rr := httptest.NewRecorder()

		handlerCalled := false
		mockHandler := func(ctx *plugin.Context, w http.ResponseWriter, r *http.Request) {
			handlerCalled = true

			assert.Equal(t, th.BasicUser.Id, r.Header.Get("Mattermost-User-Id"))
			assert.Equal(t, session.Id, ctx.SessionId)

			assert.Empty(t, r.Header.Get("Mattermost-Plugin-ID"))
			assert.Empty(t, r.Header.Get(model.HeaderAuth))
			assert.Empty(t, r.Header.Get("Referer"))

			// Verify that legitimate cookies are preserved (but not session cookies)
			cookies := r.Cookies()
			cookieNames := make([]string, len(cookies))
			for i, cookie := range cookies {
				cookieNames[i] = cookie.Name
			}
			// Session token cookie should be filtered out
			assert.NotContains(t, cookieNames, model.SessionCookieToken)
			// Other cookies should remain
			assert.Contains(t, cookieNames, "other_cookie")
			assert.Contains(t, cookieNames, "another_cookie")
		}

		th.App.ch.servePluginRequest(rr, req, mockHandler)
		require.True(t, handlerCalled)
	})

	t.Run("nested URL path", func(t *testing.T) {
		req := httptest.NewRequest(http.MethodGet, "/plugins/testplugin/some/deep/path", nil)
		req = mux.SetURLVars(req, map[string]string{"plugin_id": "testplugin"})
		rr := httptest.NewRecorder()

		handlerCalled := false
		mockHandler := func(ctx *plugin.Context, w http.ResponseWriter, r *http.Request) {
			handlerCalled = true
			// Path should be stripped of the plugin prefix
			assert.Equal(t, "/some/deep/path", r.URL.Path)
		}

		th.App.ch.servePluginRequest(rr, req, mockHandler)
		require.True(t, handlerCalled)
	})

	t.Run("context creation with correct fields", func(t *testing.T) {
		req := httptest.NewRequest(http.MethodGet, "/plugins/testplugin/endpoint", nil)
		req = mux.SetURLVars(req, map[string]string{"plugin_id": "testplugin"})
		req.Header.Set(model.HeaderAuth, model.HeaderBearer+" "+session.Token)
		req.Header.Set("Accept-Language", "en-US,en;q=0.9")
		req.Header.Set("User-Agent", "TestAgent/1.0")
		rr := httptest.NewRecorder()

		handlerCalled := false
		mockHandler := func(ctx *plugin.Context, w http.ResponseWriter, r *http.Request) {
			handlerCalled = true
			assert.NotEmpty(t, ctx.RequestId)
			assert.NotEmpty(t, ctx.IPAddress)
			assert.Equal(t, "en-US,en;q=0.9", ctx.AcceptLanguage)
			assert.Equal(t, "TestAgent/1.0", ctx.UserAgent)
			assert.Equal(t, th.BasicUser.Id, r.Header.Get("Mattermost-User-Id"))
			assert.Equal(t, session.Id, ctx.SessionId)
		}

		th.App.ch.servePluginRequest(rr, req, mockHandler)
		require.True(t, handlerCalled)
	})

	t.Run("connection id passed to plugin context", func(t *testing.T) {
		connectionId := "test-connection-id-abc123"
		req := httptest.NewRequest(http.MethodGet, "/plugins/testplugin/endpoint", nil)
		req = mux.SetURLVars(req, map[string]string{"plugin_id": "testplugin"})
		req.Header.Set(model.ConnectionId, connectionId)
		rr := httptest.NewRecorder()

		handlerCalled := false
		mockHandler := func(ctx *plugin.Context, w http.ResponseWriter, r *http.Request) {
			handlerCalled = true
			assert.Equal(t, connectionId, ctx.ConnectionId)
		}

		th.App.ch.servePluginRequest(rr, req, mockHandler)
		require.True(t, handlerCalled)
	})

	t.Run("empty connection id when header not present", func(t *testing.T) {
		req := httptest.NewRequest(http.MethodGet, "/plugins/testplugin/endpoint", nil)
		req = mux.SetURLVars(req, map[string]string{"plugin_id": "testplugin"})
		rr := httptest.NewRecorder()

		handlerCalled := false
		mockHandler := func(ctx *plugin.Context, w http.ResponseWriter, r *http.Request) {
			handlerCalled = true
			assert.Empty(t, ctx.ConnectionId)
		}

		th.App.ch.servePluginRequest(rr, req, mockHandler)
		require.True(t, handlerCalled)
	})

	t.Run("subpath handling", func(t *testing.T) {
		// Set up with subpath
		th.App.UpdateConfig(func(cfg *model.Config) { *cfg.ServiceSettings.SiteURL = "http://localhost:8065/subpath" })
		t.Cleanup(func() {
			th.App.UpdateConfig(func(cfg *model.Config) { *cfg.ServiceSettings.SiteURL = "http://localhost:8065" })
		})

		req := httptest.NewRequest(http.MethodGet, "/subpath/plugins/testplugin/endpoint", nil)
		req = mux.SetURLVars(req, map[string]string{"plugin_id": "testplugin"})
		rr := httptest.NewRecorder()

		handlerCalled := false
		mockHandler := func(ctx *plugin.Context, w http.ResponseWriter, r *http.Request) {
			handlerCalled = true
			// Path should be stripped of both subpath and plugin prefix
			assert.Equal(t, "/endpoint", r.URL.Path)
		}

		th.App.ch.servePluginRequest(rr, req, mockHandler)
		require.True(t, handlerCalled)
	})

	t.Run("CSRF validation for cookie auth POST request", func(t *testing.T) {
		req := httptest.NewRequest(http.MethodPost, "/plugins/testplugin/endpoint", nil)
		req = mux.SetURLVars(req, map[string]string{"plugin_id": "testplugin"})
		req.AddCookie(&http.Cookie{
			Name:  model.SessionCookieToken,
			Value: session.Token,
		})
		req.Header.Set(model.HeaderCsrfToken, session.GetCSRF())
		rr := httptest.NewRecorder()

		handlerCalled := false
		mockHandler := func(ctx *plugin.Context, w http.ResponseWriter, r *http.Request) {
			handlerCalled = true
			assert.Equal(t, th.BasicUser.Id, r.Header.Get("Mattermost-User-Id"))
			assert.Equal(t, session.Id, ctx.SessionId)
		}

		th.App.ch.servePluginRequest(rr, req, mockHandler)
		require.True(t, handlerCalled)
	})

	t.Run("CSRF validation fails for cookie auth POST request", func(t *testing.T) {
		req := httptest.NewRequest(http.MethodPost, "/plugins/testplugin/endpoint", nil)
		req = mux.SetURLVars(req, map[string]string{"plugin_id": "testplugin"})
		req.AddCookie(&http.Cookie{
			Name:  model.SessionCookieToken,
			Value: session.Token,
		})
		req.Header.Set(model.HeaderCsrfToken, "invalid-csrf-token")
		rr := httptest.NewRecorder()

		handlerCalled := false
		mockHandler := func(ctx *plugin.Context, w http.ResponseWriter, r *http.Request) {
			handlerCalled = true
			// Should not have user ID header due to CSRF failure
			assert.Empty(t, r.Header.Get("Mattermost-User-Id"))
			assert.Empty(t, ctx.SessionId)
		}

		th.App.ch.servePluginRequest(rr, req, mockHandler)
		require.True(t, handlerCalled)
	})

	t.Run("oversized cookie auth POST without CSRF header returns 413 and is not forwarded", func(t *testing.T) {
		th.App.UpdateConfig(func(cfg *model.Config) { *cfg.ServiceSettings.MaximumPayloadSizeBytes = 1 })
		t.Cleanup(func() {
			th.App.UpdateConfig(func(cfg *model.Config) { *cfg.ServiceSettings.MaximumPayloadSizeBytes = 300000 })
		})

		body := strings.NewReader(strings.Repeat("a", 2048))
		req := httptest.NewRequest(http.MethodPost, "/plugins/testplugin/endpoint", body)
		req = mux.SetURLVars(req, map[string]string{"plugin_id": "testplugin"})
		req.AddCookie(&http.Cookie{
			Name:  model.SessionCookieToken,
			Value: session.Token,
		})
		rr := httptest.NewRecorder()

		handlerCalled := false
		mockHandler := func(ctx *plugin.Context, w http.ResponseWriter, r *http.Request) {
			handlerCalled = true
		}

		th.App.ch.servePluginRequest(rr, req, mockHandler)
		assert.Equal(t, http.StatusRequestEntityTooLarge, rr.Code)
		assert.False(t, handlerCalled)
	})

	t.Run("third-party use of Authorization header preserved", func(t *testing.T) {
		req := httptest.NewRequest(http.MethodPost, "/plugins/testplugin/endpoint", nil)
		req.Header.Set(model.HeaderAuth, "Bearer 3rd-party-token")
		rr := httptest.NewRecorder()

		handlerCalled := false
		mockHandler := func(ctx *plugin.Context, w http.ResponseWriter, r *http.Request) {
			handlerCalled = true
			// Should still have the authorization header
			assert.Equal(t, "Bearer 3rd-party-token", r.Header.Get(model.HeaderAuth))
		}

		th.App.ch.servePluginRequest(rr, req, mockHandler)
		require.True(t, handlerCalled)
	})
}

func TestValidateCSRFForPluginRequest(t *testing.T) {
	th := Setup(t)

	const testMaxBodyBytes = 1024 * 1024

	t.Run("skip CSRF for non-cookie auth", func(t *testing.T) {
		session := &model.Session{Id: "sessionid", UserId: "userid", Token: "token"}
		session.GenerateCSRF()
		req := httptest.NewRequest(http.MethodPost, "/test", nil)

		result, _ := validateCSRFForPluginRequest(th.Context, httptest.NewRecorder(), req, session, false, false, testMaxBodyBytes)
		assert.True(t, result)
	})

	t.Run("skip CSRF for GET requests", func(t *testing.T) {
		session := &model.Session{Id: "sessionid", UserId: "userid", Token: "token"}
		session.GenerateCSRF()
		req := httptest.NewRequest(http.MethodGet, "/test", nil)

		result, _ := validateCSRFForPluginRequest(th.Context, httptest.NewRecorder(), req, session, true, false, testMaxBodyBytes)
		assert.True(t, result)
	})

	t.Run("valid CSRF token in header", func(t *testing.T) {
		session := &model.Session{Id: "sessionid", UserId: "userid", Token: "token"}
		expectedToken := session.GenerateCSRF()
		req := httptest.NewRequest(http.MethodPost, "/test", nil)
		req.Header.Set(model.HeaderCsrfToken, expectedToken)

		result, _ := validateCSRFForPluginRequest(th.Context, httptest.NewRecorder(), req, session, true, false, testMaxBodyBytes)
		assert.True(t, result)
	})

	t.Run("invalid CSRF token in header", func(t *testing.T) {
		session := &model.Session{Id: "sessionid", UserId: "userid", Token: "token"}
		session.GenerateCSRF()
		req := httptest.NewRequest(http.MethodPost, "/test", nil)
		req.Header.Set(model.HeaderCsrfToken, "invalid-token")

		result, _ := validateCSRFForPluginRequest(th.Context, httptest.NewRecorder(), req, session, true, false, testMaxBodyBytes)
		assert.False(t, result)
	})

	t.Run("valid CSRF token in form data", func(t *testing.T) {
		session := &model.Session{Id: "sessionid", UserId: "userid", Token: "token"}
		expectedToken := session.GetCSRF()
		formData := "csrf=" + expectedToken + "&other=value"
		req := httptest.NewRequest(http.MethodPost, "/test", strings.NewReader(formData))
		req.Header.Set("Content-Type", "application/x-www-form-urlencoded")

		result, _ := validateCSRFForPluginRequest(th.Context, httptest.NewRecorder(), req, session, true, false, testMaxBodyBytes)
		assert.True(t, result)
	})

	t.Run("oversized form body is rejected as too large", func(t *testing.T) {
		const smallMaxBodyBytes = 128

		session := &model.Session{Id: "sessionid", UserId: "userid", Token: "token"}
		expectedToken := session.GenerateCSRF()
		formData := "filler=" + strings.Repeat("a", smallMaxBodyBytes) + "&csrf=" + expectedToken
		req := httptest.NewRequest(http.MethodPost, "/test", strings.NewReader(formData))
		req.Header.Set("Content-Type", "application/x-www-form-urlencoded")

		valid, err := validateCSRFForPluginRequest(th.Context, httptest.NewRecorder(), req, session, true, false, smallMaxBodyBytes)
		assert.False(t, valid)
		var maxBytesErr *http.MaxBytesError
		assert.ErrorAs(t, err, &maxBytesErr)
	})

	t.Run("oversized form body with early csrf token is rejected, not accepted with truncated data", func(t *testing.T) {
		const smallMaxBodyBytes = 64

		session := &model.Session{Id: "sessionid", UserId: "userid", Token: "token"}
		expectedToken := session.GenerateCSRF()
		// A valid token up front must not let an over-limit body through with truncated data.
		formData := "csrf=" + expectedToken + "&filler=" + strings.Repeat("a", smallMaxBodyBytes)
		req := httptest.NewRequest(http.MethodPost, "/test", strings.NewReader(formData))
		req.Header.Set("Content-Type", "application/x-www-form-urlencoded")

		valid, err := validateCSRFForPluginRequest(th.Context, httptest.NewRecorder(), req, session, true, false, smallMaxBodyBytes)
		assert.False(t, valid)
		var maxBytesErr *http.MaxBytesError
		assert.ErrorAs(t, err, &maxBytesErr)
	})

	t.Run("oversized body with valid csrf header is not read or capped", func(t *testing.T) {
		const smallMaxBodyBytes = 64

		session := &model.Session{Id: "sessionid", UserId: "userid", Token: "token"}
		expectedToken := session.GenerateCSRF()
		body := strings.Repeat("a", smallMaxBodyBytes*4)
		req := httptest.NewRequest(http.MethodPost, "/test", strings.NewReader(body))
		req.Header.Set(model.HeaderCsrfToken, expectedToken)

		valid, err := validateCSRFForPluginRequest(th.Context, httptest.NewRecorder(), req, session, true, false, smallMaxBodyBytes)
		assert.True(t, valid)
		require.NoError(t, err)

		// The header path must leave the body untouched for the plugin to stream.
		read, err := io.ReadAll(req.Body)
		require.NoError(t, err)
		assert.Len(t, read, smallMaxBodyBytes*4)
	})

	t.Run("XMLHttpRequest with strict enforcement disabled", func(t *testing.T) {
		th.App.UpdateConfig(func(cfg *model.Config) {
			*cfg.ServiceSettings.ExperimentalStrictCSRFEnforcement = false
		})

		session := &model.Session{Id: "sessionid", UserId: "userid", Token: "token"}
		session.GenerateCSRF()
		req := httptest.NewRequest(http.MethodPost, "/test", nil)
		req.Header.Set(model.HeaderRequestedWith, model.HeaderRequestedWithXML)

		result, _ := validateCSRFForPluginRequest(th.Context, httptest.NewRecorder(), req, session, true, false, testMaxBodyBytes)
		assert.True(t, result)
	})

	t.Run("XMLHttpRequest with strict enforcement enabled", func(t *testing.T) {
		th.App.UpdateConfig(func(cfg *model.Config) {
			*cfg.ServiceSettings.ExperimentalStrictCSRFEnforcement = true
		})

		session := &model.Session{Id: "sessionid", UserId: "userid", Token: "token"}
		session.GenerateCSRF()
		req := httptest.NewRequest(http.MethodPost, "/test", nil)
		req.Header.Set(model.HeaderRequestedWith, model.HeaderRequestedWithXML)

		result, _ := validateCSRFForPluginRequest(th.Context, httptest.NewRecorder(), req, session, true, true, testMaxBodyBytes)
		assert.False(t, result)
	})
}

// A plugin's state is already running while its OnActivate runs, but it can't
// take inter-plugin requests yet. Status and inter-plugin requests must say so,
// so callers wait instead of treating it as a missing plugin.
func TestPluginStartingDuringOnActivate(t *testing.T) {
	mainHelper.Parallel(t)
	th := Setup(t)

	buffer := &mlog.Buffer{}
	require.NoError(t, mlog.AddWriterTarget(th.TestLogger, buffer, true, mlog.StdAll...))
	token := model.NewId()

	tearDown, pluginIDs, activationErrors := SetAppEnvironmentWithPlugins(t, []string{`
		package main

		import (
			"net/http"
			"strconv"

			"github.com/mattermost/mattermost/server/public/plugin"
		)

		type MyPlugin struct {
			plugin.MattermostPlugin
		}

		func (p *MyPlugin) OnActivate() error {
			manifests, appErr := p.API.GetPlugins()
			if appErr != nil || len(manifests) != 1 {
				return appErr
			}
			id := manifests[0].Id

			status, appErr := p.API.GetPluginStatus(id)
			if appErr != nil {
				return appErr
			}
			p.API.KVSet("state", []byte(strconv.Itoa(status.State)))

			req, _ := http.NewRequest(http.MethodGet, "/"+id+"/ping?access_token=` + token + `", nil)
			resp := p.API.PluginHTTP(req)
			if resp != nil {
				resp.Body.Close()
				p.API.KVSet("request_status", []byte(strconv.Itoa(resp.StatusCode)))
			}
			return nil
		}

		func (p *MyPlugin) ServeHTTP(_ *plugin.Context, w http.ResponseWriter, _ *http.Request) {
			w.Write([]byte("pong"))
		}

		func main() {
			plugin.ClientMain(&MyPlugin{})
		}
	`}, th.App, th.NewPluginAPI)
	defer tearDown()
	require.Len(t, pluginIDs, 1)
	require.NoError(t, activationErrors[0])
	pluginID := pluginIDs[0]

	require.NoError(t, th.TestLogger.Flush())
	logs := buffer.String()
	require.Contains(t, logs, "still starting", "the starting-plugin request was never logged")
	assert.NotContains(t, logs, token, "the query string can carry an access_token")

	getKey := func(key string) string {
		value, err := th.App.GetPluginKey(pluginID, key)
		require.NoError(t, err)
		return string(value)
	}
	assert.Equal(t, fmt.Sprint(model.PluginStateStarting), getKey("state"))
	assert.Equal(t, fmt.Sprint(http.StatusServiceUnavailable), getKey("request_status"))

	status, appErr := th.App.GetPluginStatus(pluginID)
	require.Nil(t, appErr)
	assert.Equal(t, model.PluginStateRunning, status.State, "the plugin is running once OnActivate returns")
}

// MM-70121: a plugin id that does not resolve must not drag the request's query
// string, which can carry an access_token, into the log.
func TestServePluginRequestUnknownPluginDoesNotLogQueryString(t *testing.T) {
	mainHelper.Parallel(t)
	th := Setup(t)

	testCases := []struct {
		name    string
		path    string
		wantLog string
		serve   func(w http.ResponseWriter, r *http.Request)
	}{
		{
			name:    "external request",
			path:    "/plugins/unknownplugin/endpoint",
			wantLog: "Access to route for non-existent plugin",
			serve:   th.App.ch.ServePluginRequest,
		},
		{
			name:    "internal request",
			path:    "/endpoint",
			wantLog: "Access to route for non-existent plugin in internal plugin request",
			serve: func(w http.ResponseWriter, r *http.Request) {
				th.App.ServeInternalPluginRequest("", w, r, "sourceplugin", "unknownplugin")
			},
		},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			buffer := &mlog.Buffer{}
			require.NoError(t, mlog.AddWriterTarget(th.TestLogger, buffer, true, mlog.StdAll...))

			token := model.NewId()
			req := httptest.NewRequest(http.MethodGet, tc.path+"?access_token="+token, nil)
			req = mux.SetURLVars(req, map[string]string{"plugin_id": "unknownplugin"})
			rr := httptest.NewRecorder()

			tc.serve(rr, req)
			require.Equal(t, http.StatusNotFound, rr.Code)
			require.NoError(t, th.TestLogger.Flush())

			logs := buffer.String()
			require.Contains(t, logs, tc.wantLog, "the unresolved plugin id was never logged")
			assert.Contains(t, logs, `"url":"`+tc.path+`"`)
			assert.NotContains(t, logs, token)
		})
	}
}

// The plugin process receives the request's RequestURI over RPC, so the
// access_token stripped from the URL must not survive there either.
func TestServePluginRequestDoesNotExposeAccessTokenToPlugin(t *testing.T) {
	mainHelper.Parallel(t)
	th := Setup(t).InitBasic(t)

	tearDown, pluginIDs, activationErrors := SetAppEnvironmentWithPlugins(t, []string{`
		package main

		import (
			"encoding/json"
			"net/http"

			"github.com/mattermost/mattermost/server/public/plugin"
		)

		type MyPlugin struct {
			plugin.MattermostPlugin
		}

		func (p *MyPlugin) ServeHTTP(_ *plugin.Context, w http.ResponseWriter, r *http.Request) {
			w.Header().Set("Content-Type", "application/json")
			json.NewEncoder(w).Encode(map[string]string{
				"request_uri": r.RequestURI,
				"url":         r.URL.String(),
				"raw_query":   r.URL.RawQuery,
			})
		}

		func main() {
			plugin.ClientMain(&MyPlugin{})
		}
	`}, th.App, th.NewPluginAPI)
	defer tearDown()
	require.Len(t, pluginIDs, 1)
	require.NoError(t, activationErrors[0])
	pluginID := pluginIDs[0]

	session, appErr := th.App.CreateSession(th.Context, &model.Session{
		UserId: th.BasicUser.Id,
	})
	require.Nil(t, appErr)

	type received struct {
		RequestURI string `json:"request_uri"`
		URL        string `json:"url"`
		RawQuery   string `json:"raw_query"`
	}

	serve := func(t *testing.T, target string) received {
		t.Helper()
		req := httptest.NewRequest(http.MethodGet, target, nil)
		req = mux.SetURLVars(req, map[string]string{"plugin_id": pluginID})
		rr := httptest.NewRecorder()

		th.App.ch.ServePluginRequest(rr, req)
		require.Equal(t, http.StatusOK, rr.Code, rr.Body.String())

		var got received
		require.NoError(t, json.Unmarshal(rr.Body.Bytes(), &got), rr.Body.String())
		return got
	}

	routePrefix := "/plugins/" + pluginID + "/endpoint"

	testCases := []struct {
		name  string
		token string
	}{
		{name: "valid session token", token: session.Token},
		{name: "unknown token", token: model.NewId()},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			got := serve(t, routePrefix+"?access_token="+tc.token)

			assert.NotContains(t, got.URL, tc.token)
			assert.NotContains(t, got.RawQuery, tc.token)
			assert.NotContains(t, got.RequestURI, tc.token, "plugin received the token in RequestURI")
			assert.NotContains(t, got.RequestURI, "access_token", "plugin received access_token in RequestURI")
		})
	}

	t.Run("other query parameters are preserved", func(t *testing.T) {
		token := model.NewId()
		got := serve(t, routePrefix+"?foo=bar&access_token="+token)

		assert.Contains(t, got.RawQuery, "foo=bar")
		assert.Contains(t, got.RequestURI, "foo=bar")
		assert.True(t, strings.HasPrefix(got.RequestURI, routePrefix), "RequestURI %q should keep the %q prefix", got.RequestURI, routePrefix)
	})
}

func TestServePluginRequestAccessTokenEdgeCases(t *testing.T) {
	mainHelper.Parallel(t)
	th := Setup(t).InitBasic(t)

	tearDown, pluginIDs, activationErrors := SetAppEnvironmentWithPlugins(t, []string{`
		package main

		import (
			"encoding/json"
			"io"
			"net/http"

			"github.com/mattermost/mattermost/server/public/plugin"
		)

		type MyPlugin struct {
			plugin.MattermostPlugin
		}

		func (p *MyPlugin) ServeHTTP(c *plugin.Context, w http.ResponseWriter, r *http.Request) {
			body, _ := io.ReadAll(r.Body)
			w.Header().Set("Content-Type", "application/json")
			json.NewEncoder(w).Encode(map[string]any{
				"request_uri": r.RequestURI,
				"url":         r.URL.String(),
				"path":        r.URL.Path,
				"raw_query":   r.URL.RawQuery,
				"host":        r.Host,
				"header":      r.Header,
				"user_id":     r.Header.Get("Mattermost-User-Id"),
				"body":        string(body),
			})
		}

		func main() {
			plugin.ClientMain(&MyPlugin{})
		}
	`}, th.App, th.NewPluginAPI)
	defer tearDown()
	require.Len(t, pluginIDs, 1)
	require.NoError(t, activationErrors[0])
	pluginID := pluginIDs[0]

	session, appErr := th.App.CreateSession(th.Context, &model.Session{
		UserId: th.BasicUser.Id,
	})
	require.Nil(t, appErr)

	type received struct {
		RequestURI string              `json:"request_uri"`
		URL        string              `json:"url"`
		Path       string              `json:"path"`
		RawQuery   string              `json:"raw_query"`
		Host       string              `json:"host"`
		Header     map[string][]string `json:"header"`
		UserID     string              `json:"user_id"`
		Body       string              `json:"body"`
	}

	serve := func(t *testing.T, req *http.Request) received {
		t.Helper()
		req = mux.SetURLVars(req, map[string]string{"plugin_id": pluginID})
		rr := httptest.NewRecorder()

		th.App.ch.ServePluginRequest(rr, req)
		require.Equal(t, http.StatusOK, rr.Code, rr.Body.String())

		var got received
		require.NoError(t, json.Unmarshal(rr.Body.Bytes(), &got), rr.Body.String())
		return got
	}

	assertTokenAbsent := func(t *testing.T, got received, token string) {
		t.Helper()
		assert.NotContains(t, got.RequestURI, token, "RequestURI")
		assert.NotContains(t, got.URL, token, "URL")
		assert.NotContains(t, got.RawQuery, token, "RawQuery")
		assert.NotContains(t, got.Host, token, "Host")
		for name, values := range got.Header {
			for _, v := range values {
				assert.NotContains(t, v, token, "header %s", name)
			}
		}
	}

	routePrefix := "/plugins/" + pluginID + "/endpoint"

	t.Run("query encodings", func(t *testing.T) {
		testCases := []struct {
			name         string
			query        func(token string) string
			wantUserID   bool
			wantInQuery  string
			wantNotInURI string
		}{
			{name: "percent-encoded key", query: func(token string) string { return "access%5Ftoken=" + token }, wantUserID: true, wantNotInURI: "access%5Ftoken"},
			{name: "repeated key", query: func(token string) string { return "access_token=" + token + "&x=1&access_token=" + token }, wantUserID: true, wantInQuery: "x=1"},
			{name: "semicolon separated", query: func(token string) string { return "access_token=" + token + ";x=1" }},
			{name: "malformed escape", query: func(token string) string { return "access_token=" + token + "%zz&y=2" }, wantInQuery: "y=2"},
			{name: "plus in value", query: func(token string) string { return "access_token=" + token + "+&y=2" }, wantInQuery: "y=2"},
			{name: "token after fragment marker", query: func(token string) string { return "y=2&access_token=" + token + "#frag" }, wantInQuery: "y=2"},
			{name: "empty key name prefix", query: func(token string) string { return "=x&access_token=" + token }, wantUserID: true},
		}

		for _, tc := range testCases {
			t.Run(tc.name, func(t *testing.T) {
				token := session.Token
				target := routePrefix + "?" + tc.query(token)
				req := httptest.NewRequest(http.MethodGet, "/", nil)
				// Set RequestURI and URL as net/http's server would for this raw request line.
				req.RequestURI = target
				parsed, err := url.ParseRequestURI(target)
				require.NoError(t, err)
				req.URL = parsed

				got := serve(t, req)
				assertTokenAbsent(t, got, token)
				assert.NotContains(t, got.RequestURI, "access_token")
				if tc.wantNotInURI != "" {
					assert.NotContains(t, got.RequestURI, tc.wantNotInURI)
				}
				if tc.wantInQuery != "" {
					assert.Contains(t, got.RawQuery, tc.wantInQuery)
					assert.Contains(t, got.RequestURI, tc.wantInQuery)
				}
				assert.True(t, strings.HasPrefix(got.RequestURI, routePrefix), "RequestURI %q", got.RequestURI)
				if tc.wantUserID {
					assert.Equal(t, th.BasicUser.Id, got.UserID)
				}
			})
		}
	})

	t.Run("absolute-form request target", func(t *testing.T) {
		token := model.NewId()
		target := "http://example.com" + routePrefix + "?foo=bar&access_token=" + token
		req := httptest.NewRequest(http.MethodGet, target, nil)
		require.Equal(t, target, req.RequestURI)

		got := serve(t, req)
		assertTokenAbsent(t, got, token)
		assert.Equal(t, "http://example.com"+routePrefix+"?foo=bar", got.RequestURI)
	})

	t.Run("encoded question mark in path", func(t *testing.T) {
		token := model.NewId()
		req := httptest.NewRequest(http.MethodGet, routePrefix+"/a%3Fb?access_token="+token, nil)

		got := serve(t, req)
		assertTokenAbsent(t, got, token)
		assert.Equal(t, routePrefix+"/a%3Fb", got.RequestURI)
		assert.Equal(t, "/endpoint/a?b", got.Path)
	})

	t.Run("no query string", func(t *testing.T) {
		req := httptest.NewRequest(http.MethodGet, routePrefix+"?", nil)

		got := serve(t, req)
		assert.Equal(t, routePrefix, got.RequestURI)
	})

	t.Run("header token with query token", func(t *testing.T) {
		queryToken := model.NewId()
		req := httptest.NewRequest(http.MethodGet, routePrefix+"?access_token="+queryToken, nil)
		req.Header.Set(model.HeaderAuth, model.HeaderBearer+" "+session.Token)

		got := serve(t, req)
		assertTokenAbsent(t, got, queryToken)
		assertTokenAbsent(t, got, session.Token)
		assert.Equal(t, th.BasicUser.Id, got.UserID)
	})

	t.Run("cookie auth form post with query token", func(t *testing.T) {
		queryToken := model.NewId()
		req := httptest.NewRequest(http.MethodPost, routePrefix+"?access_token="+queryToken, strings.NewReader("csrf="+session.GetCSRF()+"&a=b"))
		req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		req.AddCookie(&http.Cookie{Name: model.SessionCookieToken, Value: session.Token})

		got := serve(t, req)
		assertTokenAbsent(t, got, queryToken)
		assertTokenAbsent(t, got, session.Token)
		assert.Equal(t, th.BasicUser.Id, got.UserID)
		assert.Contains(t, got.Body, "a=b")
	})

	t.Run("site url with subpath", func(t *testing.T) {
		th.App.UpdateConfig(func(cfg *model.Config) { *cfg.ServiceSettings.SiteURL = "http://localhost:8065/sub" })
		defer th.App.UpdateConfig(func(cfg *model.Config) { *cfg.ServiceSettings.SiteURL = "" })

		token := model.NewId()
		req := httptest.NewRequest(http.MethodGet, "/sub"+routePrefix+"?foo=bar&access_token="+token, nil)

		got := serve(t, req)
		assertTokenAbsent(t, got, token)
		assert.Equal(t, "/sub"+routePrefix+"?foo=bar", got.RequestURI)
		assert.Equal(t, "/endpoint", got.Path)
	})
}
