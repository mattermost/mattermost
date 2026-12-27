// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.enterprise for license information.

package common

import (
	"context"
	"crypto/x509"
	"errors"
	"io"
	"net"
	"os"
	"strings"
)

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
