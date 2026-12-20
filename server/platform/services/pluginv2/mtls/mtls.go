// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

package mtls

import (
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/tls"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/pem"
	"fmt"
	"math/big"
	"net"
	"os"
	"path/filepath"
	"sync"
	"sync/atomic"
	"time"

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

// CertReloader watches a TLS mount directory (tls.crt, tls.key, ca.crt) via fsnotify
// so Kubernetes Secret ..data symlink swaps hot-reload leaf certificates and dual-root
// CA bundles with zero dropped RPCs and zero pod restarts.
type CertReloader struct {
	dir     string
	snap    atomic.Pointer[certSnapshot]
	watcher *fsnotify.Watcher
	stopCh  chan struct{}
	doneCh  chan struct{}
	once    sync.Once
}

// NewCertReloader loads the initial cert/key/CA from dir and watches dir for live swaps.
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
		return nil, fmt.Errorf("create tls fsnotify watcher: %w", err)
	}
	if err := w.Add(dir); err != nil {
		_ = w.Close()
		return nil, fmt.Errorf("watch tls dir %q: %w", dir, err)
	}
	r.watcher = w
	go r.watchLoop()
	return r, nil
}

// Reload reads tls.crt, tls.key, and ca.crt from dir and atomically swaps the active snapshot.
// On partial/transient read error during a swap, the previous valid snapshot stays active.
func (r *CertReloader) Reload() error {
	cert, err := tls.LoadX509KeyPair(filepath.Join(r.dir, CertFileName), filepath.Join(r.dir, KeyFileName))
	if err != nil {
		return fmt.Errorf("load keypair: %w", err)
	}
	caPEM, err := os.ReadFile(filepath.Join(r.dir, CAFileName))
	if err != nil {
		return fmt.Errorf("read ca.crt: %w", err)
	}
	pool := x509.NewCertPool()
	if !pool.AppendCertsFromPEM(caPEM) {
		return fmt.Errorf("parse ca.crt: no valid PEM certificates found")
	}
	r.snap.Store(&certSnapshot{
		cert:   &cert,
		caPool: pool,
	})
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
		if r.watcher != nil {
			err = r.watcher.Close()
		}
		<-r.doneCh
	})
	return err
}

// ServerTLSConfig returns an mTLS server config (ALPN ["h2", "http/1.1"]) whose leaf
// certificate and ClientCAs pool refresh dynamically on every new TLS handshake.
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

// ClientTLSConfig returns an mTLS client config that pins serverName against the live
// reloaded RootCAs pool and presents the live reloaded client leaf certificate.
// Pass explicit nextProtos (e.g. "h2") when needed; leaving it empty allows Go's
// http.Transport (with ForceAttemptHTTP2) or gRPC to negotiate ALPN safely.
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
				return fmt.Errorf("mtls: server presented no certificates")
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

// ExtractClientSAN returns the verified client leaf certificate's primary DNS SAN.
// X.509 Common Name is intentionally ignored (left empty by Plugin v2 issuance).
func ExtractClientSAN(cs *tls.ConnectionState) (string, error) {
	if cs == nil || len(cs.VerifiedChains) == 0 || len(cs.VerifiedChains[0]) == 0 {
		return "", fmt.Errorf("mtls: missing verified client certificate")
	}
	leaf := cs.VerifiedChains[0][0]
	if len(leaf.DNSNames) == 0 || leaf.DNSNames[0] == "" {
		return "", fmt.Errorf("mtls: client certificate has no DNS SAN")
	}
	return leaf.DNSNames[0], nil
}

// InternalCA is an ECDSA P-256 CA for airgap Kubernetes / Operator internal issuance
// and integration testing. Leaf certificates always leave CommonName empty.
type InternalCA struct {
	Cert    *x509.Certificate
	Key     *ecdsa.PrivateKey
	CertPEM []byte
}

func GenerateInternalCA(org string, validity time.Duration) (*InternalCA, error) {
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		return nil, err
	}
	serial, err := rand.Int(rand.Reader, new(big.Int).Lsh(big.NewInt(1), 128))
	if err != nil {
		return nil, err
	}
	now := time.Now().Add(-1 * time.Minute)
	tmpl := &x509.Certificate{
		SerialNumber:          serial,
		Subject:               pkix.Name{Organization: []string{org}},
		NotBefore:             now,
		NotAfter:              now.Add(validity),
		KeyUsage:              x509.KeyUsageCertSign | x509.KeyUsageCRLSign,
		BasicConstraintsValid: true,
		IsCA:                  true,
	}
	der, err := x509.CreateCertificate(rand.Reader, tmpl, tmpl, &key.PublicKey, key)
	if err != nil {
		return nil, err
	}
	parsed, err := x509.ParseCertificate(der)
	if err != nil {
		return nil, err
	}
	return &InternalCA{
		Cert:    parsed,
		Key:     key,
		CertPEM: pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: der}),
	}, nil
}

// IssueLeafCert mints an ECDSA P-256 leaf certificate with an empty X.509 Common Name
// and the given DNS SAN (plus optional IP SANs for loopback testing).
func (ca *InternalCA) IssueLeafCert(dnsSAN string, validity time.Duration, ips ...net.IP) (certPEM, keyPEM []byte, err error) {
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		return nil, nil, err
	}
	serial, err := rand.Int(rand.Reader, new(big.Int).Lsh(big.NewInt(1), 128))
	if err != nil {
		return nil, nil, err
	}
	now := time.Now().Add(-1 * time.Minute)
	tmpl := &x509.Certificate{
		SerialNumber: serial,
		// Subject.CommonName intentionally left empty: 74-char SaaS SANs exceed 64-char CN limit.
		Subject:     pkix.Name{},
		NotBefore:   now,
		NotAfter:    now.Add(validity),
		KeyUsage:    x509.KeyUsageDigitalSignature,
		ExtKeyUsage: []x509.ExtKeyUsage{x509.ExtKeyUsageServerAuth, x509.ExtKeyUsageClientAuth},
		DNSNames:    []string{dnsSAN},
		IPAddresses: ips,
	}
	der, err := x509.CreateCertificate(rand.Reader, tmpl, ca.Cert, &key.PublicKey, ca.Key)
	if err != nil {
		return nil, nil, err
	}
	keyDER, err := x509.MarshalECPrivateKey(key)
	if err != nil {
		return nil, nil, err
	}
	return pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: der}),
		pem.EncodeToMemory(&pem.Block{Type: "EC PRIVATE KEY", Bytes: keyDER}),
		nil
}

// WriteCertDir atomically writes tls.crt, tls.key, and ca.crt into dir.
func WriteCertDir(dir string, certPEM, keyPEM, caPEM []byte) error {
	if err := os.MkdirAll(dir, 0700); err != nil {
		return err
	}
	writeAtomic := func(name string, data []byte, perm os.FileMode) error {
		tmp := filepath.Join(dir, "."+name+".tmp")
		if err := os.WriteFile(tmp, data, perm); err != nil {
			return err
		}
		return os.Rename(tmp, filepath.Join(dir, name))
	}
	if err := writeAtomic(CAFileName, caPEM, 0600); err != nil {
		return err
	}
	if err := writeAtomic(KeyFileName, keyPEM, 0600); err != nil {
		return err
	}
	return writeAtomic(CertFileName, certPEM, 0600)
}
