// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

package app

import (
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"

	"github.com/gorilla/mux"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"

	"github.com/mattermost/mattermost/server/public/model"
	"github.com/mattermost/mattermost/server/public/plugin"
	"github.com/mattermost/mattermost/server/public/shared/mlog"
	"github.com/mattermost/mattermost/server/public/shared/request"
	"github.com/mattermost/mattermost/server/v8/channels/testlib"
	"github.com/mattermost/mattermost/server/v8/channels/utils/fileutils"
	"github.com/mattermost/mattermost/server/v8/einterfaces/mocks"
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
		value, appErr := th.App.GetPluginKey(pluginID, key)
		require.Nil(t, appErr)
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

func TestServePluginRequestSessionAttributes(t *testing.T) {
	const testPluginID = "testplugin"
	const otherPluginID = "otherplugin"

	setup := func(t *testing.T) (*TestHelper, *model.Session, *model.FileInfo, *PluginAPI, *PluginAPI) {
		t.Helper()
		th := Setup(t).InitBasic(t)

		enableSessionAttributesCollection(t, th)
		enableSessionAttributeFields(t, th,
			model.SessionAttributesPropertyFieldTLSDDeviceID,
			model.SessionAttributesPropertyFieldHardwareID,
		)
		setSessionAttributesAccessControlSettings(t, th, true, false)

		th.ConfigStore.SetReadOnlyFF(false)
		th.App.UpdateConfig(func(cfg *model.Config) {
			cfg.AccessControlSettings.EnableAttributeBasedAccessControl = new(true)
			cfg.FeatureFlags.PermissionPolicies = true
			cfg.FeatureFlags.ChannelPermissionActions = true
		})
		th.ConfigStore.SetReadOnlyFF(true)

		session, appErr := th.App.CreateSession(th.Context, &model.Session{
			UserId:    th.BasicUser.Id,
			Roles:     th.BasicUser.Roles,
			ExpiresAt: model.GetMillis() + 600000,
			Props:     model.StringMap{},
		})
		require.Nil(t, appErr)

		fileInfo := th.CreateFileInfo(t, th.BasicUser.Id, "", th.BasicChannel.Id)
		t.Cleanup(func() {
			require.NoError(t, th.App.Srv().Store().FileInfo().PermanentDelete(th.Context, fileInfo.Id))
		})

		pluginAPI := NewPluginAPI(th.App, th.Context, &model.Manifest{Id: testPluginID})
		otherAPI := NewPluginAPI(th.App, th.Context, &model.Manifest{Id: otherPluginID})
		return th, session, fileInfo, pluginAPI, otherAPI
	}

	newPluginReq := func(pluginID, token, remoteAddr, userAgent, deviceID string) *http.Request {
		req := httptest.NewRequest(http.MethodGet, "/plugins/"+pluginID+"/endpoint", nil)
		req = mux.SetURLVars(req, map[string]string{"plugin_id": pluginID})
		req.RemoteAddr = remoteAddr
		if token != "" {
			req.Header.Set(model.HeaderAuth, model.HeaderBearer+" "+token)
		}
		if userAgent != "" {
			req.Header.Set("User-Agent", userAgent)
		}
		if deviceID != "" {
			req.Header.Set(model.SessionAttributeHeaderProxyDeviceID, deviceID)
		}
		return req
	}

	t.Run("allowed and denied request-scoped attributes for file and channel actions", func(t *testing.T) {
		th, session, fileInfo, pluginAPI, _ := setup(t)

		mockACS := &mocks.AccessControlServiceInterface{}
		original := th.App.Srv().ch.AccessControl
		th.App.Srv().ch.AccessControl = mockACS
		t.Cleanup(func() { th.App.Srv().ch.AccessControl = original })

		mockACS.On("ActionHasPermissionPolicy", mock.Anything, model.AccessControlPolicyActionChannelReadAccess).
			Return(true, (*model.AppError)(nil))
		mockACS.On("AccessEvaluation", mock.Anything, mock.Anything).Return(func(_ request.CTX, req model.AccessRequest) model.AccessDecision {
			s := req.Subject.Session
			allowed := s != nil &&
				s[model.SessionAttributesPropertyFieldIPAddress] == "192.0.2.10" &&
				s[model.SessionAttributesPropertyFieldUserAgentBrowserName] == "Chrome" &&
				s[model.SessionAttributesPropertyFieldTLSDDeviceID] == "managed-device"
			return model.AccessDecision{Decision: allowed}
		}, (*model.AppError)(nil))

		// Matching IP, User-Agent, and tls_device_id -> allowed for *ForRequest, denied without requestID.
		allowedReq := newPluginReq(testPluginID, session.Token, "192.0.2.10:1234", testUserAgentChrome, "managed-device")
		var capturedRequestID string
		th.App.ch.servePluginRequest(httptest.NewRecorder(), allowedReq, func(c *plugin.Context, _ http.ResponseWriter, _ *http.Request) {
			capturedRequestID = c.RequestId
			assert.True(t, pluginAPI.HasPermissionToFileActionForRequest(c.SessionId, fileInfo.Id, model.AccessControlPolicyActionDownloadFileAttachment, c.RequestId))
			assert.True(t, pluginAPI.HasPermissionToChannelActionForRequest(c.SessionId, th.BasicChannel.Id, model.AccessControlPolicyActionUploadFileAttachment, c.RequestId))
			assert.True(t, pluginAPI.HasPermissionToChannelActionForRequest(c.SessionId, th.BasicChannel.Id, model.AccessControlPolicyActionChannelReadAccess, c.RequestId))

			// Legacy methods without requestID still omit request-scoped attributes and deny.
			assert.False(t, pluginAPI.HasPermissionToFileAction(c.SessionId, fileInfo.Id, model.AccessControlPolicyActionDownloadFileAttachment))
			assert.False(t, pluginAPI.HasPermissionToChannelAction(c.SessionId, th.BasicChannel.Id, model.AccessControlPolicyActionUploadFileAttachment))
		})
		require.NotEmpty(t, capturedRequestID)

		// After ServeHTTP returns, attributes are cleaned up via defer -> denied.
		assert.False(t, pluginAPI.HasPermissionToFileActionForRequest(session.Id, fileInfo.Id, model.AccessControlPolicyActionDownloadFileAttachment, capturedRequestID))
		assert.False(t, pluginAPI.HasPermissionToChannelActionForRequest(session.Id, th.BasicChannel.Id, model.AccessControlPolicyActionUploadFileAttachment, capturedRequestID))

		// Request with different IP -> denied.
		wrongIPReq := newPluginReq(testPluginID, session.Token, "198.51.100.20:1234", testUserAgentChrome, "managed-device")
		th.App.ch.servePluginRequest(httptest.NewRecorder(), wrongIPReq, func(c *plugin.Context, _ http.ResponseWriter, _ *http.Request) {
			assert.False(t, pluginAPI.HasPermissionToFileActionForRequest(c.SessionId, fileInfo.Id, model.AccessControlPolicyActionDownloadFileAttachment, c.RequestId))
			assert.False(t, pluginAPI.HasPermissionToChannelActionForRequest(c.SessionId, th.BasicChannel.Id, model.AccessControlPolicyActionUploadFileAttachment, c.RequestId))
		})

		// Request missing proxy tls_device_id -> denied.
		noDeviceReq := newPluginReq(testPluginID, session.Token, "192.0.2.10:1234", testUserAgentChrome, "")
		th.App.ch.servePluginRequest(httptest.NewRecorder(), noDeviceReq, func(c *plugin.Context, _ http.ResponseWriter, _ *http.Request) {
			assert.False(t, pluginAPI.HasPermissionToFileActionForRequest(c.SessionId, fileInfo.Id, model.AccessControlPolicyActionDownloadFileAttachment, c.RequestId))
			assert.False(t, pluginAPI.HasPermissionToChannelActionForRequest(c.SessionId, th.BasicChannel.Id, model.AccessControlPolicyActionUploadFileAttachment, c.RequestId))
		})
	})

	t.Run("mismatched requestID, sessionID, or pluginID fails closed", func(t *testing.T) {
		th, session, fileInfo, pluginAPI, otherAPI := setup(t)

		otherSession, appErr := th.App.CreateSession(th.Context, &model.Session{
			UserId:    th.BasicUser.Id,
			Roles:     th.BasicUser.Roles,
			ExpiresAt: model.GetMillis() + 600000,
			Props:     model.StringMap{},
		})
		require.Nil(t, appErr)

		mockACS := &mocks.AccessControlServiceInterface{}
		original := th.App.Srv().ch.AccessControl
		th.App.Srv().ch.AccessControl = mockACS
		t.Cleanup(func() { th.App.Srv().ch.AccessControl = original })

		mockACS.On("AccessEvaluation", mock.Anything, mock.Anything).Return(func(_ request.CTX, req model.AccessRequest) model.AccessDecision {
			s := req.Subject.Session
			allowed := s != nil && s[model.SessionAttributesPropertyFieldTLSDDeviceID] == "managed-device"
			return model.AccessDecision{Decision: allowed}
		}, (*model.AppError)(nil))

		req := newPluginReq(testPluginID, session.Token, "192.0.2.10:1234", testUserAgentChrome, "managed-device")
		th.App.ch.servePluginRequest(httptest.NewRecorder(), req, func(c *plugin.Context, _ http.ResponseWriter, _ *http.Request) {
			// Exact match succeeds.
			assert.True(t, pluginAPI.HasPermissionToChannelActionForRequest(c.SessionId, th.BasicChannel.Id, model.AccessControlPolicyActionUploadFileAttachment, c.RequestId))
			assert.True(t, pluginAPI.HasPermissionToFileActionForRequest(c.SessionId, fileInfo.Id, model.AccessControlPolicyActionDownloadFileAttachment, c.RequestId))

			// Mismatched requestID fails closed.
			assert.False(t, pluginAPI.HasPermissionToChannelActionForRequest(c.SessionId, th.BasicChannel.Id, model.AccessControlPolicyActionUploadFileAttachment, model.NewId()))
			assert.False(t, pluginAPI.HasPermissionToFileActionForRequest(c.SessionId, fileInfo.Id, model.AccessControlPolicyActionDownloadFileAttachment, model.NewId()))
			assert.False(t, pluginAPI.HasPermissionToChannelActionForRequest(c.SessionId, th.BasicChannel.Id, model.AccessControlPolicyActionUploadFileAttachment, ""))

			// Mismatched sessionID fails closed.
			assert.False(t, pluginAPI.HasPermissionToChannelActionForRequest(otherSession.Id, th.BasicChannel.Id, model.AccessControlPolicyActionUploadFileAttachment, c.RequestId))
			assert.False(t, pluginAPI.HasPermissionToFileActionForRequest(otherSession.Id, fileInfo.Id, model.AccessControlPolicyActionDownloadFileAttachment, c.RequestId))

			// Mismatched pluginID fails closed.
			assert.False(t, otherAPI.HasPermissionToChannelActionForRequest(c.SessionId, th.BasicChannel.Id, model.AccessControlPolicyActionUploadFileAttachment, c.RequestId))
			assert.False(t, otherAPI.HasPermissionToFileActionForRequest(c.SessionId, fileInfo.Id, model.AccessControlPolicyActionDownloadFileAttachment, c.RequestId))
		})
	})

	t.Run("concurrent requests on the same session stay isolated", func(t *testing.T) {
		th, session, fileInfo, pluginAPI, _ := setup(t)

		mockACS := &mocks.AccessControlServiceInterface{}
		original := th.App.Srv().ch.AccessControl
		th.App.Srv().ch.AccessControl = mockACS
		t.Cleanup(func() { th.App.Srv().ch.AccessControl = original })

		var mu sync.Mutex
		var seenByChannelAction []map[string]any
		mockACS.On("AccessEvaluation", mock.Anything, mock.Anything).Return(func(_ request.CTX, req model.AccessRequest) model.AccessDecision {
			s := req.Subject.Session
			if req.Action == model.AccessControlPolicyActionUploadFileAttachment {
				mu.Lock()
				seenByChannelAction = append(seenByChannelAction, s)
				mu.Unlock()
			}
			allowed := s != nil &&
				s[model.SessionAttributesPropertyFieldIPAddress] == "192.0.2.10" &&
				s[model.SessionAttributesPropertyFieldTLSDDeviceID] == "device-allowed"
			return model.AccessDecision{Decision: allowed}
		}, (*model.AppError)(nil))

		req1 := newPluginReq(testPluginID, session.Token, "192.0.2.10:1111", testUserAgentChrome, "device-allowed")
		req2 := newPluginReq(testPluginID, session.Token, "198.51.100.99:2222", testUserAgentDesktop, "device-denied")

		req1InHandler := make(chan struct{})
		req2InHandler := make(chan struct{})
		req1CanExit := make(chan struct{})
		req1Exited := make(chan struct{})

		var req1Allowed, req2Allowed, req2AllowedAfterReq1Exit bool
		var wg sync.WaitGroup
		wg.Add(2)

		go func() {
			defer wg.Done()
			defer close(req1Exited)
			th.App.ch.servePluginRequest(httptest.NewRecorder(), req1, func(c *plugin.Context, _ http.ResponseWriter, _ *http.Request) {
				close(req1InHandler)
				<-req2InHandler
				req1Allowed = pluginAPI.HasPermissionToFileActionForRequest(c.SessionId, fileInfo.Id, model.AccessControlPolicyActionDownloadFileAttachment, c.RequestId)
				<-req1CanExit
			})
		}()

		go func() {
			defer wg.Done()
			th.App.ch.servePluginRequest(httptest.NewRecorder(), req2, func(c *plugin.Context, _ http.ResponseWriter, _ *http.Request) {
				close(req2InHandler)
				<-req1InHandler
				req2Allowed = pluginAPI.HasPermissionToFileActionForRequest(c.SessionId, fileInfo.Id, model.AccessControlPolicyActionDownloadFileAttachment, c.RequestId)
				close(req1CanExit)
				<-req1Exited
				// Request 1 exiting must not delete request 2's attributes.
				req2AllowedAfterReq1Exit = pluginAPI.HasPermissionToChannelActionForRequest(c.SessionId, th.BasicChannel.Id, model.AccessControlPolicyActionUploadFileAttachment, c.RequestId)
			})
		}()

		wg.Wait()
		assert.True(t, req1Allowed, "allowed request must see its own IP and device ID")
		assert.False(t, req2Allowed, "denied request must not inherit allowed request's attributes")
		assert.False(t, req2AllowedAfterReq1Exit)
		require.Len(t, seenByChannelAction, 1)
		assert.Equal(t, "198.51.100.99", seenByChannelAction[0][model.SessionAttributesPropertyFieldIPAddress])
		assert.Equal(t, "device-denied", seenByChannelAction[0][model.SessionAttributesPropertyFieldTLSDDeviceID])
	})

	t.Run("EnforceDeviceIDConsistency revokes session and does not pass it to plugin", func(t *testing.T) {
		th, session, fileInfo, pluginAPI, _ := setup(t)
		setSessionAttributesAccessControlSettings(t, th, true, true)

		// First request establishes cached tls_device_id = "device-a".
		firstReq := newPluginReq(testPluginID, session.Token, "192.0.2.10:1234", testUserAgentDesktop, "device-a")
		firstCalled := false
		th.App.ch.servePluginRequest(httptest.NewRecorder(), firstReq, func(c *plugin.Context, _ http.ResponseWriter, r *http.Request) {
			firstCalled = true
			assert.Equal(t, th.BasicUser.Id, r.Header.Get("Mattermost-User-Id"))
			assert.Equal(t, session.Id, c.SessionId)
		})
		require.True(t, firstCalled)

		// Second request presents a different tls_device_id -> revokes session and treats request as unauthenticated.
		mismatchReq := newPluginReq(testPluginID, session.Token, "192.0.2.10:1234", testUserAgentDesktop, "device-b")
		mismatchCalled := false
		th.App.ch.servePluginRequest(httptest.NewRecorder(), mismatchReq, func(c *plugin.Context, _ http.ResponseWriter, r *http.Request) {
			mismatchCalled = true
			assert.Empty(t, r.Header.Get("Mattermost-User-Id"), "revoked session must not pass user ID to plugin")
			assert.Empty(t, c.SessionId, "revoked session must not pass session ID to plugin")
			// Even if called with the old session ID and current RequestId, the revoked session fails closed.
			assert.False(t, pluginAPI.HasPermissionToFileActionForRequest(session.Id, fileInfo.Id, model.AccessControlPolicyActionDownloadFileAttachment, c.RequestId))
		})
		require.True(t, mismatchCalled)

		// Verify the session is revoked in the server store/cache.
		_, appErr := th.App.GetSession(session.Token)
		require.NotNil(t, appErr)
	})

	t.Run("CSRF failure skips ProcessSessionAttributesRequest and does not register attributes", func(t *testing.T) {
		th, session, _, _, _ := setup(t)
		setSessionAttributesAccessControlSettings(t, th, true, true)

		// Establish cached device ID first.
		firstReq := newPluginReq(testPluginID, session.Token, "192.0.2.10:1234", testUserAgentDesktop, "device-a")
		th.App.ch.servePluginRequest(httptest.NewRecorder(), firstReq, func(c *plugin.Context, _ http.ResponseWriter, _ *http.Request) {
			assert.Equal(t, session.Id, c.SessionId)
		})

		// Cookie POST with invalid CSRF token and mismatched device ID must not run ProcessSessionAttributesRequest
		// (so it must not revoke the session or register request attributes).
		csrfFailReq := httptest.NewRequest(http.MethodPost, "/plugins/"+testPluginID+"/endpoint", nil)
		csrfFailReq = mux.SetURLVars(csrfFailReq, map[string]string{"plugin_id": testPluginID})
		csrfFailReq.AddCookie(&http.Cookie{Name: model.SessionCookieToken, Value: session.Token})
		csrfFailReq.Header.Set(model.HeaderCsrfToken, "invalid-csrf")
		csrfFailReq.Header.Set("User-Agent", testUserAgentDesktop)
		csrfFailReq.Header.Set(model.SessionAttributeHeaderProxyDeviceID, "device-b")

		th.App.ch.servePluginRequest(httptest.NewRecorder(), csrfFailReq, func(c *plugin.Context, _ http.ResponseWriter, r *http.Request) {
			assert.Empty(t, r.Header.Get("Mattermost-User-Id"))
			assert.Empty(t, c.SessionId)
			_, loaded := th.App.ch.pluginRequestAttrs.Load(pluginRequestAttrsKey{
				pluginID:  testPluginID,
				sessionID: session.Id,
				requestID: c.RequestId,
			})
			assert.False(t, loaded)
		})

		// Session must still be valid because CSRF failed before ProcessSessionAttributesRequest.
		loadedSession, appErr := th.App.GetSession(session.Token)
		require.Nil(t, appErr)
		require.Equal(t, session.Id, loadedSession.Id)
	})
}
