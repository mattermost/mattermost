// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

package testlib

import (
	"bytes"
	"encoding/binary"
	"io"
	"net"
	"net/url"
	"sync"
	"sync/atomic"
	"testing"

	"github.com/stretchr/testify/require"
)

// PostgresFaultProxyError is the message of the ErrorResponse sent after
// AbortNextParse.
const PostgresFaultProxyError = "proxy aborted query"

// PostgresFaultProxy forwards TCP traffic to a Postgres server, optionally
// replacing the next Parse message with an ErrorResponse followed by closing
// the connection.
type PostgresFaultProxy struct {
	listener   net.Listener
	target     string
	dataSource string
	abort      atomic.Bool
	wg         sync.WaitGroup
	mut        sync.Mutex
	conns      []net.Conn
}

// NewPostgresFaultProxy starts a proxy in front of the Postgres server named by
// the dataSource URL. The proxy stops when the test ends.
func NewPostgresFaultProxy(tb testing.TB, dataSource string) *PostgresFaultProxy {
	dsn, err := url.Parse(dataSource)
	require.NoError(tb, err)
	target := dsn.Host
	if dsn.Port() == "" {
		target = net.JoinHostPort(dsn.Hostname(), "5432")
	}

	listener, err := net.Listen("tcp", "127.0.0.1:0")
	require.NoError(tb, err)
	dsn.Host = listener.Addr().String()

	p := &PostgresFaultProxy{listener: listener, target: target, dataSource: dsn.String()}
	p.wg.Go(p.acceptLoop)
	tb.Cleanup(p.close)

	return p
}

// DataSource returns the data source URL with its host replaced by the proxy.
func (p *PostgresFaultProxy) DataSource() string {
	return p.dataSource
}

// AbortNextParse makes the proxy answer the next Parse message from any client
// with an ErrorResponse and then close that client's connection without
// sending ReadyForQuery, as pgbouncer does when it drops a server connection.
func (p *PostgresFaultProxy) AbortNextParse() {
	p.abort.Store(true)
}

func (p *PostgresFaultProxy) close() {
	p.listener.Close()
	p.mut.Lock()
	for _, c := range p.conns {
		c.Close()
	}
	p.mut.Unlock()
	p.wg.Wait()
}

func (p *PostgresFaultProxy) track(c net.Conn) {
	p.mut.Lock()
	p.conns = append(p.conns, c)
	p.mut.Unlock()
}

func (p *PostgresFaultProxy) acceptLoop() {
	for {
		client, err := p.listener.Accept()
		if err != nil {
			return
		}
		server, err := net.Dial("tcp", p.target)
		if err != nil {
			client.Close()
			continue
		}
		p.track(client)
		p.track(server)

		p.wg.Go(func() {
			_, _ = io.Copy(client, server)
			client.Close()
		})
		p.wg.Go(func() {
			p.forwardFrontend(client, server)
			client.Close()
			server.Close()
		})
	}
}

// forwardFrontend relays client messages to the server one at a time so that
// a Parse message can be intercepted.
func (p *PostgresFaultProxy) forwardFrontend(client, server net.Conn) {
	const (
		sslRequestCode    = 80877103
		gssEncRequestCode = 80877104
	)

	// Untyped startup messages: SSLRequest/GSSENCRequest, then StartupMessage.
	for {
		msg, err := readPostgresMessage(client, false)
		if err != nil {
			return
		}
		if _, err = server.Write(msg); err != nil {
			return
		}
		code := binary.BigEndian.Uint32(msg[4:8])
		if code != sslRequestCode && code != gssEncRequestCode {
			break
		}
	}

	for {
		msg, err := readPostgresMessage(client, true)
		if err != nil {
			return
		}
		if msg[0] == 'P' && p.abort.CompareAndSwap(true, false) {
			_, _ = client.Write(postgresErrorResponse("08P01", PostgresFaultProxyError))
			return
		}
		if _, err = server.Write(msg); err != nil {
			return
		}
	}
}

func readPostgresMessage(r io.Reader, typed bool) ([]byte, error) {
	headerLen := 4
	if typed {
		headerLen = 5
	}
	header := make([]byte, headerLen)
	if _, err := io.ReadFull(r, header); err != nil {
		return nil, err
	}
	length := int(binary.BigEndian.Uint32(header[headerLen-4:]))
	msg := make([]byte, headerLen+length-4)
	copy(msg, header)
	if _, err := io.ReadFull(r, msg[headerLen:]); err != nil {
		return nil, err
	}
	return msg, nil
}

func postgresErrorResponse(code, message string) []byte {
	var fields bytes.Buffer
	for _, f := range []struct {
		kind  byte
		value string
	}{{'S', "ERROR"}, {'V', "ERROR"}, {'C', code}, {'M', message}} {
		fields.WriteByte(f.kind)
		fields.WriteString(f.value)
		fields.WriteByte(0)
	}
	fields.WriteByte(0)

	msg := make([]byte, 5, 5+fields.Len())
	msg[0] = 'E'
	binary.BigEndian.PutUint32(msg[1:], uint32(4+fields.Len()))
	return append(msg, fields.Bytes()...)
}
