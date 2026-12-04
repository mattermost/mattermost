// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.enterprise for license information.

package common

import (
	"context"
	"crypto/x509"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"os"
	"strings"
	"sync"
	"time"

	"github.com/mattermost/mattermost/server/public/shared/mlog"
	"github.com/mattermost/mattermost/server/v8/einterfaces"
)

// bulkSlowRequestThreshold is the duration after which a successful bulk
// request is logged as slow. It is half of the default request timeout.
const bulkSlowRequestThreshold = 15 * time.Second

// Error classes reported by ClassifyTransportError. They are used as metric
// labels, so they must stay a small, bounded set.
const (
	ErrorClassTimeout       = "timeout"
	ErrorClassCanceled      = "canceled"
	ErrorClassGoaway        = "goaway"
	ErrorClassStreamError   = "stream_error"
	ErrorClassUnexpectedEOF = "unexpected_eof"
	ErrorClassEOF           = "eof"
	ErrorClassClosed        = "closed"
	ErrorClassReset         = "reset"
	ErrorClassTLS           = "tls"
	ErrorClassOther         = "other"
)

// Outcomes of a bulk request, used as metric label values.
const (
	bulkOutcomeOK            = "ok"
	bulkOutcomeHTTPError     = "http_error"
	bulkOutcomeTransportErr  = "transport_error"
	bulkOutcomeBodyReadError = "body_read_error"
)

// ClassifyTransportError maps a client side error to a bounded class. Most
// HTTP/2 errors are unexported types in net/http, so they can only be told
// apart by their message.
func ClassifyTransportError(err error) string {
	if err == nil {
		return ""
	}

	msg := err.Error()
	switch {
	case strings.Contains(msg, "GOAWAY"):
		return ErrorClassGoaway
	case strings.Contains(msg, "stream error") || strings.Contains(msg, "RST_STREAM"):
		return ErrorClassStreamError
	case strings.Contains(msg, "connection reset"):
		return ErrorClassReset
	}

	var (
		netErr     net.Error
		unknownCA  x509.UnknownAuthorityError
		invalidCrt x509.CertificateInvalidError
		hostErr    x509.HostnameError
	)
	switch {
	case errors.Is(err, context.DeadlineExceeded):
		return ErrorClassTimeout
	case errors.Is(err, context.Canceled):
		return ErrorClassCanceled
	case errors.Is(err, io.ErrUnexpectedEOF):
		return ErrorClassUnexpectedEOF
	case errors.Is(err, io.EOF):
		return ErrorClassEOF
	case errors.Is(err, os.ErrClosed), errors.Is(err, net.ErrClosed):
		return ErrorClassClosed
	case errors.As(err, &unknownCA), errors.As(err, &invalidCrt), errors.As(err, &hostErr):
		return ErrorClassTLS
	case errors.As(err, &netErr) && netErr.Timeout():
		return ErrorClassTimeout
	}

	return ErrorClassOther
}

// NewBulkTransport wraps rt so that every bulk request is observed: duration
// (including the time to read the response body, which is where lost responses
// show up), size, protocol, in-flight count and client side error class. Other
// requests, such as searches, go through untouched.
//
// Both clients apply their CA certificate only to a plain *http.Transport, so
// when caCert is set it is applied here and the caller must clear it from the
// client config.
//
// Each attempt of a retried request is observed separately.
func NewBulkTransport(rt http.RoundTripper, caCert []byte, backend string, metricsFn func() einterfaces.MetricsInterface, logger mlog.LoggerIFace) (http.RoundTripper, error) {
	if len(caCert) > 0 {
		tp, ok := rt.(*http.Transport)
		if !ok {
			return nil, fmt.Errorf("unable to set CA certificate for transport of type %T", rt)
		}
		tp = tp.Clone()
		if tp.TLSClientConfig == nil {
			return nil, errors.New("unable to set CA certificate without a TLS configuration")
		}
		tp.TLSClientConfig.RootCAs = x509.NewCertPool()
		if !tp.TLSClientConfig.RootCAs.AppendCertsFromPEM(caCert) {
			return nil, errors.New("unable to add CA certificate")
		}
		rt = tp
	}

	return &bulkTransport{
		next:      rt,
		backend:   backend,
		metricsFn: metricsFn,
		logger:    logger,
	}, nil
}

type bulkTransport struct {
	next      http.RoundTripper
	backend   string
	metricsFn func() einterfaces.MetricsInterface
	logger    mlog.LoggerIFace
}

func (t *bulkTransport) metrics() einterfaces.MetricsInterface {
	if t.metricsFn == nil {
		return nil
	}
	return t.metricsFn()
}

func isBulkRequest(req *http.Request) bool {
	return req.URL != nil && strings.HasSuffix(req.URL.Path, "/_bulk")
}

func (t *bulkTransport) RoundTrip(req *http.Request) (*http.Response, error) {
	if !isBulkRequest(req) {
		return t.next.RoundTrip(req)
	}

	// The in-flight gauge must be decremented on the same metrics instance
	// it was incremented on, even if metrics are restarted meanwhile.
	metrics := t.metrics()
	if metrics != nil {
		metrics.IncrementSearchBulkInflightRequests(t.backend)
	}

	obs := &bulkRequestObservation{
		transport: t,
		metrics:   metrics,
		start:     time.Now(),
		reqBytes:  req.ContentLength,
	}

	res, err := t.next.RoundTrip(req)
	if err != nil {
		obs.finish(0, "", bulkOutcomeTransportErr, err)
		return res, err
	}

	obs.status = res.StatusCode
	obs.proto = res.Proto
	res.Body = &observedBody{ReadCloser: res.Body, obs: obs}
	return res, nil
}

type bulkRequestObservation struct {
	transport *bulkTransport
	metrics   einterfaces.MetricsInterface
	start     time.Time
	reqBytes  int64
	status    int
	proto     string
	once      sync.Once
}

// finish reports the request exactly once.
func (o *bulkRequestObservation) finish(status int, proto, outcome string, err error) {
	o.once.Do(func() {
		t := o.transport
		dur := time.Since(o.start)

		if o.metrics != nil {
			o.metrics.DecrementSearchBulkInflightRequests(t.backend)
			o.metrics.ObserveSearchBulkRequestDuration(t.backend, outcome, dur.Seconds())
			if o.reqBytes > 0 {
				o.metrics.ObserveSearchBulkRequestBytes(t.backend, float64(o.reqBytes))
			}
		}

		// Status and proto are only known after the headers arrived.
		if status == 0 {
			status = o.status
		}
		if proto == "" {
			proto = o.proto
		}

		fields := []mlog.Field{
			mlog.String("backend", t.backend),
			mlog.String("duration", dur.String()),
			mlog.Int("status_code", status),
			mlog.Int("request_bytes", o.reqBytes),
			mlog.String("proto", proto),
		}

		switch {
		case err != nil:
			class := ClassifyTransportError(err)
			if o.metrics != nil {
				o.metrics.IncrementSearchBulkTransportErrors(t.backend, class)
			}
			// A body read error after a 2xx means the cluster processed the
			// request, but the client could not read the response.
			fields = append(fields, mlog.String("outcome", outcome), mlog.String("error_class", class), mlog.Err(err))
			t.logger.Warn("Bulk request failed on the client side", fields...)
		case dur >= bulkSlowRequestThreshold:
			t.logger.Warn("Bulk request was slow", fields...)
		}
	})
}

// observedBody reports the request once the body is fully read, fails or is
// closed, so the duration covers the whole response.
type observedBody struct {
	io.ReadCloser
	obs *bulkRequestObservation
}

func (b *observedBody) Read(p []byte) (int, error) {
	n, err := b.ReadCloser.Read(p)
	switch {
	case err == nil:
	case errors.Is(err, io.EOF):
		b.obs.finish(0, "", b.successOutcome(), nil)
	default:
		b.obs.finish(0, "", bulkOutcomeBodyReadError, err)
	}
	return n, err
}

func (b *observedBody) Close() error {
	err := b.ReadCloser.Close()
	// Closing before the body was read is not a failure, unless it already
	// failed, in which case finish was called by Read.
	b.obs.finish(0, "", b.successOutcome(), nil)
	return err
}

func (b *observedBody) successOutcome() string {
	if b.obs.status >= http.StatusMultipleChoices {
		return bulkOutcomeHTTPError
	}
	return bulkOutcomeOK
}
