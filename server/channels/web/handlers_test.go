// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

package web

import (
	"encoding/json"
	"errors"
	"fmt"
	"html"
	"net/http"
	"net/http/httptest"
	"regexp"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/mattermost/mattermost/server/public/model"
	"github.com/mattermost/mattermost/server/public/plugin/plugintest/mock"
	"github.com/mattermost/mattermost/server/public/shared/mlog"
	"github.com/mattermost/mattermost/server/public/shared/request"
	"github.com/mattermost/mattermost/server/v8/channels/app"
	"github.com/mattermost/mattermost/server/v8/channels/store"
	"github.com/mattermost/mattermost/server/v8/channels/store/storetest/mocks"
	eMocks "github.com/mattermost/mattermost/server/v8/einterfaces/mocks"
)

func handlerForHTTPErrors(c *Context, w http.ResponseWriter, r *http.Request) {
	c.Err = model.NewAppError("loginWithSaml", "api.user.saml.not_available.app_error", nil, "", http.StatusFound)
}

func TestHandlerServeHTTPErrors(t *testing.T) {
	th := SetupWithStoreMock(t)

	web := New(th.Server)
	handler := web.NewHandler(handlerForHTTPErrors)

	var flagtests = []struct {
		name     string
		url      string
		mobile   bool
		redirect bool
	}{
		{"redirect on desktop non-api endpoint", "/login/sso/saml", false, true},
		{"not redirect on desktop api endpoint", "/api/v4/test", false, false},
		{"not redirect on mobile non-api endpoint", "/login/sso/saml", true, false},
		{"not redirect on mobile api endpoint", "/api/v4/test", true, false},
	}

	for _, tt := range flagtests {
		t.Run(tt.name, func(t *testing.T) {
			request := httptest.NewRequest("GET", tt.url, nil)
			if tt.mobile {
				request.Header.Add("X-Mobile-App", "mattermost")
			}
			response := httptest.NewRecorder()
			handler.ServeHTTP(response, request)

			if tt.redirect {
				assert.Equal(t, response.Code, http.StatusFound)
			} else {
				assert.NotContains(t, response.Body.String(), "/error?message=")
			}
		})
	}
}

func handlerForServeDefaultSecurityHeaders(c *Context, w http.ResponseWriter, r *http.Request) {
}

func TestHandlerServeDefaultSecurityHeaders(t *testing.T) {
	th := SetupWithStoreMock(t)

	web := New(th.Server)
	handler := web.NewHandler(handlerForServeDefaultSecurityHeaders)

	paths := []string{
		"/api/v4/test",          // API
		"/static/manifest.json", // this should always exist. Static files have their own handler
		// Note that the plugin handler isn't tested, also plugins may support arbitrary functionality
	}

	for _, path := range paths {
		request := httptest.NewRequest("GET", path, nil)

		response := httptest.NewRecorder()
		handler.ServeHTTP(response, request)

		// header.Get returns a "" also if the header doesn't exist so we check that there is at least
		// one Permissions-Policy header and their value is "". We check with .Values() as it canonicalizes
		// the key.
		permissionsPolicyHeader := response.Header().Get("Permissions-Policy")
		permissionsPolicyHeaderValues := response.Header().Values("Permissions-Policy")

		contentTypeOptionsHeader := response.Header().Get("X-Content-Type-Options")
		referrerPolicyHeader := response.Header().Get("Referrer-Policy")

		assert.NotEqualf(t, 0, len(permissionsPolicyHeaderValues), "Permissions-Policy header doesn't exist")
		assert.Equal(t, "", permissionsPolicyHeader, "Permissions-Policy is not empty")
		assert.Equal(t, "nosniff", contentTypeOptionsHeader)
		assert.Equal(t, "no-referrer", referrerPolicyHeader)
	}
}

func handlerForHTTPSecureTransport(c *Context, w http.ResponseWriter, r *http.Request) {
}

func TestHandlerServeHTTPSecureTransport(t *testing.T) {
	th := SetupWithStoreMock(t)

	mockStore := th.App.Srv().Store().(*mocks.Store)
	mockUserStore := mocks.UserStore{}
	mockUserStore.On("Count", mock.Anything).Return(int64(10), nil)
	mockPostStore := mocks.PostStore{}
	mockPostStore.On("GetMaxPostSize").Return(model.PostMessageMaxBytesV2, nil)
	mockSystemStore := mocks.SystemStore{}
	mockSystemStore.On("GetByName", "UpgradedFromTE").Return(&model.System{Name: "UpgradedFromTE", Value: "false"}, nil)
	mockSystemStore.On("GetByName", "InstallationDate").Return(&model.System{Name: "InstallationDate", Value: "10"}, nil)
	mockSystemStore.On("GetByName", "FirstServerRunTimestamp").Return(&model.System{Name: "FirstServerRunTimestamp", Value: "10"}, nil)

	mockStore.On("User").Return(&mockUserStore)
	mockStore.On("Post").Return(&mockPostStore)
	mockStore.On("System").Return(&mockSystemStore)
	mockStore.On("GetDBSchemaVersion").Return(1, nil)

	th.App.UpdateConfig(func(config *model.Config) {
		*config.ServiceSettings.TLSStrictTransport = true
		*config.ServiceSettings.TLSStrictTransportMaxAge = 6000
	})

	web := New(th.Server)
	handler := web.NewHandler(handlerForHTTPSecureTransport)

	request := httptest.NewRequest("GET", "/api/v4/test", nil)

	response := httptest.NewRecorder()
	handler.ServeHTTP(response, request)
	header := response.Header().Get("Strict-Transport-Security")

	if header == "" {
		t.Errorf("Strict-Transport-Security expected but not existent")
	}

	if header != "max-age=6000" {
		t.Errorf("Expected max-age=6000, got %s", header)
	}

	th.App.UpdateConfig(func(config *model.Config) {
		*config.ServiceSettings.TLSStrictTransport = false
	})

	request = httptest.NewRequest("GET", "/api/v4/test", nil)

	response = httptest.NewRecorder()
	handler.ServeHTTP(response, request)
	header = response.Header().Get("Strict-Transport-Security")

	if header != "" {
		t.Errorf("Strict-Transport-Security header is not expected, but returned")
	}
}

func handlerForCSRFToken(c *Context, w http.ResponseWriter, r *http.Request) {
}

func TestHandlerServeCSRFToken(t *testing.T) {
	th := Setup(t).InitBasic(t)

	session := &model.Session{
		UserId:   th.BasicUser.Id,
		CreateAt: model.GetMillis(),
		Roles:    model.SystemUserRoleId,
		IsOAuth:  false,
	}
	session.GenerateCSRF()
	th.App.SetSessionExpireInHours(session, 24)
	session, err := th.App.CreateSession(th.Context, session)
	require.Nil(t, err)

	web := New(th.Server)

	handler := Handler{
		Srv:            web.srv,
		HandleFunc:     handlerForCSRFToken,
		RequireSession: true,
		TrustRequester: false,
		RequireMfa:     false,
		IsStatic:       false,
	}

	cookie := &http.Cookie{
		Name:  model.SessionCookieUser,
		Value: th.BasicUser.Username,
	}
	cookie2 := &http.Cookie{
		Name:  model.SessionCookieToken,
		Value: session.Token,
	}
	cookie3 := &http.Cookie{
		Name:  model.SessionCookieCsrf,
		Value: session.GetCSRF(),
	}

	// CSRF Token Used - Success Expected

	request := httptest.NewRequest("POST", "/api/v4/test", nil)
	request.AddCookie(cookie)
	request.AddCookie(cookie2)
	request.AddCookie(cookie3)
	request.Header.Add(model.HeaderCsrfToken, session.GetCSRF())
	response := httptest.NewRecorder()
	handler.ServeHTTP(response, request)

	if response.Code != 200 {
		t.Errorf("Expected status 200, got %d", response.Code)
	}

	// No CSRF Token Used - Failure Expected

	request = httptest.NewRequest("POST", "/api/v4/test", nil)
	request.AddCookie(cookie)
	request.AddCookie(cookie2)
	request.AddCookie(cookie3)
	response = httptest.NewRecorder()
	handler.ServeHTTP(response, request)

	if response.Code != 401 {
		t.Errorf("Expected status 401, got %d", response.Code)
	}

	// Fallback Behavior Used - Success expected
	// ToDo (DSchalla) 2019/01/04: Remove once legacy CSRF Handling is removed
	th.App.UpdateConfig(func(config *model.Config) {
		*config.ServiceSettings.ExperimentalStrictCSRFEnforcement = false
	})
	request = httptest.NewRequest("POST", "/api/v4/test", nil)
	request.AddCookie(cookie)
	request.AddCookie(cookie2)
	request.AddCookie(cookie3)
	request.Header.Add(model.HeaderRequestedWith, model.HeaderRequestedWithXML)
	response = httptest.NewRecorder()
	handler.ServeHTTP(response, request)

	if response.Code != 200 {
		t.Errorf("Expected status 200, got %d", response.Code)
	}

	// Fallback Behavior Used with Strict Enforcement - Failure Expected
	// ToDo (DSchalla) 2019/01/04: Remove once legacy CSRF Handling is removed
	th.App.UpdateConfig(func(config *model.Config) {
		*config.ServiceSettings.ExperimentalStrictCSRFEnforcement = true
	})
	response = httptest.NewRecorder()
	handler.ServeHTTP(response, request)

	if response.Code != 401 {
		t.Errorf("Expected status 200, got %d", response.Code)
	}

	// Handler with RequireSession set to false

	handlerNoSession := Handler{
		Srv:            th.Server,
		HandleFunc:     handlerForCSRFToken,
		RequireSession: false,
		TrustRequester: false,
		RequireMfa:     false,
		IsStatic:       false,
	}

	// CSRF Token Used - Success Expected

	request = httptest.NewRequest("POST", "/api/v4/test", nil)
	request.AddCookie(cookie)
	request.AddCookie(cookie2)
	request.AddCookie(cookie3)
	request.Header.Add(model.HeaderCsrfToken, session.GetCSRF())
	response = httptest.NewRecorder()
	handlerNoSession.ServeHTTP(response, request)

	if response.Code != 200 {
		t.Errorf("Expected status 200, got %d", response.Code)
	}

	// No CSRF Token Used - Failure Expected

	request = httptest.NewRequest("POST", "/api/v4/test", nil)
	request.AddCookie(cookie)
	request.AddCookie(cookie2)
	request.AddCookie(cookie3)
	response = httptest.NewRecorder()
	handlerNoSession.ServeHTTP(response, request)

	if response.Code != 401 {
		t.Errorf("Expected status 401, got %d", response.Code)
	}
}

func handlerForCSPHeader(c *Context, w http.ResponseWriter, r *http.Request) {
}

func TestHandlerServeCSPHeader(t *testing.T) {
	t.Run("non-static", func(t *testing.T) {
		th := SetupWithStoreMock(t)

		web := New(th.Server)

		handler := Handler{
			Srv:            web.srv,
			HandleFunc:     handlerForCSPHeader,
			RequireSession: false,
			TrustRequester: false,
			RequireMfa:     false,
			IsStatic:       false,
		}

		request := httptest.NewRequest("POST", "/api/v4/test", nil)
		response := httptest.NewRecorder()
		handler.ServeHTTP(response, request)
		assert.Equal(t, 200, response.Code)
		assert.Empty(t, response.Header()["Content-Security-Policy"])
	})

	t.Run("static, without subpath", func(t *testing.T) {
		th := SetupWithStoreMock(t)

		web := New(th.Server)

		handler := Handler{
			Srv:            web.srv,
			HandleFunc:     handlerForCSPHeader,
			RequireSession: false,
			TrustRequester: false,
			RequireMfa:     false,
			IsStatic:       true,
		}

		request := httptest.NewRequest("POST", "/", nil)
		response := httptest.NewRecorder()
		handler.ServeHTTP(response, request)
		assert.Equal(t, 200, response.Code)
		assert.Equal(t, []string{"frame-ancestors 'self' " + *th.App.Config().ServiceSettings.FrameAncestors + "; script-src 'self'"}, response.Header()["Content-Security-Policy"])
	})

	t.Run("static, with subpath and frame ancestors", func(t *testing.T) {
		th := SetupWithStoreMock(t)

		mockStore := th.App.Srv().Store().(*mocks.Store)
		mockUserStore := mocks.UserStore{}
		mockUserStore.On("Count", mock.Anything).Return(int64(10), nil)
		mockPostStore := mocks.PostStore{}
		mockPostStore.On("GetMaxPostSize").Return(model.PostMessageMaxBytesV2, nil)
		mockSystemStore := mocks.SystemStore{}
		mockSystemStore.On("GetByName", "UpgradedFromTE").Return(&model.System{Name: "UpgradedFromTE", Value: "false"}, nil)
		mockSystemStore.On("GetByName", "InstallationDate").Return(&model.System{Name: "InstallationDate", Value: "10"}, nil)
		mockSystemStore.On("GetByName", "FirstServerRunTimestamp").Return(&model.System{Name: "FirstServerRunTimestamp", Value: "10"}, nil)

		mockStore.On("User").Return(&mockUserStore)
		mockStore.On("Post").Return(&mockPostStore)
		mockStore.On("System").Return(&mockSystemStore)
		mockStore.On("GetDBSchemaVersion").Return(1, nil)

		th.App.UpdateConfig(func(cfg *model.Config) {
			*cfg.ServiceSettings.SiteURL = *cfg.ServiceSettings.SiteURL + "/subpath"
			*cfg.ServiceSettings.FrameAncestors = "teams.microsoft.com *.cloud.microsoft"
		})

		web := New(th.Server)

		handler := Handler{
			Srv:            web.srv,
			HandleFunc:     handlerForCSPHeader,
			RequireSession: false,
			TrustRequester: false,
			RequireMfa:     false,
			IsStatic:       true,
		}

		request := httptest.NewRequest("POST", "/", nil)
		response := httptest.NewRecorder()
		handler.ServeHTTP(response, request)
		assert.Equal(t, 200, response.Code)
		assert.Equal(t, []string{"frame-ancestors 'self' " + *th.App.Config().ServiceSettings.FrameAncestors + "; script-src 'self'"}, response.Header()["Content-Security-Policy"])

		// TODO: It's hard to unit test this now that the CSP directive is effectively
		// decided in Setup(). Circle back to this in master once the memory store is
		// merged, allowing us to mock the desired initial config to take effect in Setup().
		// assert.Contains(t, response.Header()["Content-Security-Policy"], "frame-ancestors 'self'; script-src 'self' 'sha256-tPOjw+tkVs9axL78ZwGtYl975dtyPHB6LYKAO2R3gR4='")

		th.App.UpdateConfig(func(cfg *model.Config) {
			*cfg.ServiceSettings.SiteURL = *cfg.ServiceSettings.SiteURL + "/subpath2"
		})

		request = httptest.NewRequest("POST", "/", nil)
		response = httptest.NewRecorder()
		handler.ServeHTTP(response, request)
		assert.Equal(t, 200, response.Code)
		assert.Equal(t, []string{"frame-ancestors 'self' " + *th.App.Config().ServiceSettings.FrameAncestors + "; script-src 'self'"}, response.Header()["Content-Security-Policy"])
		// TODO: See above.
		// assert.Contains(t, response.Header()["Content-Security-Policy"], "frame-ancestors 'self'; script-src 'self' 'sha256-tPOjw+tkVs9axL78ZwGtYl975dtyPHB6LYKAO2R3gR4='", "csp header incorrectly changed after subpath changed")
	})

	t.Run("dev mode", func(t *testing.T) {
		th := Setup(t)

		oldBuildNumber := model.BuildNumber
		model.BuildNumber = "dev"
		defer func() {
			model.BuildNumber = oldBuildNumber
		}()

		web := New(th.Server)

		handler := Handler{
			Srv:            web.srv,
			HandleFunc:     handlerForCSPHeader,
			RequireSession: false,
			TrustRequester: false,
			RequireMfa:     false,
			IsStatic:       true,
		}

		request := httptest.NewRequest("POST", "/", nil)
		response := httptest.NewRecorder()
		handler.ServeHTTP(response, request)
		assert.Equal(t, 200, response.Code)
		assert.Equal(t, []string{"frame-ancestors 'self' " + *th.App.Config().ServiceSettings.FrameAncestors + "; script-src 'self' 'unsafe-eval' 'unsafe-inline'"}, response.Header()["Content-Security-Policy"])
	})
}

func TestGenerateDevCSP(t *testing.T) {
	t.Run("dev mode", func(t *testing.T) {
		th := Setup(t)

		oldBuildNumber := model.BuildNumber
		model.BuildNumber = "dev"
		defer func() {
			model.BuildNumber = oldBuildNumber
		}()
		c := &Context{
			App:        th.App,
			AppContext: th.Context,
			Logger:     th.App.Log(),
		}

		devCSP := generateDevCSP(*c)

		assert.Equal(t, " 'unsafe-eval' 'unsafe-inline'", devCSP)
	})

	t.Run("allowed dev flags", func(t *testing.T) {
		th := Setup(t)

		oldBuildNumber := model.BuildNumber
		model.BuildNumber = "0"
		defer func() {
			model.BuildNumber = oldBuildNumber
		}()

		th.App.UpdateConfig(func(cfg *model.Config) {
			*cfg.ServiceSettings.DeveloperFlags = "unsafe-inline=true,unsafe-eval=true"
		})

		c := &Context{
			App:        th.App,
			AppContext: th.Context,
			Logger:     th.App.Log(),
		}

		devCSP := generateDevCSP(*c)

		assert.Equal(t, " 'unsafe-inline' 'unsafe-eval'", devCSP)
	})

	t.Run("partial dev flags", func(t *testing.T) {
		th := Setup(t)

		oldBuildNumber := model.BuildNumber
		model.BuildNumber = "0"
		defer func() {
			model.BuildNumber = oldBuildNumber
		}()

		th.App.UpdateConfig(func(cfg *model.Config) {
			*cfg.ServiceSettings.DeveloperFlags = "unsafe-inline=false,unsafe-eval=true"
		})

		c := &Context{
			App:        th.App,
			AppContext: th.Context,
			Logger:     th.App.Log(),
		}

		devCSP := generateDevCSP(*c)

		assert.Equal(t, " 'unsafe-eval'", devCSP)
	})

	t.Run("unknown dev flags", func(t *testing.T) {
		th := Setup(t)

		oldBuildNumber := model.BuildNumber
		model.BuildNumber = "0"
		defer func() {
			model.BuildNumber = oldBuildNumber
		}()

		th.App.UpdateConfig(func(cfg *model.Config) {
			*cfg.ServiceSettings.DeveloperFlags = "unknown=true,unsafe-inline=false,unsafe-eval=true"
		})

		c := &Context{
			App:        th.App,
			AppContext: th.Context,
			Logger:     th.App.Log(),
		}

		devCSP := generateDevCSP(*c)

		assert.Equal(t, " 'unsafe-eval'", devCSP)
	})

	t.Run("empty dev flags", func(t *testing.T) {
		th := Setup(t)

		th.App.UpdateConfig(func(cfg *model.Config) {
			*cfg.ServiceSettings.DeveloperFlags = ""
		})

		logger := mlog.CreateConsoleTestLogger(t)
		buf := &mlog.Buffer{}
		require.NoError(t, mlog.AddWriterTarget(logger, buf, false, mlog.LvlWarn))

		c := &Context{
			App:        th.App,
			AppContext: th.Context,
			Logger:     logger,
		}

		generateDevCSP(*c)

		assert.Equal(t, "", buf.String())
	})
}

func TestHandlerServeInvalidToken(t *testing.T) {
	testCases := []struct {
		Description                   string
		SiteURL                       string
		ExpectedSetCookieHeaderRegexp string
	}{
		{"no subpath", "http://localhost:8065", "^MMAUTHTOKEN=; Path=/"},
		{"subpath", "http://localhost:8065/subpath", "^MMAUTHTOKEN=; Path=/subpath"},
	}

	for _, tc := range testCases {
		t.Run(tc.Description, func(t *testing.T) {
			th := Setup(t)

			th.App.UpdateConfig(func(cfg *model.Config) {
				*cfg.ServiceSettings.SiteURL = tc.SiteURL
			})

			web := New(th.Server)

			handler := Handler{
				Srv:            web.srv,
				HandleFunc:     handlerForCSRFToken,
				RequireSession: true,
				TrustRequester: false,
				RequireMfa:     false,
				IsStatic:       false,
			}

			cookie := &http.Cookie{
				Name:  model.SessionCookieToken,
				Value: "invalid",
			}

			request := httptest.NewRequest("POST", "/api/v4/test", nil)
			request.AddCookie(cookie)
			response := httptest.NewRecorder()
			handler.ServeHTTP(response, request)
			require.Equal(t, http.StatusUnauthorized, response.Code)

			cookies := response.Header().Get("Set-Cookie")
			assert.Regexp(t, tc.ExpectedSetCookieHeaderRegexp, cookies)
		})
	}
}

func TestHandlerServeCSRFFailureClearsAuthCookie(t *testing.T) {
	testCases := []struct {
		Description                       string
		SiteURL                           string
		ExpectedSetCookieHeaderRegexp     string
		ExperimentalStrictCSRFEnforcement bool
	}{
		{"no subpath", "http://localhost:8065", "^MMAUTHTOKEN=; Path=/", false},
		{"subpath", "http://localhost:8065/subpath", "^MMAUTHTOKEN=; Path=/subpath", false},
		{"no subpath", "http://localhost:8065", "^MMAUTHTOKEN=; Path=/", true},
		{"subpath", "http://localhost:8065/subpath", "^MMAUTHTOKEN=; Path=/subpath", true},
	}

	for _, tc := range testCases {
		t.Run(tc.Description, func(t *testing.T) {
			th := Setup(t).InitBasic(t)

			th.App.UpdateConfig(func(cfg *model.Config) {
				*cfg.ServiceSettings.SiteURL = tc.SiteURL
				*cfg.ServiceSettings.ExperimentalStrictCSRFEnforcement = tc.ExperimentalStrictCSRFEnforcement
			})

			session := &model.Session{
				UserId:   th.BasicUser.Id,
				CreateAt: model.GetMillis(),
				Roles:    model.SystemUserRoleId,
				IsOAuth:  false,
			}
			session.GenerateCSRF()
			th.App.SetSessionExpireInHours(session, 24)
			var err *model.AppError
			session, err = th.App.CreateSession(th.Context, session)
			require.Nil(t, err)

			web := New(th.Server)
			handler := Handler{
				Srv:            web.srv,
				HandleFunc:     handlerForCSRFToken,
				RequireSession: true,
				TrustRequester: false,
				RequireMfa:     false,
				IsStatic:       false,
			}

			cookie := &http.Cookie{
				Name:  model.SessionCookieToken,
				Value: session.Token,
			}

			request := httptest.NewRequest("POST", "/api/v4/test", nil)
			request.AddCookie(cookie)
			request.Header.Add(model.HeaderRequestedWith, model.HeaderRequestedWithXML)
			response := httptest.NewRecorder()
			handler.ServeHTTP(response, request)

			if tc.ExperimentalStrictCSRFEnforcement {
				require.Equal(t, http.StatusUnauthorized, response.Code)
				cookies := response.Header().Get("Set-Cookie")
				assert.Regexp(t, tc.ExpectedSetCookieHeaderRegexp, cookies)
			} else {
				require.Equal(t, http.StatusOK, response.Code)
			}
		})
	}
}

func TestCheckCSRFToken(t *testing.T) {
	t.Run("should allow a POST request with a valid CSRF token header", func(t *testing.T) {
		th := SetupWithStoreMock(t)

		h := &Handler{
			RequireSession: true,
			TrustRequester: false,
		}

		token := "token"
		tokenLocation := app.TokenLocationCookie

		c := &Context{
			App:        th.App,
			AppContext: th.Context,
		}
		r, _ := http.NewRequest(http.MethodPost, "", nil)
		r.Header.Set(model.HeaderCsrfToken, token)
		session := &model.Session{
			Props: map[string]string{
				"csrf": token,
			},
		}

		checked, passed := h.checkCSRFToken(c, r, tokenLocation, session)

		assert.True(t, checked)
		assert.True(t, passed)
		assert.Nil(t, c.Err)
	})

	t.Run("should allow a POST request with an X-Requested-With header", func(t *testing.T) {
		th := SetupWithStoreMock(t)

		h := &Handler{
			RequireSession: true,
			TrustRequester: false,
		}

		token := "token"
		tokenLocation := app.TokenLocationCookie

		c := &Context{
			App:        th.App,
			Logger:     th.App.Log(),
			AppContext: th.Context,
		}
		r, _ := http.NewRequest(http.MethodPost, "", nil)
		r.Header.Set(model.HeaderRequestedWith, model.HeaderRequestedWithXML)
		session := &model.Session{
			Props: map[string]string{
				"csrf": token,
			},
		}

		checked, passed := h.checkCSRFToken(c, r, tokenLocation, session)

		assert.True(t, checked)
		assert.True(t, passed)
		assert.Nil(t, c.Err)
	})

	t.Run("should not allow a POST request with an X-Requested-With header with strict CSRF enforcement enabled", func(t *testing.T) {
		th := SetupWithStoreMock(t)

		mockStore := th.App.Srv().Store().(*mocks.Store)
		mockUserStore := mocks.UserStore{}
		mockUserStore.On("Count", mock.Anything).Return(int64(10), nil)
		mockPostStore := mocks.PostStore{}
		mockPostStore.On("GetMaxPostSize").Return(model.PostMessageMaxBytesV2, nil)
		mockSystemStore := mocks.SystemStore{}
		mockSystemStore.On("GetByName", "UpgradedFromTE").Return(&model.System{Name: "UpgradedFromTE", Value: "false"}, nil)
		mockSystemStore.On("GetByName", "InstallationDate").Return(&model.System{Name: "InstallationDate", Value: "10"}, nil)
		mockSystemStore.On("GetByName", "FirstServerRunTimestamp").Return(&model.System{Name: "FirstServerRunTimestamp", Value: "10"}, nil)

		mockStore.On("User").Return(&mockUserStore)
		mockStore.On("Post").Return(&mockPostStore)
		mockStore.On("System").Return(&mockSystemStore)
		mockStore.On("GetDBSchemaVersion").Return(1, nil)

		th.App.UpdateConfig(func(cfg *model.Config) {
			*cfg.ServiceSettings.ExperimentalStrictCSRFEnforcement = true
		})

		h := &Handler{
			RequireSession: true,
			TrustRequester: false,
		}

		token := "token"
		tokenLocation := app.TokenLocationCookie

		c := &Context{
			App:        th.App,
			Logger:     th.App.Log(),
			AppContext: th.Context,
		}
		r, _ := http.NewRequest(http.MethodPost, "", nil)
		r.Header.Set(model.HeaderRequestedWith, model.HeaderRequestedWithXML)
		session := &model.Session{
			Props: map[string]string{
				"csrf": token,
			},
		}

		checked, passed := h.checkCSRFToken(c, r, tokenLocation, session)

		assert.True(t, checked)
		assert.False(t, passed)
		assert.Nil(t, c.Err)
	})

	t.Run("should not allow a POST request without either header", func(t *testing.T) {
		th := SetupWithStoreMock(t)

		h := &Handler{
			RequireSession: true,
			TrustRequester: false,
		}

		token := "token"
		tokenLocation := app.TokenLocationCookie

		c := &Context{
			App:        th.App,
			AppContext: th.Context,
		}
		r, _ := http.NewRequest(http.MethodPost, "", nil)
		session := &model.Session{
			Props: map[string]string{
				"csrf": token,
			},
		}

		checked, passed := h.checkCSRFToken(c, r, tokenLocation, session)

		assert.True(t, checked)
		assert.False(t, passed)
		assert.Nil(t, c.Err)
	})

	t.Run("should not check GET requests", func(t *testing.T) {
		th := SetupWithStoreMock(t)

		h := &Handler{
			RequireSession: true,
			TrustRequester: false,
		}

		token := "token"
		tokenLocation := app.TokenLocationCookie

		c := &Context{
			App:        th.App,
			AppContext: th.Context,
		}
		r, _ := http.NewRequest(http.MethodGet, "", nil)
		session := &model.Session{
			Props: map[string]string{
				"csrf": token,
			},
		}

		checked, passed := h.checkCSRFToken(c, r, tokenLocation, session)

		assert.False(t, checked)
		assert.False(t, passed)
		assert.Nil(t, c.Err)
	})

	t.Run("should not check a request passing the auth token in a header", func(t *testing.T) {
		th := SetupWithStoreMock(t)

		h := &Handler{
			RequireSession: true,
			TrustRequester: false,
		}

		token := "token"
		tokenLocation := app.TokenLocationHeader

		c := &Context{
			App:        th.App,
			AppContext: th.Context,
		}
		r, _ := http.NewRequest(http.MethodPost, "", nil)
		session := &model.Session{
			Props: map[string]string{
				"csrf": token,
			},
		}

		checked, passed := h.checkCSRFToken(c, r, tokenLocation, session)

		assert.False(t, checked)
		assert.False(t, passed)
		assert.Nil(t, c.Err)
	})

	t.Run("should not check a request passing a nil session", func(t *testing.T) {
		th := SetupWithStoreMock(t)

		h := &Handler{
			RequireSession: false,
			TrustRequester: false,
		}

		token := "token"
		tokenLocation := app.TokenLocationCookie

		c := &Context{
			App:        th.App,
			AppContext: th.Context,
		}
		r, _ := http.NewRequest(http.MethodPost, "", nil)
		r.Header.Set(model.HeaderCsrfToken, token)

		checked, passed := h.checkCSRFToken(c, r, tokenLocation, nil)

		assert.False(t, checked)
		assert.False(t, passed)
		assert.Nil(t, c.Err)
	})

	t.Run("should check requests for handlers that don't require a session but have one", func(t *testing.T) {
		th := SetupWithStoreMock(t)

		h := &Handler{
			RequireSession: false,
			TrustRequester: false,
		}

		token := "token"
		tokenLocation := app.TokenLocationCookie

		c := &Context{
			App:        th.App,
			AppContext: th.Context,
		}
		r, _ := http.NewRequest(http.MethodPost, "", nil)
		r.Header.Set(model.HeaderCsrfToken, token)
		session := &model.Session{
			Props: map[string]string{
				"csrf": token,
			},
		}

		checked, passed := h.checkCSRFToken(c, r, tokenLocation, session)

		assert.True(t, checked)
		assert.True(t, passed)
		assert.Nil(t, c.Err)
	})
}

func TestGetOriginClient(t *testing.T) {
	testCases := []struct {
		name           string
		userAgent      string
		mobilev2       bool
		expectedClient OriginClient
	}{
		{
			name:           "No user agent - unknown client",
			userAgent:      "",
			expectedClient: OriginClientUnknown,
		},
		{
			name:           "Mozilla user agent",
			userAgent:      "Mozilla/5.0 (X11; Ubuntu; Linux x86_64; rv:109.0) Gecko/20100101 Firefox/118.0",
			expectedClient: OriginClientWeb,
		},
		{
			name:           "Chrome user agent",
			userAgent:      "Mozilla/5.0 (X11; Linux x86_64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/118.0.0.0 Safari/537.36",
			expectedClient: OriginClientWeb,
		},
		{
			name:           "Mobile post v2",
			userAgent:      "someother-agent/3.2.4",
			mobilev2:       true,
			expectedClient: OriginClientMobile,
		},
		{
			name:           "Mobile Android",
			userAgent:      "rnbeta/2.0.0.441 someother-agent/3.2.4",
			expectedClient: OriginClientMobile,
		},
		{
			name:           "Mobile iOS",
			userAgent:      "Mattermost/2.0.0.441 someother-agent/3.2.4",
			expectedClient: OriginClientMobile,
		},
		{
			name:           "Desktop user agent",
			userAgent:      "Mozilla/5.0 (X11; Linux x86_64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/110.0.5481.177 Electron/23.1.2 Safari/537.36 Mattermost/5.3.1",
			expectedClient: OriginClientDesktop,
		},
	}

	for _, tc := range testCases {
		req, err := http.NewRequest(http.MethodGet, "example.com", nil)
		require.NoError(t, err)

		// Set User-Agent header, if any
		if tc.userAgent != "" {
			req.Header.Set("User-Agent", tc.userAgent)
		}

		// Set mobilev2 query if needed
		if tc.mobilev2 {
			q := req.URL.Query()
			q.Add("mobilev2", "true")
			req.URL.RawQuery = q.Encode()
		}

		// Compute origin client
		actualClient := GetOriginClient(req)

		require.Equal(t, tc.expectedClient, actualClient)
	}
}

func noOpHandler(_ *Context, _ http.ResponseWriter, _ *http.Request) {
	// no op
}

func TestHandlerServeHTTPBasicSecurityChecks(t *testing.T) {
	t.Run("Should not cause 414 error if url is smaller than configured limit", func(t *testing.T) {
		th := SetupWithStoreMock(t)

		web := New(th.Server)
		handler := web.NewHandler(noOpHandler)

		// using the default URL length
		request := httptest.NewRequest("GET", "/api/v4/test?with=not&many=query_params", nil)
		response := httptest.NewRecorder()
		handler.ServeHTTP(response, request)
		assert.Equal(t, http.StatusOK, response.Code)
	})

	t.Run("Should cause 414 error if url is longer than configured limit", func(t *testing.T) {
		th := SetupWithStoreMock(t)

		mockStore := th.App.Srv().Store().(*mocks.Store)
		mockUserStore := mocks.UserStore{}
		mockUserStore.On("Count", mock.Anything).Return(int64(10), nil)
		mockPostStore := mocks.PostStore{}
		mockPostStore.On("GetMaxPostSize").Return(model.PostMessageMaxBytesV2, nil)
		mockSystemStore := mocks.SystemStore{}
		mockSystemStore.On("GetByName", "UpgradedFromTE").Return(&model.System{Name: "UpgradedFromTE", Value: "false"}, nil)
		mockSystemStore.On("GetByName", "InstallationDate").Return(&model.System{Name: "InstallationDate", Value: "10"}, nil)
		mockSystemStore.On("GetByName", "FirstServerRunTimestamp").Return(&model.System{Name: "FirstServerRunTimestamp", Value: "10"}, nil)

		mockStore.On("User").Return(&mockUserStore)
		mockStore.On("Post").Return(&mockPostStore)
		mockStore.On("System").Return(&mockSystemStore)
		mockStore.On("GetDBSchemaVersion").Return(1, nil)

		th.App.UpdateConfig(func(config *model.Config) {
			config.ServiceSettings.MaximumURLLength = new(10)
		})

		web := New(th.Server)
		handler := web.NewHandler(noOpHandler)

		request := httptest.NewRequest("GET", "/api/v4/test?a_url_longer_than_10_characters_including_query_params", nil)
		response := httptest.NewRecorder()
		handler.ServeHTTP(response, request)
		assert.Equal(t, http.StatusRequestURITooLong, response.Code)
	})

	t.Run("414 error should include query params in computing URL length", func(t *testing.T) {
		th := SetupWithStoreMock(t)

		mockStore := th.App.Srv().Store().(*mocks.Store)
		mockUserStore := mocks.UserStore{}
		mockUserStore.On("Count", mock.Anything).Return(int64(10), nil)
		mockPostStore := mocks.PostStore{}
		mockPostStore.On("GetMaxPostSize").Return(model.PostMessageMaxBytesV2, nil)
		mockSystemStore := mocks.SystemStore{}
		mockSystemStore.On("GetByName", "UpgradedFromTE").Return(&model.System{Name: "UpgradedFromTE", Value: "false"}, nil)
		mockSystemStore.On("GetByName", "InstallationDate").Return(&model.System{Name: "InstallationDate", Value: "10"}, nil)
		mockSystemStore.On("GetByName", "FirstServerRunTimestamp").Return(&model.System{Name: "FirstServerRunTimestamp", Value: "10"}, nil)

		mockStore.On("User").Return(&mockUserStore)
		mockStore.On("Post").Return(&mockPostStore)
		mockStore.On("System").Return(&mockSystemStore)
		mockStore.On("GetDBSchemaVersion").Return(1, nil)

		th.App.UpdateConfig(func(config *model.Config) {
			config.ServiceSettings.MaximumURLLength = new(20)
		})

		web := New(th.Server)
		handler := web.NewHandler(noOpHandler)

		// this URL is within the 20 characters limit excluding query params.
		// but this should still fail as URL length includes query params
		request := httptest.NewRequest("GET", "/api/v4/test?a_url_longer_than_10_characters_including_query_params", nil)
		response := httptest.NewRecorder()
		handler.ServeHTTP(response, request)
		assert.Equal(t, http.StatusRequestURITooLong, response.Code)
	})

	t.Run("414 error page should not send the browser into a redirect loop", func(t *testing.T) {
		th := Setup(t)

		th.App.UpdateConfig(func(config *model.Config) {
			config.ServiceSettings.MaximumURLLength = new(30)
		})

		web := New(th.Server)
		handler := web.NewStaticHandler(noOpHandler)

		// Follow the error page the way a browser would, until it settles on a page that no
		// longer sends us anywhere else.
		nextURL := "/thisurlismorethan30characterslong"
		var visited []string
		for range 5 {
			visited = append(visited, nextURL)

			request := httptest.NewRequest("GET", nextURL, nil)
			response := httptest.NewRecorder()
			handler.ServeHTTP(response, request)
			require.Equal(t, http.StatusRequestURITooLong, response.Code)

			nextURL = nextBrowserLocation(response)
			if nextURL == "" {
				body := response.Body.String()
				assert.Contains(t, body, "<h2>Error</h2>")
				assert.Contains(t, body, "URL is too long")
				assert.NotContains(t, body, "/error?")
				return
			}
		}

		require.Fail(t, "the URL too long error page kept redirecting the browser", "visited: %v", visited)
	})
}

// nextBrowserLocation returns the URL the response sends the browser to through any of the
// mechanisms the error page uses, or an empty string if the browser stays on the page.
func nextBrowserLocation(response *httptest.ResponseRecorder) string {
	if location := response.Header().Get("Location"); location != "" {
		return location
	}

	body := response.Body.String()
	for _, pattern := range []*regexp.Regexp{
		regexp.MustCompile(`window\.location = '([^']+)'`),
		regexp.MustCompile(`http-equiv="refresh" content="0; url=([^"]+)"`),
		regexp.MustCompile(`href="([^"]+)"`),
	} {
		if matches := pattern.FindStringSubmatch(body); len(matches) == 2 {
			return html.UnescapeString(strings.NewReplacer(`\u0026`, "&", `\u003D`, "=").Replace(matches[1]))
		}
	}

	return ""
}

func TestHandlerServeHTTPRequestPayloadLimit(t *testing.T) {
	jsonReaderHandler := func(context *Context, writer http.ResponseWriter, request *http.Request) {
		// read request body into a string
		var body *string
		err := json.NewDecoder(request.Body).Decode(&body)
		if err != nil {
			fmt.Printf("Error occurred reading request body, error: %s", err.Error())
			context.Err = model.NewAppError("TestHandlerServeHTTPRequestPayloadLimit", "", nil, "", http.StatusBadRequest).Wrap(err)
		} else {
			fmt.Printf("Received body- '%s'", *body)
			writer.WriteHeader(http.StatusOK)
		}
	}

	t.Run("should allow payload smaller than set limit", func(t *testing.T) {
		th := SetupWithStoreMock(t)

		web := New(th.Server)
		handler := web.NewHandler(jsonReaderHandler)

		body := strings.NewReader("\"a very small request body\"")
		request := httptest.NewRequest("POST", "/api/v4/test", body)
		response := httptest.NewRecorder()
		handler.ServeHTTP(response, request)

		assert.Equal(t, http.StatusOK, response.Code)
	})

	t.Run("Should error out when request body is larger than set limit", func(t *testing.T) {
		th := SetupWithStoreMock(t)

		mockStore := th.App.Srv().Store().(*mocks.Store)
		mockUserStore := mocks.UserStore{}
		mockUserStore.On("Count", mock.Anything).Return(int64(10), nil)
		mockPostStore := mocks.PostStore{}
		mockPostStore.On("GetMaxPostSize").Return(model.PostMessageMaxBytesV2, nil)
		mockSystemStore := mocks.SystemStore{}
		mockSystemStore.On("GetByName", "UpgradedFromTE").Return(&model.System{Name: "UpgradedFromTE", Value: "false"}, nil)
		mockSystemStore.On("GetByName", "InstallationDate").Return(&model.System{Name: "InstallationDate", Value: "10"}, nil)
		mockSystemStore.On("GetByName", "FirstServerRunTimestamp").Return(&model.System{Name: "FirstServerRunTimestamp", Value: "10"}, nil)

		mockStore.On("User").Return(&mockUserStore)
		mockStore.On("Post").Return(&mockPostStore)
		mockStore.On("System").Return(&mockSystemStore)
		mockStore.On("GetDBSchemaVersion").Return(1, nil)

		th.App.UpdateConfig(func(config *model.Config) {
			config.ServiceSettings.MaximumPayloadSizeBytes = new(int64(1))
		})

		web := New(th.Server)
		handler := web.NewHandler(jsonReaderHandler)

		// this is a 600 character long string.
		// Even though we have set the max payload size to be 1, we still need at least 513 bytes (1 byte configured + bytes.MinRead = 1 + 512 = 513) bytes.
		// This is because the buffer will always be at least bytes.MinRead bytes large, so the effective payload limit is bytes.MinRead + the configured value.
		body := strings.NewReader("\"weunfrwghyajuaqqkrecexurpmrmgpimjieymiwfhfrrrgiqpqrznkjtubwcuybyixyxwtwddpytukritccyugyeuvdtzjkkyiwhquzqkrqkhgyyfqnquzchjqkrkzfrxthduzizqtdxzqirxhzihbivmkdwpbeddepdanzuuzqxbdqfvgkwumervhghywexitbjdnvxcniuamwmqdecbbqbgnjjqwkdcucvnpwynuruztpdtmmvbpkevurpjdwdhpayaindzmnkmyybudfkjdkqwuiviriudtqytybuwfkkwpepwhpekfewnxgpkfctdqjmemngvntnizvfznaiqpbumgtcxidvawtgcdyqijbxzrgezvjmcwikiabbpqabrwfgncrmvqththepffatnhchhnmrhkuqvgrzfugzhuwicaemhcacrazmgzmrgrkuhwucfydhwxfhzfukzjhvdxkuhzjrxwippxadvwzigndxwdxvganxggjjxwdqtgqgnpqqygndviadvttwfntcreitijaqrpfygdehbcftyfcjvrfwvjmbtdptutjgtbyhbyddfecyyujgrxyujzmryymj\"")
		request := httptest.NewRequest("POST", "/api/v4/test", body)
		response := httptest.NewRecorder()
		handler.ServeHTTP(response, request)

		assert.Equal(t, http.StatusRequestEntityTooLarge, response.Code)
	})
}

func TestHandlerConnectionIdHeader(t *testing.T) {
	t.Run("should set connection id from header on request context", func(t *testing.T) {
		th := SetupWithStoreMock(t)

		connectionId := "test-connection-id-12345"
		var capturedConnectionId string

		handlerFunc := func(c *Context, w http.ResponseWriter, r *http.Request) {
			capturedConnectionId = c.AppContext.ConnectionId()
		}

		web := New(th.Server)
		handler := web.NewHandler(handlerFunc)

		request := httptest.NewRequest("GET", "/api/v4/test", nil)
		request.Header.Set(model.ConnectionId, connectionId)
		response := httptest.NewRecorder()
		handler.ServeHTTP(response, request)

		assert.Equal(t, http.StatusOK, response.Code)
		assert.Equal(t, connectionId, capturedConnectionId)
	})

	t.Run("should have empty connection id when header not present", func(t *testing.T) {
		th := SetupWithStoreMock(t)

		var capturedConnectionId string

		handlerFunc := func(c *Context, w http.ResponseWriter, r *http.Request) {
			capturedConnectionId = c.AppContext.ConnectionId()
		}

		web := New(th.Server)
		handler := web.NewHandler(handlerFunc)

		request := httptest.NewRequest("GET", "/api/v4/test", nil)
		response := httptest.NewRecorder()
		handler.ServeHTTP(response, request)

		assert.Equal(t, http.StatusOK, response.Code)
		assert.Empty(t, capturedConnectionId)
	})
}

func TestHandleContextErrorZeroStatusCode(t *testing.T) {
	t.Run("should set StatusCode to 500 when AppError has zero StatusCode", func(t *testing.T) {
		th := SetupWithStoreMock(t)

		appErr := &model.AppError{
			Message:       "Cannot add a permission that is restricted by the team or system permission scheme",
			StatusCode:    0,
			Id:            "test.error",
			Where:         "TestFunction",
			DetailedError: "test details",
		}

		c := &Context{
			App:        th.App,
			AppContext: th.Context,
			Logger:     th.App.Log(),
			Err:        appErr,
		}

		request := httptest.NewRequest("POST", "/api/v4/test", nil)
		response := httptest.NewRecorder()

		h := Handler{
			Srv: th.Server,
		}

		h.handleContextError(c, response, request)

		assert.Equal(t, http.StatusInternalServerError, c.Err.StatusCode)
		assert.Equal(t, http.StatusInternalServerError, response.Code)
	})

	t.Run("should not modify StatusCode when AppError has valid StatusCode", func(t *testing.T) {
		th := SetupWithStoreMock(t)

		appErr := model.NewAppError("TestFunction", "test.error", nil, "test details", http.StatusBadRequest)

		c := &Context{
			App:        th.App,
			AppContext: th.Context,
			Logger:     th.App.Log(),
			Err:        appErr,
		}

		request := httptest.NewRequest("POST", "/api/v4/test", nil)
		response := httptest.NewRecorder()

		h := Handler{
			Srv: th.Server,
		}

		h.handleContextError(c, response, request)

		assert.Equal(t, http.StatusBadRequest, c.Err.StatusCode)
		assert.Equal(t, http.StatusBadRequest, response.Code)
	})
}

func TestHandleContextErrorProps(t *testing.T) {
	respondWith := func(t *testing.T, th *TestHelper, appErr *model.AppError) *model.AppError {
		t.Helper()

		c := &Context{
			App:        th.App,
			AppContext: th.Context,
			Logger:     th.App.Log(),
			Err:        appErr,
		}

		request := httptest.NewRequest("POST", "/api/v4/test", nil)
		response := httptest.NewRecorder()

		h := Handler{Srv: th.Server}
		h.handleContextError(c, response, request)

		var responded model.AppError
		require.NoError(t, json.Unmarshal(response.Body.Bytes(), &responded))

		return &responded
	}

	t.Run("should wipe detailed error but keep props when developer mode is off", func(t *testing.T) {
		th := Setup(t)
		th.App.UpdateConfig(func(cfg *model.Config) {
			*cfg.ServiceSettings.EnableDeveloper = false
		})

		appErr := model.NewAppError("TestFunction", "test.error", nil, "test details", http.StatusBadRequest)
		appErr.Props = model.StringMap{"plugin_id": "com.example"}

		responded := respondWith(t, th, appErr)
		assert.Empty(t, responded.DetailedError, "developer mode off must still wipe the detailed error")
		assert.Equal(t, model.StringMap{"plugin_id": "com.example"}, responded.Props)
	})

	t.Run("hardened mode should sanitize a 5xx including props", func(t *testing.T) {
		th := Setup(t)
		th.App.UpdateConfig(func(cfg *model.Config) {
			*cfg.ServiceSettings.EnableDeveloper = false
			*cfg.ServiceSettings.EnableHardenedMode = true
		})

		appErr := model.NewAppError("TestFunction", "test.error", nil, "test details", http.StatusInternalServerError)
		appErr.Props = model.StringMap{"plugin_id": "com.example"}

		responded := respondWith(t, th, appErr)
		assert.Empty(t, responded.DetailedError)
		assert.Empty(t, responded.Props, "hardened mode must scrub props on a sanitized 5xx")
		assert.Equal(t, "Internal Server Error", responded.Message)
		assert.Empty(t, responded.Id)
	})
}

func TestTokenDigest(t *testing.T) {
	token := model.NewId()
	digest := tokenDigest(token)

	assert.NotEmpty(t, digest)
	assert.NotContains(t, digest, token)
	assert.Equal(t, digest, tokenDigest(token), "should be stable for the same input")
	assert.NotEqual(t, digest, tokenDigest(model.NewId()), "should differ for different inputs")
	assert.Equal(t, "<none>", tokenDigest(""))
}

func TestHandlerServeDoesNotLogRawToken(t *testing.T) {
	newHandler := func(th *TestHelper) Handler {
		web := New(th.Server)

		return Handler{
			Srv:            web.srv,
			HandleFunc:     handlerForCSRFToken,
			RequireSession: true,
			TrustRequester: false,
			RequireMfa:     false,
			IsStatic:       false,
		}
	}

	newSession := func(t *testing.T, th *TestHelper, isOAuth bool) *model.Session {
		session := &model.Session{
			UserId:   th.BasicUser.Id,
			CreateAt: model.GetMillis(),
			Roles:    model.SystemUserRoleId,
			IsOAuth:  isOAuth,
		}
		session.GenerateCSRF()
		th.App.SetSessionExpireInHours(session, 24)

		session, appErr := th.App.CreateSession(th.Context, session)
		require.Nil(t, appErr)

		return session
	}

	captureLogs := func(t *testing.T, th *TestHelper) *mlog.Buffer {
		buffer := &mlog.Buffer{}
		require.NoError(t, mlog.AddWriterTarget(th.TestLogger, buffer, true, mlog.StdAll...))

		return buffer
	}

	t.Run("expired or unknown session token", func(t *testing.T) {
		th := Setup(t).InitBasic(t)
		buffer := captureLogs(t, th)

		token := model.NewId()
		handler := newHandler(th)

		request := httptest.NewRequest("GET", "/api/v4/test", nil)
		request.AddCookie(&http.Cookie{Name: model.SessionCookieToken, Value: token})
		response := httptest.NewRecorder()
		handler.ServeHTTP(response, request)

		require.Equal(t, http.StatusUnauthorized, response.Code)
		require.NoError(t, th.TestLogger.Flush())

		logs := buffer.String()
		assert.NotContains(t, logs, token)
		assert.Contains(t, logs, tokenDigest(token))
	})

	t.Run("session token provided in the query string", func(t *testing.T) {
		th := Setup(t).InitBasic(t)
		buffer := captureLogs(t, th)

		session := newSession(t, th, false)
		handler := newHandler(th)

		request := httptest.NewRequest("GET", "/api/v4/test?access_token="+session.Token, nil)
		response := httptest.NewRecorder()
		handler.ServeHTTP(response, request)

		require.Equal(t, http.StatusUnauthorized, response.Code)
		require.NoError(t, th.TestLogger.Flush())

		logs := buffer.String()
		assert.NotContains(t, logs, session.Token)
		assert.Contains(t, logs, tokenDigest(session.Token))
	})

	t.Run("failed CSRF check", func(t *testing.T) {
		th := Setup(t).InitBasic(t)
		buffer := captureLogs(t, th)

		session := newSession(t, th, false)
		handler := newHandler(th)

		request := httptest.NewRequest("POST", "/api/v4/test", nil)
		request.AddCookie(&http.Cookie{Name: model.SessionCookieToken, Value: session.Token})
		response := httptest.NewRecorder()
		handler.ServeHTTP(response, request)

		require.Equal(t, http.StatusUnauthorized, response.Code)
		require.NoError(t, th.TestLogger.Flush())

		logs := buffer.String()
		assert.NotContains(t, logs, session.Token)
		assert.Contains(t, logs, "Appears to be a CSRF attempt")
		assert.Contains(t, logs, tokenDigest(session.Token))
	})

	t.Run("valid session is served without logging the token", func(t *testing.T) {
		th := Setup(t).InitBasic(t)
		buffer := captureLogs(t, th)

		session := newSession(t, th, false)
		handler := newHandler(th)

		request := httptest.NewRequest("POST", "/api/v4/test", nil)
		request.AddCookie(&http.Cookie{Name: model.SessionCookieToken, Value: session.Token})
		request.Header.Set(model.HeaderCsrfToken, session.GetCSRF())
		response := httptest.NewRecorder()
		handler.ServeHTTP(response, request)

		require.Equal(t, http.StatusOK, response.Code)
		require.NoError(t, th.TestLogger.Flush())

		assert.NotContains(t, buffer.String(), session.Token)
	})

	t.Run("user lookup failure", func(t *testing.T) {
		th := Setup(t).InitBasic(t)
		th.App.UpdateConfig(func(cfg *model.Config) { *cfg.ServiceSettings.EnableUserAccessTokens = true })
		buffer := captureLogs(t, th)

		created, appErr := th.App.CreateUserAccessToken(th.Context, &model.UserAccessToken{
			UserId:      th.BasicUser.Id,
			Description: "lookup",
		})
		require.Nil(t, appErr)

		original := th.App.Srv().Store()
		th.App.Srv().SetStore(&userLookupOuterStore{
			Store: original,
			users: &userLookupStore{
				UserStore: original.User(),
				userID:    th.BasicUser.Id,
				err:       errors.New("lookup failed"),
			},
		})
		t.Cleanup(func() { th.App.Srv().SetStore(original) })

		handler := newHandler(th)
		request := httptest.NewRequest("GET", "/api/v4/test", nil)
		request.AddCookie(&http.Cookie{Name: model.SessionCookieToken, Value: created.Token})
		response := httptest.NewRecorder()
		handler.ServeHTTP(response, request)

		require.Equal(t, http.StatusInternalServerError, response.Code)
		require.NoError(t, th.TestLogger.Flush())
		// The log buffer does not include the submitted value.
		assert.NotContains(t, buffer.String(), created.Token)
		assert.Contains(t, buffer.String(), "token_id="+created.Id)
		assert.Contains(t, buffer.String(), "user_id="+th.BasicUser.Id)
	})
}

// userLookupStore returns an error from Get for one user id. Other calls pass through.
type userLookupStore struct {
	store.UserStore
	userID string
	err    error
}

func (s *userLookupStore) Get(rctx request.CTX, id string) (*model.User, error) {
	if id == s.userID {
		return nil, s.err
	}
	return s.UserStore.Get(rctx, id)
}

// userLookupOuterStore swaps User() for userLookupStore. Other stores pass through.
type userLookupOuterStore struct {
	store.Store
	users *userLookupStore
}

func (s *userLookupOuterStore) User() store.UserStore {
	return s.users
}

type failingAttributesStore struct {
	store.AttributesStore
	err error
}

func (s *failingAttributesStore) GetSubject(_ request.CTX, _, _, _ string) (*model.Subject, error) {
	return nil, s.err
}

type attributesOuterStore struct {
	store.Store
	attrs *failingAttributesStore
}

func (s *attributesOuterStore) Attributes() store.AttributesStore {
	return s.attrs
}

func TestServeHTTPSubjectMiddleware(t *testing.T) {
	th := Setup(t).InitBasic(t)
	th.App.UpdateConfig(func(cfg *model.Config) {
		cfg.FeatureFlags.PermissionPolicies = true
		cfg.FeatureFlags.SessionAttributes = true
		*cfg.AccessControlSettings.EnableAttributeBasedAccessControl = true
	})

	session, appErr := th.App.CreateSession(th.Context, &model.Session{
		UserId: th.BasicUser.Id,
		Roles:  model.SystemUserRoleId,
		Props:  model.StringMap{},
	})
	require.Nil(t, appErr)

	var observed *model.Subject
	w := New(th.Server)
	handler := w.NewHandler(func(c *Context, rw http.ResponseWriter, r *http.Request) {
		observed = c.AppContext.Subject()
		rw.WriteHeader(http.StatusOK)
	})

	t.Run("skips subject when ABAC is inactive (no license or service)", func(t *testing.T) {
		observed = nil
		req := httptest.NewRequest(http.MethodGet, "/api/v4/test", nil)
		req.Header.Set(model.HeaderAuth, model.HeaderBearer+" "+session.Token)
		rec := httptest.NewRecorder()
		handler.ServeHTTP(rec, req)
		require.Equal(t, http.StatusOK, rec.Code)
		require.Nil(t, observed)
	})

	require.True(t, th.App.Srv().SetLicense(model.NewTestLicenseSKU(model.LicenseShortSkuEnterpriseAdvanced)))
	t.Cleanup(func() { _ = th.App.Srv().RemoveLicense() })

	mockACS := &eMocks.AccessControlServiceInterface{}
	originalACS := th.App.Srv().Channels().AccessControl
	th.App.Srv().Channels().AccessControl = mockACS
	t.Cleanup(func() { th.App.Srv().Channels().AccessControl = originalACS })

	t.Run("unauthenticated request builds no subject", func(t *testing.T) {
		observed = nil
		req := httptest.NewRequest(http.MethodGet, "/api/v4/test", nil)
		rec := httptest.NewRecorder()
		handler.ServeHTTP(rec, req)
		require.Equal(t, http.StatusOK, rec.Code)
		require.Nil(t, observed)
	})

	t.Run("authenticated request attaches subject with user and session attributes", func(t *testing.T) {
		observed = nil
		req := httptest.NewRequest(http.MethodGet, "/api/v4/test", nil)
		req.Header.Set(model.HeaderAuth, model.HeaderBearer+" "+session.Token)
		req.Header.Set("User-Agent", "Mozilla/5.0 (Macintosh; Intel Mac OS X 10_15_7)")
		rec := httptest.NewRecorder()
		handler.ServeHTTP(rec, req)
		require.Equal(t, http.StatusOK, rec.Code)
		require.NotNil(t, observed)
		require.Equal(t, th.BasicUser.Id, observed.ID)
		require.Equal(t, th.BasicUser.Email, observed.Email)
		require.Equal(t, model.SystemUserRoleId, observed.RoleForScope(model.AccessControlSubjectScopeSystem))
	})

	t.Run("subject build failure leaves Subject nil without failing unrelated route", func(t *testing.T) {
		observed = nil
		origStore := th.App.Srv().Store()
		th.App.Srv().SetStore(&attributesOuterStore{
			Store: origStore,
			attrs: &failingAttributesStore{
				AttributesStore: origStore.Attributes(),
				err:             errors.New("attribute view unavailable"),
			},
		})
		t.Cleanup(func() { th.App.Srv().SetStore(origStore) })

		req := httptest.NewRequest(http.MethodGet, "/api/v4/test", nil)
		req.Header.Set(model.HeaderAuth, model.HeaderBearer+" "+session.Token)
		rec := httptest.NewRecorder()
		handler.ServeHTTP(rec, req)
		require.Equal(t, http.StatusOK, rec.Code)
		require.Nil(t, observed)
	})
}
