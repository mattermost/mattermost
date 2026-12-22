// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

package tracing

import (
	"context"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/tls"
	"crypto/x509"
	"encoding/pem"
	"math/big"
	"net"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	coltracepb "go.opentelemetry.io/proto/otlp/collector/trace/v1"
	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/credentials"
	"google.golang.org/grpc/metadata"
	"google.golang.org/grpc/status"

	"github.com/mattermost/mattermost/server/public/model"
	"github.com/mattermost/mattermost/server/public/shared/mlog"
)

const testSecret = "s3cret-header-value"

// collector is an OTLP gRPC endpoint. Its export function can replace the default response.
type collector struct {
	coltracepb.UnimplementedTraceServiceServer
	addr   string
	export func(context.Context) error

	mut      sync.Mutex
	requests []*coltracepb.ExportTraceServiceRequest
	headers  metadata.MD
}

func (c *collector) Export(ctx context.Context, req *coltracepb.ExportTraceServiceRequest) (*coltracepb.ExportTraceServiceResponse, error) {
	c.mut.Lock()
	c.requests = append(c.requests, req)
	c.headers, _ = metadata.FromIncomingContext(ctx)
	c.mut.Unlock()

	if c.export != nil {
		if err := c.export(ctx); err != nil {
			return nil, err
		}
	}
	return &coltracepb.ExportTraceServiceResponse{}, nil
}

func (c *collector) spanNames() []string {
	c.mut.Lock()
	defer c.mut.Unlock()

	var names []string
	for _, req := range c.requests {
		for _, rs := range req.ResourceSpans {
			for _, ss := range rs.ScopeSpans {
				for _, span := range ss.Spans {
					names = append(names, span.Name)
				}
			}
		}
	}
	return names
}

func (c *collector) resource() map[string]string {
	c.mut.Lock()
	defer c.mut.Unlock()

	attributes := map[string]string{}
	for _, kv := range c.requests[0].ResourceSpans[0].Resource.Attributes {
		attributes[kv.Key] = kv.Value.GetStringValue()
	}
	return attributes
}

func startCollector(t *testing.T, export func(context.Context) error, options ...grpc.ServerOption) *collector {
	t.Helper()

	listener, err := net.Listen("tcp", "127.0.0.1:0")
	require.NoError(t, err)

	c := &collector{addr: listener.Addr().String(), export: export}
	server := grpc.NewServer(options...)
	coltracepb.RegisterTraceServiceServer(server, c)
	go func() { _ = server.Serve(listener) }()
	t.Cleanup(server.Stop)
	return c
}

// testCertificate returns a certificate for 127.0.0.1 and the path of a PEM file that trusts it.
func testCertificate(t *testing.T) (tls.Certificate, string) {
	t.Helper()

	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	require.NoError(t, err)
	template := &x509.Certificate{
		SerialNumber:          big.NewInt(1),
		NotBefore:             time.Now().Add(-time.Hour),
		NotAfter:              time.Now().Add(time.Hour),
		IPAddresses:           []net.IP{net.IPv4(127, 0, 0, 1)},
		IsCA:                  true,
		BasicConstraintsValid: true,
		KeyUsage:              x509.KeyUsageDigitalSignature | x509.KeyUsageCertSign,
	}
	der, err := x509.CreateCertificate(rand.Reader, template, template, &key.PublicKey, key)
	require.NoError(t, err)

	path := filepath.Join(t.TempDir(), "ca.pem")
	require.NoError(t, os.WriteFile(path, pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: der}), 0600))
	return tls.Certificate{Certificate: [][]byte{der}, PrivateKey: key}, path
}

func testSettings(endpoint string) model.TracingSettings {
	settings := model.TracingSettings{
		Enable:        new(true),
		OTLPEndpoint:  new(endpoint),
		Insecure:      new(true),
		SamplingRatio: new(1.0),
	}
	settings.SetDefaults()
	return settings
}

func newTestService(t *testing.T, settings model.TracingSettings) (*Service, *mlog.Buffer) {
	t.Helper()

	logger, err := mlog.NewLogger()
	require.NoError(t, err)
	buffer := &mlog.Buffer{}
	require.NoError(t, mlog.AddWriterTarget(logger, buffer, true, mlog.StdAll...))
	t.Cleanup(func() { _ = logger.Shutdown() })

	s := New(settings, Identity{Version: "1.2.3", Hostname: "node-1", ClusterID: "cluster-id"}, logger)
	t.Cleanup(func() {
		ctx, cancel := context.WithTimeout(context.Background(), time.Second)
		defer cancel()
		_ = s.Shutdown(ctx)
	})
	return s, buffer
}

func recordSpan(s *Service, name string) {
	_, span := s.Tracer().Start(context.Background(), name)
	span.End()
}

func flushContext(t *testing.T, timeout time.Duration) context.Context {
	ctx, cancel := context.WithTimeout(context.Background(), timeout)
	t.Cleanup(cancel)
	return ctx
}

func logs(t *testing.T, s *Service, buffer *mlog.Buffer) string {
	t.Helper()
	require.NoError(t, s.logger.(*mlog.Logger).Flush())
	return buffer.String()
}

// exporterGoroutines counts goroutines that belong to the batch processor or a gRPC client.
func exporterGoroutines() int {
	buf := make([]byte, 1<<20)
	buf = buf[:runtime.Stack(buf, true)]
	count := 0
	for stack := range strings.SplitSeq(string(buf), "\n\n") {
		if strings.Contains(stack, "go.opentelemetry.io/otel/sdk") || strings.Contains(stack, "grpc.(*ClientConn)") || strings.Contains(stack, "transport.NewHTTP2Client") {
			count++
		}
	}
	return count
}

func TestOff(t *testing.T) {
	collector := startCollector(t, nil)
	s, _ := newTestService(t, testSettings(collector.addr))

	assert.False(t, s.Enabled())
	_, span := s.Tracer().Start(context.Background(), "off")
	assert.False(t, span.IsRecording())
	assert.False(t, span.SpanContext().IsValid())
	span.End()

	assert.Zero(t, exporterGoroutines())
	require.NoError(t, s.Shutdown(flushContext(t, time.Second)))
	assert.Empty(t, collector.spanNames())
}

func TestExport(t *testing.T) {
	collector := startCollector(t, nil)
	settings := testSettings(collector.addr)
	settings.OTLPHeaders = new("authorization=Bearer%20" + testSecret + ",x-tenant=a")
	settings.ServiceName = new("chat")
	s, buffer := newTestService(t, settings)

	require.NoError(t, s.Start())
	assert.True(t, s.Enabled())
	recordSpan(s, "span")
	require.NoError(t, s.Shutdown(flushContext(t, 5*time.Second)))

	assert.Equal(t, []string{"span"}, collector.spanNames())
	assert.Equal(t, []string{"Bearer " + testSecret}, collector.headers.Get("authorization"))
	assert.Equal(t, []string{"a"}, collector.headers.Get("x-tenant"))
	resource := collector.resource()
	assert.Equal(t, "chat", resource["service.name"])
	assert.Equal(t, "1.2.3", resource["service.version"])
	assert.Equal(t, "node-1", resource["host.name"])
	assert.Equal(t, "cluster-id", resource["service.instance.id"])

	assert.NotContains(t, logs(t, s, buffer), testSecret)
	assert.Eventually(t, func() bool { return exporterGoroutines() == 0 }, 5*time.Second, 10*time.Millisecond)
}

func TestExportWithTLS(t *testing.T) {
	certificate, caPath := testCertificate(t)
	serverCredentials := grpc.Creds(credentials.NewServerTLSFromCert(&certificate))

	t.Run("trusted certificate", func(t *testing.T) {
		t.Setenv("OTEL_EXPORTER_OTLP_CERTIFICATE", caPath)
		collector := startCollector(t, nil, serverCredentials)
		settings := testSettings(collector.addr)
		settings.Insecure = new(false)
		s, _ := newTestService(t, settings)

		require.NoError(t, s.Start())
		recordSpan(s, "span")
		require.NoError(t, s.Shutdown(flushContext(t, 5*time.Second)))
		assert.Equal(t, []string{"span"}, collector.spanNames())
	})

	t.Run("untrusted certificate", func(t *testing.T) {
		collector := startCollector(t, nil, serverCredentials)
		settings := testSettings(collector.addr)
		settings.Insecure = new(false)
		s, _ := newTestService(t, settings)

		require.NoError(t, s.Start())
		recordSpan(s, "span")
		require.Error(t, s.Shutdown(flushContext(t, 500*time.Millisecond)))
		assert.Empty(t, collector.spanNames())
	})
}

func TestSettingsWinOverEnvironment(t *testing.T) {
	_, caPath := testCertificate(t)
	other := startCollector(t, nil)
	for name, value := range map[string]string{
		"OTEL_EXPORTER_OTLP_ENDPOINT":           "http://" + other.addr,
		"OTEL_EXPORTER_OTLP_TRACES_ENDPOINT":    "http://" + other.addr,
		"OTEL_EXPORTER_OTLP_HEADERS":            "x-from-env=1",
		"OTEL_EXPORTER_OTLP_TRACES_HEADERS":     "x-from-env=1",
		"OTEL_EXPORTER_OTLP_INSECURE":           "true",
		"OTEL_EXPORTER_OTLP_TRACES_INSECURE":    "true",
		"OTEL_EXPORTER_OTLP_TRACES_CERTIFICATE": caPath,
		"OTEL_TRACES_SAMPLER":                   "always_off",
		"OTEL_SERVICE_NAME":                     "from-env",
		"OTEL_RESOURCE_ATTRIBUTES":              "service.name=from-env,deployment.environment.name=staging",
	} {
		t.Setenv(name, value)
	}

	t.Run("variables alone don't turn tracing on", func(t *testing.T) {
		s, _ := newTestService(t, testSettings(other.addr))
		assert.False(t, s.Enabled())
		assert.Zero(t, exporterGoroutines())
	})

	t.Run("without TLS", func(t *testing.T) {
		collector := startCollector(t, nil)
		s, _ := newTestService(t, testSettings(collector.addr))

		require.NoError(t, s.Start())
		recordSpan(s, "span")
		require.NoError(t, s.Shutdown(flushContext(t, 5*time.Second)))

		assert.Equal(t, []string{"span"}, collector.spanNames())
		assert.Empty(t, collector.headers.Get("x-from-env"))
		assert.Equal(t, "mattermost", collector.resource()["service.name"])
		assert.Equal(t, "staging", collector.resource()["deployment.environment.name"])
	})

	t.Run("TLS stays on", func(t *testing.T) {
		require.NoError(t, os.Unsetenv("OTEL_EXPORTER_OTLP_TRACES_CERTIFICATE"))
		plaintext := startCollector(t, nil)
		settings := testSettings(plaintext.addr)
		settings.Insecure = new(false)
		s, _ := newTestService(t, settings)

		require.NoError(t, s.Start())
		recordSpan(s, "span")
		require.Error(t, s.Shutdown(flushContext(t, 500*time.Millisecond)))
		assert.Empty(t, plaintext.spanNames())
	})

	assert.Empty(t, other.spanNames())
}

func TestSampling(t *testing.T) {
	collector := startCollector(t, nil)
	settings := testSettings(collector.addr)
	settings.SamplingRatio = new(0.0)
	s, _ := newTestService(t, settings)
	require.NoError(t, s.Start())

	recordSpan(s, "root")
	require.NoError(t, s.Shutdown(flushContext(t, 5*time.Second)))
	assert.Empty(t, collector.spanNames())
}

func TestStopAndRestart(t *testing.T) {
	collector := startCollector(t, nil)
	s, _ := newTestService(t, testSettings(collector.addr))

	require.NoError(t, s.Start())
	require.NoError(t, s.Start(), "a second start does nothing")
	recordSpan(s, "first")
	flush := s.Stop()
	assert.False(t, s.Enabled())
	recordSpan(s, "while off")

	require.NoError(t, s.Start())
	require.NoError(t, flush(flushContext(t, 5*time.Second)))
	assert.True(t, s.Enabled(), "finishing the old flush leaves the new exporter on")
	recordSpan(s, "second")
	require.NoError(t, s.Shutdown(flushContext(t, 5*time.Second)))
	assert.Equal(t, []string{"first", "second"}, collector.spanNames())

	require.NoError(t, s.Start())
	assert.False(t, s.Enabled(), "a closed service stays off")
}

func TestUnavailableCollector(t *testing.T) {
	hang := func(ctx context.Context) error {
		<-ctx.Done()
		return ctx.Err()
	}

	closed, err := net.Listen("tcp", "127.0.0.1:0")
	require.NoError(t, err)
	require.NoError(t, closed.Close())

	silent, err := net.Listen("tcp", "127.0.0.1:0")
	require.NoError(t, err)
	defer silent.Close()

	for name, endpoint := range map[string]string{
		"refuses connections":    closed.Addr().String(),
		"accepts but is silent":  silent.Addr().String(),
		"never answers requests": startCollector(t, hang).addr,
	} {
		t.Run(name, func(t *testing.T) {
			s, _ := newTestService(t, testSettings(endpoint))

			start := time.Now()
			require.NoError(t, s.Start())
			// More than the queue holds, to check that recording never blocks.
			for range 5000 {
				recordSpan(s, "span")
			}
			assert.Less(t, time.Since(start), 2*time.Second)

			start = time.Now()
			require.Error(t, s.Shutdown(flushContext(t, 300*time.Millisecond)))
			assert.Less(t, time.Since(start), 2*time.Second)
			assert.Eventually(t, func() bool { return exporterGoroutines() == 0 }, 3*time.Second, 10*time.Millisecond)
		})
	}
}

func TestExportErrorLogging(t *testing.T) {
	t.Run("rate limited, without the collector's text", func(t *testing.T) {
		collector := startCollector(t, func(context.Context) error {
			return status.Error(codes.Unauthenticated, "bad token "+testSecret)
		})
		settings := testSettings(collector.addr)
		settings.OTLPHeaders = new("authorization=" + testSecret)
		s, buffer := newTestService(t, settings)
		require.NoError(t, s.Start())

		for range 3 {
			recordSpan(s, "span")
			require.NoError(t, s.pipeline.provider.ForceFlush(flushContext(t, 5*time.Second)))
		}

		output := logs(t, s, buffer)
		assert.Equal(t, 1, strings.Count(output, "Failed to export traces"))
		assert.Contains(t, output, "Unauthenticated")
		assert.NotContains(t, output, testSecret)
	})

	t.Run("says why it can't connect", func(t *testing.T) {
		s, buffer := newTestService(t, testSettings("127.0.0.1:1"))
		require.NoError(t, s.Start())
		recordSpan(s, "span")
		require.NoError(t, s.pipeline.provider.ForceFlush(flushContext(t, 15*time.Second)))

		output := logs(t, s, buffer)
		assert.Contains(t, output, "Failed to export traces")
		assert.Contains(t, output, "connection refused")
	})
}
