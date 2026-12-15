// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

package i18n

import (
	"net/http"
	"net/http/httptest"
	"runtime"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/mattermost/mattermost/server/public/utils"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func setupRequestLocaleTest(t *testing.T) {
	t.Helper()

	i18nDir, found := utils.FindDir("server/i18n")
	require.True(t, found, "unable to find i18n dir")

	mut.Lock()
	previousLocales, previousDefault := locales, defaultClientLocale
	locales = make(map[string]string)
	defaultClientLocale = "en"
	err := initTranslationsWithDir(i18nDir)
	mut.Unlock()
	require.NoError(t, err)

	t.Cleanup(func() {
		mut.Lock()
		defer mut.Unlock()
		locales, defaultClientLocale = previousLocales, previousDefault
	})
}

func TestGetTranslationsAndLocaleFromRequestHeaderValues(t *testing.T) {
	setupRequestLocaleTest(t)

	for _, tc := range []struct {
		name           string
		acceptLanguage string
		expected       string
	}{
		{name: "empty", acceptLanguage: "", expected: "en"},
		{name: "base locale", acceptLanguage: "es", expected: "es"},
		{name: "full locale with fallbacks", acceptLanguage: "pt-BR,en;q=0.8", expected: "pt-BR"},
		{name: "full locale with region", acceptLanguage: "zh-CN", expected: "zh-CN"},
		{name: "unsupported region falls back to base", acceptLanguage: "en-US", expected: "en"},
		{name: "unsupported locale", acceptLanguage: "xx", expected: "en"},
		{name: "oversized value", acceptLanguage: strings.Repeat("a", 1<<20), expected: "en"},
		{name: "oversized value with separators", acceptLanguage: strings.Repeat("a", 1<<20) + "-BR,es", expected: "en"},
		{name: "malformed value discards the header", acceptLanguage: "fr," + strings.Repeat("a", 1<<20), expected: "en"},
		{name: "first supported preference", acceptLanguage: "ar, de;q=0.9", expected: "de"},
		{name: "traditional chinese region", acceptLanguage: "zh-HK", expected: "zh-TW"},
		{name: "traditional chinese script", acceptLanguage: "zh-Hant", expected: "zh-TW"},
		{name: "norwegian", acceptLanguage: "no", expected: "nb-NO"},
		{name: "norwegian bokmal", acceptLanguage: "nb", expected: "nb-NO"},
		{name: "european portuguese", acceptLanguage: "pt-PT", expected: "pt"},
		{name: "supported locale as is", acceptLanguage: "pt", expected: "pt"},
		{name: "brazilian portuguese", acceptLanguage: "pt-BR", expected: "pt-BR"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			r := httptest.NewRequest(http.MethodGet, "/", nil)
			r.Header.Set("Accept-Language", tc.acceptLanguage)

			translateFunc, locale := GetTranslationsAndLocaleFromRequest(r)
			require.NotNil(t, translateFunc)
			assert.Equal(t, tc.expected, locale)
		})
	}
}

// The package-level mutex is shared by every translation lookup, so the time it
// is held while resolving a request's locale must not grow with the size of the
// Accept-Language header.
func TestGetTranslationsAndLocaleFromRequestLockContention(t *testing.T) {
	setupRequestLocaleTest(t)

	r := httptest.NewRequest(http.MethodGet, "/", nil)
	r.Header.Set("Accept-Language", strings.Repeat("a", 1<<20))

	stop := make(chan struct{})
	var wg sync.WaitGroup
	wg.Go(func() {
		for {
			select {
			case <-stop:
				return
			default:
				GetTranslationsAndLocaleFromRequest(r)
			}
		}
	})

	// Let the background goroutine get going before sampling.
	time.Sleep(20 * time.Millisecond)

	var samples, held int
	deadline := time.Now().Add(250 * time.Millisecond)
	for time.Now().Before(deadline) {
		samples++
		if mut.TryLock() {
			mut.Unlock()
		} else {
			held++
		}
		runtime.Gosched()
	}

	close(stop)
	wg.Wait()

	require.Positive(t, samples)
	heldFraction := float64(held) / float64(samples)
	t.Logf("mutex held in %d of %d samples (%.3f)", held, samples, heldFraction)
	assert.Less(t, heldFraction, 0.5, "mutex held for too long while resolving locale from an oversized Accept-Language header")
}
