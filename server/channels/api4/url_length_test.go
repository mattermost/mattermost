// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

package api4

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/mattermost/mattermost/server/public/model"
)

// longURLPart encodes to well over the default MaximumURLLength of 2048 characters.
var longURLPart = strings.Repeat("%3C", 1000)

type urlLengthResponse struct {
	StatusCode int
	Location   string
	Body       string
}

func doURLLengthRequest(t *testing.T, httpClient *http.Client, rawURL string) urlLengthResponse {
	t.Helper()

	client := *httpClient
	client.CheckRedirect = func(*http.Request, []*http.Request) error {
		return http.ErrUseLastResponse
	}

	req, err := http.NewRequest(http.MethodGet, rawURL, nil)
	require.NoError(t, err)

	resp, err := client.Do(req)
	require.NoError(t, err)
	defer resp.Body.Close()

	body, err := io.ReadAll(resp.Body)
	require.NoError(t, err)

	return urlLengthResponse{
		StatusCode: resp.StatusCode,
		Location:   resp.Header.Get("Location"),
		Body:       string(body),
	}
}

func requireURLTooLong(t *testing.T, resp urlLengthResponse) {
	t.Helper()

	assert.Equal(t, http.StatusRequestURITooLong, resp.StatusCode)
	assert.False(t, strings.Contains(resp.Location, longURLPart), "Location header reflects the request URL")
	for _, reflected := range []string{longURLPart, "<<<<", `\u003c\u003c`, "&lt;&lt;"} {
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

func TestHandle404URLLength(t *testing.T) {
	mainHelper.Parallel(t)
	th := Setup(t)

	baseURL := th.Client.URL

	t.Run("normal length unknown API route returns 404", func(t *testing.T) {
		resp := doURLLengthRequest(t, th.Client.HTTPClient, baseURL+"/api/v4/unknown_route/abc")
		requireUnknownAPIRoute404(t, resp)
	})

	t.Run("over-length path to unknown API route returns 414", func(t *testing.T) {
		resp := doURLLengthRequest(t, th.Client.HTTPClient, baseURL+"/api/v4/unknown_route/"+longURLPart)
		requireURLTooLong(t, resp)
	})

	t.Run("over-length query to unknown API route returns 414", func(t *testing.T) {
		resp := doURLLengthRequest(t, th.Client.HTTPClient, baseURL+"/api/v4/unknown_route?q="+longURLPart)
		requireURLTooLong(t, resp)
	})

	t.Run("local mode", func(t *testing.T) {
		localBaseURL := strings.TrimSuffix(th.LocalClient.APIURL, model.APIURLSuffix)

		t.Run("normal length unknown API route returns 404", func(t *testing.T) {
			resp := doURLLengthRequest(t, th.LocalClient.HTTPClient, localBaseURL+"/api/v4/unknown_route/abc")
			requireUnknownAPIRoute404(t, resp)
		})

		t.Run("over-length path to unknown API route returns 414", func(t *testing.T) {
			resp := doURLLengthRequest(t, th.LocalClient.HTTPClient, localBaseURL+"/api/v4/unknown_route/"+longURLPart)
			requireURLTooLong(t, resp)
		})
	})
}

func TestDocumentationRedirectURLLength(t *testing.T) {
	mainHelper.Parallel(t)
	th := Setup(t)

	baseURL := th.Client.URL

	t.Run("normal length request redirects", func(t *testing.T) {
		resp := doURLLengthRequest(t, th.Client.HTTPClient, baseURL+"/_documentation?q=abc")
		assert.Equal(t, http.StatusFound, resp.StatusCode)
		assert.Equal(t, "/_documentation/?q=abc", resp.Location)
	})

	t.Run("over-length request returns 414", func(t *testing.T) {
		resp := doURLLengthRequest(t, th.Client.HTTPClient, baseURL+"/_documentation?q="+longURLPart)
		requireURLTooLong(t, resp)
	})

	t.Run("HEAD with a session cookie redirects without clearing the cookie", func(t *testing.T) {
		th.LoginBasic(t)

		req, err := http.NewRequest(http.MethodHead, baseURL+"/_documentation", nil)
		require.NoError(t, err)
		req.AddCookie(&http.Cookie{Name: model.SessionCookieToken, Value: th.Client.AuthToken})

		client := *th.Client.HTTPClient
		client.CheckRedirect = func(*http.Request, []*http.Request) error {
			return http.ErrUseLastResponse
		}
		resp, err := client.Do(req)
		require.NoError(t, err)
		defer resp.Body.Close()

		assert.Equal(t, http.StatusFound, resp.StatusCode)
		assert.Empty(t, resp.Header.Values("Set-Cookie"))
	})
}

func TestUncleanPathRedirectURLLength(t *testing.T) {
	mainHelper.Parallel(t)
	th := Setup(t)

	baseURL := th.Client.URL

	t.Run("normal length request redirects to the clean path", func(t *testing.T) {
		resp := doURLLengthRequest(t, th.Client.HTTPClient, baseURL+"//api/v4/system/ping?q=abc")
		assert.Equal(t, http.StatusMovedPermanently, resp.StatusCode)
		assert.Equal(t, "/api/v4/system/ping?q=abc", resp.Location)
	})

	t.Run("over-length request returns 414", func(t *testing.T) {
		resp := doURLLengthRequest(t, th.Client.HTTPClient, baseURL+"//api/v4/system/ping?q="+longURLPart)
		requireURLTooLong(t, resp)
	})
}

func TestStaticIndexRedirectURLLength(t *testing.T) {
	mainHelper.Parallel(t)
	th := Setup(t)

	baseURL := th.Client.URL

	for _, prefix := range []string{"/static", "/static/plugins"} {
		t.Run(prefix, func(t *testing.T) {
			t.Run("normal length request redirects", func(t *testing.T) {
				resp := doURLLengthRequest(t, th.Client.HTTPClient, baseURL+prefix+"/index.html?q=abc")
				assert.Equal(t, http.StatusMovedPermanently, resp.StatusCode)
				assert.Equal(t, "./?q=abc", resp.Location)
			})

			t.Run("over-length request returns 414", func(t *testing.T) {
				resp := doURLLengthRequest(t, th.Client.HTTPClient, baseURL+prefix+"/index.html?q="+longURLPart)
				requireURLTooLong(t, resp)
			})
		})
	}
}

func TestHostHeaderLength(t *testing.T) {
	mainHelper.Parallel(t)
	th := Setup(t)

	longHost := "localhost" + strings.Repeat("'", 3000)

	do := func(t *testing.T, host string) (*http.Response, string) {
		client := *th.Client.HTTPClient
		client.CheckRedirect = func(*http.Request, []*http.Request) error {
			return http.ErrUseLastResponse
		}
		req, err := http.NewRequest(http.MethodGet, th.Client.URL+"/login/one_time_link", nil)
		require.NoError(t, err)
		req.Host = host
		resp, err := client.Do(req)
		require.NoError(t, err)
		defer resp.Body.Close()
		body, err := io.ReadAll(resp.Body)
		require.NoError(t, err)
		return resp, string(body)
	}

	t.Run("normal host redirects", func(t *testing.T) {
		resp, _ := do(t, "localhost")
		assert.Equal(t, http.StatusFound, resp.StatusCode)
		assert.True(t, strings.HasPrefix(resp.Header.Get("Location"), "http://localhost/login"))
	})

	t.Run("over-length host is rejected", func(t *testing.T) {
		resp, body := do(t, longHost)
		assert.GreaterOrEqual(t, resp.StatusCode, http.StatusBadRequest)
		assert.NotContains(t, resp.Header.Get("Location"), strings.Repeat("'", 3000), "Location header reflects the Host header")
		assert.NotContains(t, body, strings.Repeat("&#39;", 1000), "response body reflects the Host header (%d bytes)", len(body))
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

	testCases := []struct {
		name             string
		normalPath       string
		expectedLocation string
		overLengthPath   string
	}{
		{
			name:             "subpath root without trailing slash",
			normalPath:       "/subpath?q=abc",
			expectedLocation: "/subpath/?q=abc",
			overLengthPath:   "/subpath?q=" + longURLPart,
		},
		{
			name:             "path outside the subpath",
			normalPath:       "/outside?q=abc",
			expectedLocation: "/subpath/outside?q=abc",
			overLengthPath:   "/outside?q=" + longURLPart,
		},
		{
			name:             "documentation under the subpath",
			normalPath:       "/subpath/_documentation?q=abc",
			expectedLocation: "/subpath/_documentation/?q=abc",
			overLengthPath:   "/subpath/_documentation?q=" + longURLPart,
		},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			t.Run("normal length request redirects", func(t *testing.T) {
				resp := doURLLengthRequest(t, th.Client.HTTPClient, baseURL+tc.normalPath)
				assert.Equal(t, http.StatusFound, resp.StatusCode)
				assert.Equal(t, tc.expectedLocation, resp.Location)
			})

			t.Run("over-length request returns 414", func(t *testing.T) {
				resp := doURLLengthRequest(t, th.Client.HTTPClient, baseURL+tc.overLengthPath)
				requireURLTooLong(t, resp)
			})
		})
	}

	t.Run("unknown API route under the subpath", func(t *testing.T) {
		t.Run("normal length request returns 404", func(t *testing.T) {
			resp := doURLLengthRequest(t, th.Client.HTTPClient, baseURL+"/subpath/api/v4/unknown_route/abc")
			requireUnknownAPIRoute404(t, resp)
		})

		t.Run("over-length request returns 414", func(t *testing.T) {
			resp := doURLLengthRequest(t, th.Client.HTTPClient, baseURL+"/subpath/api/v4/unknown_route/"+longURLPart)
			requireURLTooLong(t, resp)
		})
	})
}
