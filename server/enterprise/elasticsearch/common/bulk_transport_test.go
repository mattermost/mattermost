// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.enterprise for license information.

package common

import (
	"context"
	"crypto/tls"
	"encoding/pem"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"sync"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/mattermost/mattermost/server/public/shared/mlog"
	"github.com/mattermost/mattermost/server/v8/einterfaces"
)

// fakeMetrics records the calls made by the code under test and fails the
// test, through the nil embedded interface, on any other method.
type fakeMetrics struct {
	einterfaces.MetricsInterface

	mut        sync.Mutex
	inflight   int
	durations  []string
	reqBytes   []float64
	errors     map[string]int
	items      map[string]int
	phases     map[string]int
	docs       map[string]int
	dbRetries  map[string]int
	jobOutcome []string
}

func newFakeMetrics() *fakeMetrics {
	return &fakeMetrics{
		errors:    map[string]int{},
		items:     map[string]int{},
		phases:    map[string]int{},
		docs:      map[string]int{},
		dbRetries: map[string]int{},
	}
}

func (f *fakeMetrics) IncrementSearchBulkInflightRequests(string) {
	f.mut.Lock()
	defer f.mut.Unlock()
	f.inflight++
}

func (f *fakeMetrics) DecrementSearchBulkInflightRequests(string) {
	f.mut.Lock()
	defer f.mut.Unlock()
	f.inflight--
}

func (f *fakeMetrics) ObserveSearchBulkRequestDuration(_, outcome string, _ float64) {
	f.mut.Lock()
	defer f.mut.Unlock()
	f.durations = append(f.durations, outcome)
}

func (f *fakeMetrics) ObserveSearchBulkRequestBytes(_ string, bytes float64) {
	f.mut.Lock()
	defer f.mut.Unlock()
	f.reqBytes = append(f.reqBytes, bytes)
}

func (f *fakeMetrics) IncrementSearchBulkTransportErrors(_, class string) {
	f.mut.Lock()
	defer f.mut.Unlock()
	f.errors[class]++
}

func (f *fakeMetrics) AddSearchBulkItems(_, result string, count int) {
	f.mut.Lock()
	defer f.mut.Unlock()
	f.items[result] += count
}

func (f *fakeMetrics) ObserveSearchIndexJobPhaseDuration(entity, phase string, _ float64) {
	f.mut.Lock()
	defer f.mut.Unlock()
	f.phases[entity+"/"+phase]++
}

func (f *fakeMetrics) AddSearchIndexJobDocs(entity, outcome string, count int) {
	f.mut.Lock()
	defer f.mut.Unlock()
	f.docs[entity+"/"+outcome] += count
}

func (f *fakeMetrics) IncrementSearchIndexJobDBRetries(entity string) {
	f.mut.Lock()
	defer f.mut.Unlock()
	f.dbRetries[entity]++
}

func (f *fakeMetrics) ObserveSearchIndexJobDuration(outcome string, _ float64) {
	f.mut.Lock()
	defer f.mut.Unlock()
	f.jobOutcome = append(f.jobOutcome, outcome)
}

func TestClassifyTransportError(t *testing.T) {
	tests := []struct {
		name     string
		err      error
		expected string
	}{
		{"nil", nil, ""},
		{"goaway", errors.New("error reading response body: http2: server sent GOAWAY and closed the connection; LastStreamID=5825, ErrCode=NO_ERROR"), ErrorClassGoaway},
		{"stream error", errors.New("stream error: stream ID 5; INTERNAL_ERROR; received from peer"), ErrorClassStreamError},
		{"connection reset", errors.New("read tcp 10.0.0.1:1->10.0.0.2:443: read: connection reset by peer"), ErrorClassReset},
		{"deadline", fmt.Errorf("flush: %w", context.DeadlineExceeded), ErrorClassTimeout},
		{"canceled", context.Canceled, ErrorClassCanceled},
		{"unexpected eof", fmt.Errorf("flush: %w", io.ErrUnexpectedEOF), ErrorClassUnexpectedEOF},
		{"eof", io.EOF, ErrorClassEOF},
		{"file already closed", fmt.Errorf("error reading response body: %w", os.ErrClosed), ErrorClassClosed},
		{"closed connection", net.ErrClosed, ErrorClassClosed},
		{"other", errors.New("something else"), ErrorClassOther},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			assert.Equal(t, tc.expected, ClassifyTransportError(tc.err))
		})
	}
}

type roundTripperFunc func(*http.Request) (*http.Response, error)

func (f roundTripperFunc) RoundTrip(req *http.Request) (*http.Response, error) { return f(req) }

// failingBody returns some data and then fails, like a connection closed in
// the middle of a response.
type failingBody struct {
	data string
	err  error
}

func (b *failingBody) Read(p []byte) (int, error) {
	if b.data == "" {
		return 0, b.err
	}
	n := copy(p, b.data)
	b.data = b.data[n:]
	return n, nil
}

func (b *failingBody) Close() error { return nil }

func TestBulkTransport(t *testing.T) {
	logger := mlog.CreateConsoleTestLogger(t)

	do := func(t *testing.T, rt http.RoundTripper, path string) (*http.Response, error) {
		t.Helper()
		req := httptest.NewRequest(http.MethodPost, "http://localhost:9200"+path, strings.NewReader("12345"))
		return rt.RoundTrip(req)
	}

	t.Run("ok response is observed when the body is read", func(t *testing.T) {
		metrics := newFakeMetrics()
		next := roundTripperFunc(func(*http.Request) (*http.Response, error) {
			return &http.Response{StatusCode: http.StatusOK, Proto: "HTTP/2.0", Body: io.NopCloser(strings.NewReader("{}"))}, nil
		})
		rt, err := NewBulkTransport(next, nil, "opensearch", func() einterfaces.MetricsInterface { return metrics }, logger)
		require.NoError(t, err)

		res, err := do(t, rt, "/_bulk")
		require.NoError(t, err)
		assert.Equal(t, 1, metrics.inflight, "in flight until the body is read")

		_, err = io.ReadAll(res.Body)
		require.NoError(t, err)
		require.NoError(t, res.Body.Close())

		assert.Equal(t, 0, metrics.inflight)
		assert.Equal(t, []string{bulkOutcomeOK}, metrics.durations)
		assert.Equal(t, []float64{5}, metrics.reqBytes)
		assert.Empty(t, metrics.errors)
	})

	t.Run("http error status", func(t *testing.T) {
		metrics := newFakeMetrics()
		next := roundTripperFunc(func(*http.Request) (*http.Response, error) {
			return &http.Response{StatusCode: http.StatusTooManyRequests, Body: io.NopCloser(strings.NewReader("{}"))}, nil
		})
		rt, err := NewBulkTransport(next, nil, "opensearch", func() einterfaces.MetricsInterface { return metrics }, logger)
		require.NoError(t, err)

		res, err := do(t, rt, "/_bulk")
		require.NoError(t, err)
		_, _ = io.ReadAll(res.Body)
		_ = res.Body.Close()

		assert.Equal(t, []string{bulkOutcomeHTTPError}, metrics.durations)
		assert.Empty(t, metrics.errors)
	})

	t.Run("lost response after a 200 is a body read error", func(t *testing.T) {
		metrics := newFakeMetrics()
		next := roundTripperFunc(func(*http.Request) (*http.Response, error) {
			return &http.Response{
				StatusCode: http.StatusOK,
				Proto:      "HTTP/2.0",
				Body:       &failingBody{data: "{\"items\":", err: errors.New("http2: server sent GOAWAY and closed the connection; LastStreamID=5825, ErrCode=NO_ERROR")},
			}, nil
		})
		rt, err := NewBulkTransport(next, nil, "opensearch", func() einterfaces.MetricsInterface { return metrics }, logger)
		require.NoError(t, err)

		res, err := do(t, rt, "/_bulk")
		require.NoError(t, err)
		_, err = io.ReadAll(res.Body)
		require.Error(t, err)
		// Closing after the failure must not report the request twice.
		require.NoError(t, res.Body.Close())

		assert.Equal(t, 0, metrics.inflight)
		assert.Equal(t, []string{bulkOutcomeBodyReadError}, metrics.durations)
		assert.Equal(t, map[string]int{ErrorClassGoaway: 1}, metrics.errors)
	})

	t.Run("transport error", func(t *testing.T) {
		metrics := newFakeMetrics()
		next := roundTripperFunc(func(*http.Request) (*http.Response, error) {
			return nil, context.DeadlineExceeded
		})
		rt, err := NewBulkTransport(next, nil, "elasticsearch", func() einterfaces.MetricsInterface { return metrics }, logger)
		require.NoError(t, err)

		_, err = do(t, rt, "/_bulk")
		require.ErrorIs(t, err, context.DeadlineExceeded)

		assert.Equal(t, 0, metrics.inflight)
		assert.Equal(t, []string{bulkOutcomeTransportErr}, metrics.durations)
		assert.Equal(t, map[string]int{ErrorClassTimeout: 1}, metrics.errors)
	})

	t.Run("other requests are not observed", func(t *testing.T) {
		metrics := newFakeMetrics()
		var called bool
		next := roundTripperFunc(func(*http.Request) (*http.Response, error) {
			called = true
			return &http.Response{StatusCode: http.StatusOK, Body: io.NopCloser(strings.NewReader("{}"))}, nil
		})
		rt, err := NewBulkTransport(next, nil, "opensearch", func() einterfaces.MetricsInterface { return metrics }, logger)
		require.NoError(t, err)

		res, err := do(t, rt, "/posts/_search")
		require.NoError(t, err)
		_, _ = io.ReadAll(res.Body)

		assert.True(t, called)
		assert.Zero(t, metrics.inflight)
		assert.Empty(t, metrics.durations)
	})

	t.Run("works without metrics", func(t *testing.T) {
		next := roundTripperFunc(func(*http.Request) (*http.Response, error) {
			return &http.Response{StatusCode: http.StatusOK, Body: io.NopCloser(strings.NewReader("{}"))}, nil
		})
		for _, fn := range []func() einterfaces.MetricsInterface{nil, func() einterfaces.MetricsInterface { return nil }} {
			rt, err := NewBulkTransport(next, nil, "opensearch", fn, logger)
			require.NoError(t, err)

			res, err := do(t, rt, "/_bulk")
			require.NoError(t, err)
			_, err = io.ReadAll(res.Body)
			require.NoError(t, err)
		}
	})

	t.Run("a CA certificate needs a plain transport with TLS configuration", func(t *testing.T) {
		_, err := NewBulkTransport(roundTripperFunc(nil), []byte("ca"), "opensearch", nil, logger)
		require.Error(t, err)

		_, err = NewBulkTransport(&http.Transport{}, []byte("ca"), "opensearch", nil, logger)
		require.Error(t, err)

		tp := &http.Transport{TLSClientConfig: nil}
		_, err = NewBulkTransport(tp, []byte("not a certificate"), "opensearch", nil, logger)
		require.Error(t, err)
	})
}

func TestBulkTransportAppliesCACertificate(t *testing.T) {
	logger := mlog.CreateConsoleTestLogger(t)

	srv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write([]byte("{}"))
	}))
	defer srv.Close()
	caCert := pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: srv.Certificate().Raw})

	newBase := func() *http.Transport {
		return &http.Transport{TLSClientConfig: &tls.Config{}}
	}
	post := func(rt http.RoundTripper) error {
		req, err := http.NewRequest(http.MethodPost, srv.URL+"/_bulk", strings.NewReader("{}"))
		require.NoError(t, err)
		res, err := rt.RoundTrip(req)
		if err != nil {
			return err
		}
		defer res.Body.Close()
		_, err = io.ReadAll(res.Body)
		return err
	}

	t.Run("trusts the given CA", func(t *testing.T) {
		metrics := newFakeMetrics()
		rt, err := NewBulkTransport(newBase(), caCert, "opensearch", func() einterfaces.MetricsInterface { return metrics }, logger)
		require.NoError(t, err)
		require.NoError(t, post(rt))
		assert.Equal(t, []string{bulkOutcomeOK}, metrics.durations)
	})

	t.Run("without the CA the certificate is rejected", func(t *testing.T) {
		metrics := newFakeMetrics()
		rt, err := NewBulkTransport(newBase(), nil, "opensearch", func() einterfaces.MetricsInterface { return metrics }, logger)
		require.NoError(t, err)
		require.Error(t, post(rt))
		assert.Equal(t, []string{bulkOutcomeTransportErr}, metrics.durations)
		assert.Equal(t, map[string]int{ErrorClassTLS: 1}, metrics.errors)
	})
}
