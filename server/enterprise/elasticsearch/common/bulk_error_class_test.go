// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.enterprise for license information.

package common

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net"
	"os"
	"testing"

	"github.com/stretchr/testify/assert"
)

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
