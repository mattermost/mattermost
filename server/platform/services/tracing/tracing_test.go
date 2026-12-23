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
	"math"
	"math/big"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.opentelemetry.io/otel/sdk/trace/tracetest"
	"go.opentelemetry.io/otel/trace"
	coltracepb "go.opentelemetry.io/proto/otlp/collector/trace/v1"
	tracepb "go.opentelemetry.io/proto/otlp/trace/v1"
	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/credentials"
	"google.golang.org/grpc/metadata"
	"google.golang.org/grpc/stats"
	"google.golang.org/grpc/status"

	"github.com/mattermost/mattermost/server/public/model"
	"github.com/mattermost/mattermost/server/public/shared/mlog"
)

const testSecret = "s3cret-header-value"

var siteTest = Site{"test", trace.SpanKindServer}

// collector is an OTLP gRPC endpoint. Its export function can replace the default response.
type collector struct {
	coltracepb.UnimplementedTraceServiceServer
	addr   string
	export func(context.Context) error

	mut         sync.Mutex
	requests    []*coltracepb.ExportTraceServiceRequest
	headers     metadata.MD
	compression string
}

func (c *collector) TagRPC(ctx context.Context, _ *stats.RPCTagInfo) context.Context   { return ctx }
func (c *collector) TagConn(ctx context.Context, _ *stats.ConnTagInfo) context.Context { return ctx }
func (c *collector) HandleConn(context.Context, stats.ConnStats)                       {}

func (c *collector) HandleRPC(_ context.Context, s stats.RPCStats) {
	if header, ok := s.(*stats.InHeader); ok {
		c.mut.Lock()
		defer c.mut.Unlock()
		c.compression = header.Compression
	}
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

func (c *collector) spans() []*tracepb.Span {
	c.mut.Lock()
	defer c.mut.Unlock()

	var spans []*tracepb.Span
	for _, req := range c.requests {
		for _, rs := range req.ResourceSpans {
			for _, ss := range rs.ScopeSpans {
				spans = append(spans, ss.Spans...)
			}
		}
	}
	return spans
}

// spanNames leaves out startup spans.
func (c *collector) spanNames() []string {
	var names []string
	for _, span := range c.spans() {
		if span.Name != "tracing.startup" {
			names = append(names, span.Name)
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
	server := grpc.NewServer(append(options, grpc.StatsHandler(c))...)
	coltracepb.RegisterTraceServiceServer(server, c)
	go func() { _ = server.Serve(listener) }()
	t.Cleanup(server.Stop)
	return c
}

// trustedCertificate is for 127.0.0.1, and the test process trusts it like a system authority.
var trustedCertificate tls.Certificate

func TestMain(m *testing.M) {
	os.Exit(func() int {
		trustedCertificate = newCertificate()
		dir, err := os.MkdirTemp("", "tracing")
		if err != nil {
			panic(err)
		}
		defer os.RemoveAll(dir)

		// The system's authorities are read only once, so this has to come before any test.
		path := filepath.Join(dir, "ca.pem")
		if err := os.WriteFile(path, certificatePEM(trustedCertificate), 0600); err != nil {
			panic(err)
		}
		os.Setenv("SSL_CERT_FILE", path)
		return m.Run()
	}())
}

func newCertificate() tls.Certificate {
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		panic(err)
	}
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
	if err != nil {
		panic(err)
	}
	return tls.Certificate{Certificate: [][]byte{der}, PrivateKey: key}
}

func certificatePEM(certificate tls.Certificate) []byte {
	return pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: certificate.Certificate[0]})
}

func startTLSCollector(t *testing.T, certificate tls.Certificate) *collector {
	t.Helper()
	return startCollector(t, nil, grpc.Creds(credentials.NewServerTLSFromCert(&certificate)))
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

	s := New(settings, Identity{
		Version:   "1.2.3",
		BuildHash: "abc123",
		Hostname:  "node-1",
		Role:      RoleApp,
		ClusterID: "cluster-id",
	}, logger)
	t.Cleanup(func() {
		ctx, cancel := context.WithTimeout(context.Background(), time.Second)
		defer cancel()
		_ = s.Shutdown(ctx)
	})
	return s, buffer
}

func recordSpan(s *Service, name string) {
	_, span := s.StartSpan(context.Background(), siteTest, name)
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
	ctx, span := s.StartSpan(context.Background(), siteTest, "off")
	assert.Equal(t, context.Background(), ctx)
	assert.Nil(t, span)
	assert.False(t, span.Sampled())
	assert.Empty(t, span.TraceID())
	assert.Empty(t, span.SpanID())
	span.SetName("name")
	span.SetAttributes(Attribute{})
	span.SetError()
	span.End()

	assert.Eventually(t, func() bool { return exporterGoroutines() == 0 }, 3*time.Second, 10*time.Millisecond)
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
	assert.Equal(t, "abc123", resource["mattermost.build.hash"])
	assert.Equal(t, "app", resource["mattermost.process.role"])
	assert.Equal(t, "gzip", collector.compression)

	assert.NotContains(t, logs(t, s, buffer), testSecret)
	assert.Eventually(t, func() bool { return exporterGoroutines() == 0 }, 5*time.Second, 10*time.Millisecond)
}

func TestExportWithTLS(t *testing.T) {
	t.Run("trusted certificate", func(t *testing.T) {
		collector := startTLSCollector(t, trustedCertificate)
		settings := testSettings(collector.addr)
		settings.Insecure = new(false)
		s, _ := newTestService(t, settings)

		require.NoError(t, s.Start())
		recordSpan(s, "span")
		require.NoError(t, s.Shutdown(flushContext(t, 5*time.Second)))
		assert.Equal(t, []string{"span"}, collector.spanNames())
	})

	t.Run("untrusted certificate", func(t *testing.T) {
		untrusted := newCertificate()
		caPath := filepath.Join(t.TempDir(), "ca.pem")
		require.NoError(t, os.WriteFile(caPath, certificatePEM(untrusted), 0600))
		t.Setenv("OTEL_EXPORTER_OTLP_CERTIFICATE", caPath)
		collector := startTLSCollector(t, untrusted)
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
	other := startCollector(t, nil)
	for name, value := range map[string]string{
		"OTEL_EXPORTER_OTLP_ENDPOINT":           "http://" + other.addr,
		"OTEL_EXPORTER_OTLP_TRACES_ENDPOINT":    "http://" + other.addr,
		"OTEL_EXPORTER_OTLP_HEADERS":            "x-from-env=1",
		"OTEL_EXPORTER_OTLP_TRACES_HEADERS":     "x-from-env=1",
		"OTEL_EXPORTER_OTLP_INSECURE":           "true",
		"OTEL_EXPORTER_OTLP_TRACES_INSECURE":    "true",
		"OTEL_EXPORTER_OTLP_COMPRESSION":        "none",
		"OTEL_EXPORTER_OTLP_TRACES_COMPRESSION": "none",
		"OTEL_SPAN_ATTRIBUTE_COUNT_LIMIT":       "0",
		"OTEL_TRACES_SAMPLER":                   "always_off",
		"OTEL_SERVICE_NAME":                     "from-env",
		"OTEL_RESOURCE_ATTRIBUTES":              "service.name=from-env,service.version=from-env,deployment.environment.name=staging",
	} {
		t.Setenv(name, value)
	}

	t.Run("variables alone don't turn tracing on", func(t *testing.T) {
		s, _ := newTestService(t, testSettings(other.addr))
		assert.False(t, s.Enabled())
		assert.Eventually(t, func() bool { return exporterGoroutines() == 0 }, 3*time.Second, 10*time.Millisecond)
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
		assert.Equal(t, "1.2.3", collector.resource()["service.version"])
		assert.Equal(t, "gzip", collector.compression)
		assert.NotEmpty(t, collector.spans()[0].Attributes)
		assert.Equal(t, "staging", collector.resource()["deployment.environment.name"])
	})

	t.Run("TLS stays on", func(t *testing.T) {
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

	recordSpan(s, "ratio 0")
	unsampled, _ := s.StartSpan(context.Background(), siteTest, "unsampled parent")
	sampled, always := s.StartSampledTrace(context.Background(), siteTest, "always")

	settings.SamplingRatio = new(1.0)
	s.UpdateSettings(settings)
	recordSpan(s, "ratio 1")
	_, span := s.StartSpan(unsampled, siteTest, "child of unsampled")
	assert.False(t, span.Sampled())
	assert.Empty(t, span.TraceID())
	span.End()

	settings.SamplingRatio = new(0.0)
	s.UpdateSettings(settings)
	recordSpan(s, "ratio 0 again")
	_, child := s.StartSpan(sampled, siteTest, "child of sampled")
	assert.Equal(t, always.TraceID(), child.TraceID())
	child.End()
	always.End()

	require.NoError(t, s.Shutdown(flushContext(t, 5*time.Second)))
	assert.Equal(t, []string{"ratio 1", "child of sampled", "always"}, collector.spanNames())
}

func TestUpdateSettingsWithUnusualValues(t *testing.T) {
	s, _ := newTestService(t, testSettings("127.0.0.1:1"))
	require.NoError(t, s.Start())

	for name, ratio := range map[string]*float64{
		"NaN":      new(math.NaN()),
		"negative": new(-1.0),
	} {
		t.Run(name, func(t *testing.T) {
			s.UpdateSettings(model.TracingSettings{SamplingRatio: ratio})
			for range 100 {
				_, span := s.StartSpan(context.Background(), siteTest, "test")
				assert.False(t, span.Sampled())
			}
		})
	}
	t.Run("no values", func(t *testing.T) {
		assert.NotPanics(t, func() { s.UpdateSettings(model.TracingSettings{}) })
	})
}

func TestIncomingTraceContext(t *testing.T) {
	const traceID = "0af7651916cd43dd8448eb211c80319c"
	for name, tc := range map[string]struct {
		trust       bool
		traceparent string
		ratio       float64
		sampled     bool
		continued   bool
	}{
		"untrusted, sampled":     {false, "00-" + traceID + "-b7ad6b7169203331-01", 0, false, false},
		"untrusted, not sampled": {false, "00-" + traceID + "-b7ad6b7169203331-00", 1, true, false},
		"trusted, sampled":       {true, "00-" + traceID + "-b7ad6b7169203331-01", 0, true, true},
		"trusted, not sampled":   {true, "00-" + traceID + "-b7ad6b7169203331-00", 1, false, true},
		"trusted, invalid":       {true, "nonsense", 1, true, false},
		"trusted, missing":       {true, "", 0, false, false},
	} {
		t.Run(name, func(t *testing.T) {
			collector := startCollector(t, nil)
			settings := testSettings(collector.addr)
			s, _ := newTestService(t, settings)
			require.NoError(t, s.Start())
			settings.SamplingRatio = &tc.ratio
			settings.TrustIncomingTraceContext = &tc.trust
			s.UpdateSettings(settings)

			header := http.Header{}
			header.Set("traceparent", tc.traceparent)
			header.Set("tracestate", "vendor="+testSecret)
			ctx, span := s.StartRequestSpan(context.Background(), siteTest, "request", header)
			assert.Equal(t, tc.sampled, span.Sampled())
			spanContext := trace.SpanContextFromContext(ctx)
			assert.Equal(t, tc.continued, spanContext.TraceID().String() == traceID)
			assert.Empty(t, spanContext.TraceState().String())
			span.End()
			require.NoError(t, s.Shutdown(flushContext(t, 5*time.Second)))
		})
	}
}

func TestIncomingTraceContextWhileOff(t *testing.T) {
	settings := testSettings("127.0.0.1:1")
	settings.TrustIncomingTraceContext = new(true)
	s, _ := newTestService(t, settings)

	header := http.Header{"Traceparent": {"00-0af7651916cd43dd8448eb211c80319c-b7ad6b7169203331-01"}}
	ctx, span := s.StartRequestSpan(context.Background(), siteTest, "request", header)
	assert.False(t, span.Sampled())
	assert.Nil(t, SpanFromContext(ctx))
}

func TestStartupSpan(t *testing.T) {
	reported := func(s *Service) func() bool {
		probed := s.pipeline.probed
		return func() bool {
			select {
			case <-probed:
				return true
			default:
				return false
			}
		}
	}

	t.Run("accepted", func(t *testing.T) {
		collector := startCollector(t, nil)
		settings := testSettings(collector.addr)
		settings.SamplingRatio = new(0.0)
		s, buffer := newTestService(t, settings)
		require.NoError(t, s.Start())

		require.Eventually(t, reported(s), 10*time.Second, 10*time.Millisecond)
		require.Len(t, collector.spans(), 1)
		assert.Equal(t, "tracing.startup", collector.spans()[0].Name)
		assert.Contains(t, logs(t, s, buffer), "The trace collector accepted the startup span")
	})

	t.Run("rejected", func(t *testing.T) {
		collector := startCollector(t, func(context.Context) error {
			return status.Error(codes.Unauthenticated, "bad token "+testSecret)
		})
		s, buffer := newTestService(t, testSettings(collector.addr))
		require.NoError(t, s.Start())

		require.Eventually(t, reported(s), 10*time.Second, 10*time.Millisecond)
		output := logs(t, s, buffer)
		assert.Contains(t, output, "The trace collector didn't accept the startup span")
		assert.Contains(t, output, "Unauthenticated")
		assert.NotContains(t, output, testSecret)
	})

	t.Run("start doesn't wait for a silent collector", func(t *testing.T) {
		silent, err := net.Listen("tcp", "127.0.0.1:0")
		require.NoError(t, err)
		defer silent.Close()
		s, buffer := newTestService(t, testSettings(silent.Addr().String()))

		start := time.Now()
		require.NoError(t, s.Start())
		assert.Less(t, time.Since(start), time.Second)
		require.Error(t, s.Shutdown(flushContext(t, 100*time.Millisecond)))
		assert.NotContains(t, logs(t, s, buffer), "startup span")
	})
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

func TestExportEmptyBatch(t *testing.T) {
	exporter := newLoggingExporter(context.Background(), tracetest.NewInMemoryExporter(), mlog.CreateConsoleTestLogger(t))
	for range 2 {
		require.NoError(t, exporter.ExportSpans(context.Background(), nil))
	}
	select {
	case <-exporter.firstResult:
		t.Error("an empty batch has no result")
	default:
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
