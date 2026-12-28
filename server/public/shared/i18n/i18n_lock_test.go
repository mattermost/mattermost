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
		{name: "supported locale followed by oversized value", acceptLanguage: "fr," + strings.Repeat("a", 1<<20), expected: "fr"},
		{name: "oversized list of valid entries", acceptLanguage: strings.Repeat("sw,", 1<<18) + "fr", expected: "en"},
		{name: "first supported preference", acceptLanguage: "ar, de;q=0.9", expected: "de"},
		{name: "traditional chinese region", acceptLanguage: "zh-HK", expected: "zh-TW"},
		{name: "traditional chinese script", acceptLanguage: "zh-Hant", expected: "zh-TW"},
		{name: "norwegian", acceptLanguage: "no", expected: "nb-NO"},
		{name: "norwegian bokmal", acceptLanguage: "nb", expected: "nb-NO"},
		{name: "european portuguese", acceptLanguage: "pt-PT", expected: "pt-PT"},
		{name: "brazilian portuguese", acceptLanguage: "pt-BR", expected: "pt-BR"},
		{name: "portuguese, as CLDR reads it", acceptLanguage: "pt", expected: "pt-BR"},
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

// The work done to resolve a request's locale, which happens before
// authentication, must not grow with the size of its Accept-Language header
// (MM-72216).
func TestGetTranslationsAndLocaleFromRequestBoundedWork(t *testing.T) {
	setupRequestLocaleTest(t)

	allocs := func(acceptLanguage string) float64 {
		r := httptest.NewRequest(http.MethodGet, "/", nil)
		r.Header.Set("Accept-Language", acceptLanguage)
		return testing.AllocsPerRun(10, func() { GetTranslationsAndLocaleFromRequest(r) })
	}

	short := allocs(strings.Repeat("sw,", maxAcceptLanguageLength/3))
	for _, acceptLanguage := range []string{
		strings.Repeat("sw,", 1<<18),
		strings.Repeat("sw;q=0.5,", 1<<17),
		strings.Repeat(",", 1<<20),
	} {
		assert.LessOrEqual(t, allocs(acceptLanguage), short, "allocations grew with a %d-byte header", len(acceptLanguage))
	}
}

// The package-level mutex is shared by every translation lookup, so the time it
// is held while resolving a request's locale must not grow with the size of the
// Accept-Language header.
func TestGetTranslationsAndLocaleFromRequestLockContention(t *testing.T) {
	setupRequestLocaleTest(t)

	normal := lockWait(t, "fr-CA,fr;q=0.9,en;q=0.8")
	for _, acceptLanguage := range []string{
		strings.Repeat("a", 1<<20),
		strings.Repeat(",", 1<<20),
		strings.Repeat("sw,", 1<<18),
	} {
		oversized := lockWait(t, acceptLanguage)
		t.Logf("waited %v on average for the mutex with a %d-byte header, %v with a normal one", oversized, len(acceptLanguage), normal)
		assert.Less(t, oversized, 3*normal+50*time.Microsecond, "mutex held for longer while resolving locale from an oversized Accept-Language header")
	}
}

// lockWait returns how long, on average, taking the package mutex waits while
// another goroutine resolves the locale of requests with the given
// Accept-Language header.
func lockWait(t *testing.T, acceptLanguage string) time.Duration {
	t.Helper()

	r := httptest.NewRequest(http.MethodGet, "/", nil)
	r.Header.Set("Accept-Language", acceptLanguage)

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

	var samples int
	var waited time.Duration
	deadline := time.Now().Add(250 * time.Millisecond)
	for time.Now().Before(deadline) {
		start := time.Now()
		mut.Lock()
		waited += time.Since(start)
		mut.Unlock()
		samples++
		runtime.Gosched()
	}

	close(stop)
	wg.Wait()

	require.Positive(t, samples)
	return waited / time.Duration(samples)
}
