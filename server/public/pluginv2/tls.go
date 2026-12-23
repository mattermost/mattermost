// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

package pluginv2

import (
	"crypto/tls"
	"crypto/x509"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"sync/atomic"

	"github.com/fsnotify/fsnotify"
)

const (
	CertFileName = "tls.crt"
	KeyFileName  = "tls.key"
	CAFileName   = "ca.crt"
)

type certSnapshot struct {
	cert   *tls.Certificate
	caPool *x509.CertPool
}

// CertReloader watches a Kubernetes TLS Secret mount directory (tls.crt, tls.key, ca.crt)
// via fsnotify and satisfies both ServerTLSProvider and ClientTLSProvider with zero
// dependency on server/v8.
type CertReloader struct {
	dir     string
	snap    atomic.Pointer[certSnapshot]
	watcher *fsnotify.Watcher
	stopCh  chan struct{}
	doneCh  chan struct{}
	once    sync.Once
}

func NewCertReloader(dir string) (*CertReloader, error) {
	r := &CertReloader{
		dir:    dir,
		stopCh: make(chan struct{}),
		doneCh: make(chan struct{}),
	}
	if err := r.Reload(); err != nil {
		return nil, err
	}
	w, err := fsnotify.NewWatcher()
	if err != nil {
		return nil, fmt.Errorf("sdk/tls: create fsnotify watcher: %w", err)
	}
	if err := w.Add(dir); err != nil {
		_ = w.Close()
		return nil, fmt.Errorf("sdk/tls: watch tls dir %q: %w", dir, err)
	}
	r.watcher = w
	go r.watchLoop()
	return r, nil
}

func (r *CertReloader) Reload() error {
	cert, err := tls.LoadX509KeyPair(filepath.Join(r.dir, CertFileName), filepath.Join(r.dir, KeyFileName))
	if err != nil {
		return fmt.Errorf("sdk/tls: load keypair: %w", err)
	}
	caPEM, err := os.ReadFile(filepath.Join(r.dir, CAFileName))
	if err != nil {
		return fmt.Errorf("sdk/tls: read ca.crt: %w", err)
	}
	pool := x509.NewCertPool()
	if !pool.AppendCertsFromPEM(caPEM) {
		return fmt.Errorf("sdk/tls: parse ca.crt: no valid PEM certificates found")
	}
	r.snap.Store(&certSnapshot{cert: &cert, caPool: pool})
	return nil
}

func (r *CertReloader) watchLoop() {
	defer close(r.doneCh)
	for {
		select {
		case <-r.stopCh:
			return
		case _, ok := <-r.watcher.Events:
			if !ok {
				return
			}
			_ = r.Reload()
		case _, ok := <-r.watcher.Errors:
			if !ok {
				return
			}
		}
	}
}

func (r *CertReloader) Close() error {
	var err error
	r.once.Do(func() {
		close(r.stopCh)
		err = r.watcher.Close()
		<-r.doneCh
	})
	return err
}

func (r *CertReloader) ServerTLSConfig() *tls.Config {
	return &tls.Config{
		MinVersion: tls.VersionTLS12,
		ClientAuth: tls.RequireAndVerifyClientCert,
		NextProtos: []string{"h2", "http/1.1"},
		GetConfigForClient: func(_ *tls.ClientHelloInfo) (*tls.Config, error) {
			s := r.snap.Load()
			return &tls.Config{
				MinVersion:   tls.VersionTLS12,
				ClientAuth:   tls.RequireAndVerifyClientCert,
				Certificates: []tls.Certificate{*s.cert},
				ClientCAs:    s.caPool,
				NextProtos:   []string{"h2", "http/1.1"},
			}, nil
		},
	}
}

func (r *CertReloader) ClientTLSConfig(serverName string, nextProtos ...string) *tls.Config {
	return &tls.Config{
		MinVersion:         tls.VersionTLS12,
		ServerName:         serverName,
		NextProtos:         nextProtos,
		InsecureSkipVerify: true, // Verified explicitly in VerifyConnection against live reloaded caPool.
		GetClientCertificate: func(_ *tls.CertificateRequestInfo) (*tls.Certificate, error) {
			return r.snap.Load().cert, nil
		},
		VerifyConnection: func(cs tls.ConnectionState) error {
			if len(cs.PeerCertificates) == 0 {
				return fmt.Errorf("sdk/tls: server presented no certificates")
			}
			s := r.snap.Load()
			intermediates := x509.NewCertPool()
			for _, ic := range cs.PeerCertificates[1:] {
				intermediates.AddCert(ic)
			}
			opts := x509.VerifyOptions{
				DNSName:       serverName,
				Roots:         s.caPool,
				Intermediates: intermediates,
				KeyUsages:     []x509.ExtKeyUsage{x509.ExtKeyUsageServerAuth},
			}
			_, err := cs.PeerCertificates[0].Verify(opts)
			return err
		},
	}
}

// RequireClientName restricts an mTLS server configuration to the client whose certificate has the
// DNS name in it. Every plugin has a certificate from the same CA as Core, so the CA alone does not
// tell them apart. The name must match exactly; wildcards don't count.
func RequireClientName(cfg *tls.Config, name string) (*tls.Config, error) {
	if name == "" {
		return nil, errors.New("sdk/tls: the DNS name in Core's certificate is required")
	}
	restrict := func(c *tls.Config) *tls.Config {
		c = c.Clone()
		verify := c.VerifyConnection
		c.VerifyConnection = func(cs tls.ConnectionState) error {
			if verify != nil {
				if err := verify(cs); err != nil {
					return err
				}
			}
			if len(cs.VerifiedChains) == 0 || !slices.ContainsFunc(cs.PeerCertificates[0].DNSNames, func(n string) bool { return strings.EqualFold(n, name) }) {
				return fmt.Errorf("sdk/tls: the client certificate is not for %q", name)
			}
			return nil
		}
		return c
	}
	out := restrict(cfg)
	if perClient := cfg.GetConfigForClient; perClient != nil {
		out.GetConfigForClient = func(hello *tls.ClientHelloInfo) (*tls.Config, error) {
			c, err := perClient(hello)
			if err != nil || c == nil {
				return c, err
			}
			return restrict(c), nil
		}
	}
	return out, nil
}
