// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

package api4

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/mattermost/mattermost/server/public/model"
)

// longURLPart encodes to well over the default MaximumURLLength of 2048 characters.
var longURLPart = strings.Repeat("%3C", 1000)

type urlLengthResponse struct {
	StatusCode  int
	Location    string
	ContentType string
	SetCookie   []string
	Body        string
}

func doURLLengthRequest(t *testing.T, httpClient *http.Client, req *http.Request) urlLengthResponse {
	t.Helper()

	client := *httpClient
	client.CheckRedirect = func(*http.Request, []*http.Request) error {
		return http.ErrUseLastResponse
	}

	resp, err := client.Do(req)
	require.NoError(t, err)
	defer resp.Body.Close()

	body, err := io.ReadAll(resp.Body)
	require.NoError(t, err)

	return urlLengthResponse{
		StatusCode:  resp.StatusCode,
		Location:    resp.Header.Get("Location"),
		ContentType: resp.Header.Get("Content-Type"),
		SetCookie:   resp.Header.Values("Set-Cookie"),
		Body:        string(body),
	}
}

func getURLLength(t *testing.T, httpClient *http.Client, rawURL string) urlLengthResponse {
	t.Helper()

	req, err := http.NewRequest(http.MethodGet, rawURL, nil)
	require.NoError(t, err)
	return doURLLengthRequest(t, httpClient, req)
}

func requireURLTooLong(t *testing.T, resp urlLengthResponse) {
	t.Helper()

	assert.Equal(t, http.StatusRequestURITooLong, resp.StatusCode)
	assert.False(t, strings.Contains(resp.Location, longURLPart), "Location header reflects the request URL")
	for _, reflected := range []string{longURLPart, "<<<<", `<<`, "&lt;&lt;"} {
		assert.False(t, strings.Contains(resp.Body, reflected), "response body reflects the request URL (%d bytes)", len(resp.Body))
	}
}

func requireUnknownAPIRoute404(t *testing.T, resp urlLengthResponse) {
	t.Helper()

	require.Equal(t, http.StatusNotFound, resp.StatusCode)
	var appErr model.AppError
	require.NoError(t, json.Unmarshal([]byte(resp.Body), &appErr))
	assert.Equal(t, "api.context.404.app_error", appErr.Id)
}

func TestURLLength(t *testing.T) {
	mainHelper.Parallel(t)
	th := Setup(t)

	// Each path is requested with ?q=abc, which must behave as before, and with an
	// over-length query, which must be rejected without reflecting the URL.
	testCases := []struct {
		name             string
		path             string
		expectedStatus   int
		expectedLocation string
	}{
		{
			name:           "unknown API route",
			path:           "/api/v4/unknown_route",
			expectedStatus: http.StatusNotFound,
		},
		{
			name:             "unclean path redirect",
			path:             "//api/v4/system/ping",
			expectedStatus:   http.StatusMovedPermanently,
			expectedLocation: "/api/v4/system/ping?q=abc",
		},
		{
			name:             "static index redirect",
			path:             "/static/index.html",
			expectedStatus:   http.StatusMovedPermanently,
			expectedLocation: "./?q=abc",
		},
		{
			name:           "plugin route",
			path:           "/plugins/com.example.missing/route",
			expectedStatus: http.StatusNotFound,
		},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			resp := getURLLength(t, th.Client.HTTPClient, th.Client.URL+tc.path+"?q=abc")
			assert.Equal(t, tc.expectedStatus, resp.StatusCode)
			assert.Equal(t, tc.expectedLocation, resp.Location)

			resp = getURLLength(t, th.Client.HTTPClient, th.Client.URL+tc.path+"?q="+longURLPart)
			requireURLTooLong(t, resp)
		})
	}

	t.Run("unknown API route keeps its JSON 404", func(t *testing.T) {
		requireUnknownAPIRoute404(t, getURLLength(t, th.Client.HTTPClient, th.Client.URL+"/api/v4/unknown_route"))
	})
}

// The local mode socket is only reachable by an administrator with host access, and no
// browser consumes its responses, so the URL length limit is not applied to it.
func TestLocalModeURLLengthUnrestricted(t *testing.T) {
	mainHelper.Parallel(t)
	th := Setup(t)

	const localURL = "http://_"

	for _, tc := range []struct {
		path           string
		expectedStatus int
	}{
		{path: "/api/v4/users", expectedStatus: http.StatusOK},
		{path: "/api/v4/unknown_route", expectedStatus: http.StatusNotFound},
	} {
		t.Run(tc.path, func(t *testing.T) {
			resp := getURLLength(t, th.LocalClient.HTTPClient, localURL+tc.path+"?q="+longURLPart)
			assert.Equal(t, tc.expectedStatus, resp.StatusCode)
		})
	}
}

func TestURLLengthLeavesSessionAlone(t *testing.T) {
	mainHelper.Parallel(t)
	th := Setup(t)
	th.LoginBasic()

	// Routes that previously bypassed the session and CSRF checks must not start clearing
	// the session cookie of a request without a CSRF header.
	testCases := []struct {
		method         string
		path           string
		expectedStatus int
	}{
		{method: http.MethodHead, path: "/static/index.html", expectedStatus: http.StatusMovedPermanently},
		{method: http.MethodPost, path: "/api/v4/unknown_route", expectedStatus: http.StatusNotFound},
	}

	for _, tc := range testCases {
		t.Run(tc.method+" "+tc.path, func(t *testing.T) {
			req, err := http.NewRequest(tc.method, th.Client.URL+tc.path, nil)
			require.NoError(t, err)
			req.AddCookie(&http.Cookie{Name: model.SessionCookieToken, Value: th.Client.AuthToken})

			resp := doURLLengthRequest(t, th.Client.HTTPClient, req)
			assert.Equal(t, tc.expectedStatus, resp.StatusCode)
			assert.Empty(t, resp.SetCookie)
		})
	}
}

func TestHostHeaderLength(t *testing.T) {
	mainHelper.Parallel(t)
	th := Setup(t)

	reflectedHost := strings.Repeat("'", 3000)

	// An anonymous request to the OAuth authorize page redirects to a login URL built from the Host header.
	th.App.UpdateConfig(func(cfg *model.Config) {
		*cfg.ServiceSettings.EnableOAuthServiceProvider = true
	})
	oauthApp, appErr := th.App.CreateOAuthApp(&model.OAuthApp{
		CreatorId:    model.NewId(),
		Name:         "url length test",
		Homepage:     "https://example.com",
		CallbackUrls: []string{"https://example.com/callback"},
	})
	require.Nil(t, appErr)
	authorizePath := "/oauth/authorize?" + url.Values{
		"response_type": {model.AuthCodeResponseType},
		"client_id":     {oauthApp.Id},
		"redirect_uri":  {oauthApp.CallbackUrls[0]},
	}.Encode()

	do := func(t *testing.T, host string) urlLengthResponse {
		req, err := http.NewRequest(http.MethodGet, th.Client.URL+authorizePath, nil)
		require.NoError(t, err)
		req.Host = host
		return doURLLengthRequest(t, th.Client.HTTPClient, req)
	}

	t.Run("normal host redirects", func(t *testing.T) {
		resp := do(t, "localhost")
		assert.Equal(t, http.StatusFound, resp.StatusCode)
		assert.True(t, strings.HasPrefix(resp.Location, "http://localhost/login"))
	})

	t.Run("over-length host returns 414", func(t *testing.T) {
		resp := do(t, "localhost"+reflectedHost)
		assert.Equal(t, http.StatusRequestURITooLong, resp.StatusCode)
		assert.NotContains(t, resp.Location, reflectedHost, "Location header reflects the Host header")
		assert.NotContains(t, resp.Body, strings.Repeat("&#39;", 1000), "response body reflects the Host header (%d bytes)", len(resp.Body))
	})
}

func TestSubpathURLLength(t *testing.T) {
	if testing.Short() {
		t.SkipNow()
	}
	mainHelper.Parallel(t)

	// The subpath must be configured before the server is created so the router is
	// built under it. Login is skipped since the test clients do not use the subpath.
	dbStore, dbSettings, searchEngine := setupStores(t)
	th := setupTestHelper(t, dbStore, dbSettings, searchEngine, false, true, func(cfg *model.Config) {
		*cfg.ServiceSettings.SiteURL = "http://localhost:8065/subpath"
	}, nil)

	baseURL := fmt.Sprintf("http://localhost:%d", th.App.Srv().ListenAddr.Port)

	t.Run("path outside the subpath", func(t *testing.T) {
		resp := getURLLength(t, th.Client.HTTPClient, baseURL+"/outside?q=abc")
		assert.Equal(t, http.StatusFound, resp.StatusCode)
		assert.Equal(t, "/subpath/outside?q=abc", resp.Location)

		resp = getURLLength(t, th.Client.HTTPClient, baseURL+"/outside?q="+longURLPart)
		requireURLTooLong(t, resp)
	})

	t.Run("API route under the subpath returns a JSON 414", func(t *testing.T) {
		resp := getURLLength(t, th.Client.HTTPClient, baseURL+"/subpath/api/v4/unknown_route?q="+longURLPart)
		requireURLTooLong(t, resp)
		assert.Equal(t, "application/json", resp.ContentType)

		var appErr model.AppError
		require.NoError(t, json.Unmarshal([]byte(resp.Body), &appErr))
		assert.Equal(t, "basic_security_check.url.too_long_error", appErr.Id)
	})
}
