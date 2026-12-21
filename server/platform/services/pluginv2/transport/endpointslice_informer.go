// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

package transport

import (
	"bufio"
	"context"
	"crypto/tls"
	"crypto/x509"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"os"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"
)

const (
	defaultInClusterTokenFile = "/var/run/secrets/kubernetes.io/serviceaccount/token"
	defaultInClusterCAFile    = "/var/run/secrets/kubernetes.io/serviceaccount/ca.crt"
	defaultWatchTimeout       = 5 * time.Minute
	defaultRetryMin           = 100 * time.Millisecond
	defaultRetryMax           = 5 * time.Second
)

var (
	inClusterTokenFile = defaultInClusterTokenFile
	inClusterCAFile    = defaultInClusterCAFile
)

// normalizeEndpointSliceServiceName strips trailing Kubernetes service DNS suffixes
// (e.g. ".<namespace>.svc" or ".<namespace>.svc.cluster.local") so the value matches
// the short Service name in the kubernetes.io/service-name EndpointSlice label.
func normalizeEndpointSliceServiceName(namespace, serviceName string) string {
	svc := strings.TrimSpace(serviceName)
	svc = strings.TrimSuffix(svc, ".")
	ns := strings.TrimSpace(namespace)
	if ns != "" {
		marker := "." + ns + ".svc"
		if idx := strings.Index(svc, marker); idx > 0 {
			rest := svc[idx+len(marker):]
			if rest == "" || strings.HasPrefix(rest, ".") {
				return svc[:idx]
			}
		}
	}
	if idx := strings.Index(svc, ".svc"); idx > 0 {
		rest := svc[idx+len(".svc"):]
		if rest == "" || strings.HasPrefix(rest, ".") {
			if dot := strings.IndexByte(svc[:idx], '.'); dot > 0 {
				return svc[:dot]
			}
		}
	}
	return svc
}

// K8sObjectMeta is the minimal Kubernetes ObjectMeta subset used by EndpointSlice list/watch.
type K8sObjectMeta struct {
	Name            string `json:"name"`
	Namespace       string `json:"namespace,omitempty"`
	ResourceVersion string `json:"resourceVersion,omitempty"`
}

// K8sListMeta is the minimal Kubernetes ListMeta subset.
type K8sListMeta struct {
	ResourceVersion string `json:"resourceVersion,omitempty"`
}

// K8sEndpointConditions mirrors discovery.k8s.io/v1 EndpointConditions.
type K8sEndpointConditions struct {
	Ready       *bool `json:"ready,omitempty"`
	Serving     *bool `json:"serving,omitempty"`
	Terminating *bool `json:"terminating,omitempty"`
}

// K8sEndpoint mirrors discovery.k8s.io/v1 Endpoint.
type K8sEndpoint struct {
	Addresses  []string              `json:"addresses"`
	Conditions K8sEndpointConditions `json:"conditions"`
}

// K8sEndpointPort mirrors discovery.k8s.io/v1 EndpointPort.
type K8sEndpointPort struct {
	Name     string `json:"name,omitempty"`
	Port     *int32 `json:"port,omitempty"`
	Protocol string `json:"protocol,omitempty"`
}

// K8sEndpointSlice mirrors discovery.k8s.io/v1 EndpointSlice.
type K8sEndpointSlice struct {
	APIVersion  string            `json:"apiVersion,omitempty"`
	Kind        string            `json:"kind,omitempty"`
	Metadata    K8sObjectMeta     `json:"metadata"`
	AddressType string            `json:"addressType,omitempty"`
	Endpoints   []K8sEndpoint     `json:"endpoints"`
	Ports       []K8sEndpointPort `json:"ports,omitempty"`
}

// K8sEndpointSliceList mirrors discovery.k8s.io/v1 EndpointSliceList.
type K8sEndpointSliceList struct {
	APIVersion string             `json:"apiVersion,omitempty"`
	Kind       string             `json:"kind,omitempty"`
	Metadata   K8sListMeta        `json:"metadata"`
	Items      []K8sEndpointSlice `json:"items"`
}

// K8sWatchEvent mirrors Kubernetes watch.Event JSON framing.
type K8sWatchEvent struct {
	Type   string          `json:"type"`
	Object json.RawMessage `json:"object"`
}

type k8sStatus struct {
	Code    int    `json:"code"`
	Reason  string `json:"reason"`
	Message string `json:"message"`
}

// EndpointSliceInformerConfig configures a zero-dependency Kubernetes discovery.k8s.io/v1
// EndpointSlice list+watch informer targeting a single plugin Service.
type EndpointSliceInformerConfig struct {
	APIServerURL   string
	Namespace      string
	ServiceName    string
	DefaultPort    string
	TargetPortName string

	BearerToken string
	TokenFile   string
	CAFile      string
	HTTPClient  *http.Client

	WatchTimeout time.Duration
	RetryMin     time.Duration
	RetryMax     time.Duration
}

// InClusterEndpointSliceConfig builds an EndpointSliceInformerConfig from standard
// Kubernetes in-cluster environment variables and service account files.
// Returns (cfg, false) when not running inside a Kubernetes pod.
func InClusterEndpointSliceConfig(namespace, serviceName, defaultPort string) (EndpointSliceInformerConfig, bool) {
	host := strings.TrimSpace(os.Getenv("KUBERNETES_SERVICE_HOST"))
	port := strings.TrimSpace(os.Getenv("KUBERNETES_SERVICE_PORT"))
	if host == "" || port == "" || namespace == "" || serviceName == "" {
		return EndpointSliceInformerConfig{}, false
	}
	if _, err := os.Stat(inClusterTokenFile); err != nil {
		return EndpointSliceInformerConfig{}, false
	}
	return EndpointSliceInformerConfig{
		APIServerURL: "https://" + net.JoinHostPort(host, port),
		Namespace:    namespace,
		ServiceName:  normalizeEndpointSliceServiceName(namespace, serviceName),
		DefaultPort:  defaultPort,
		TokenFile:    inClusterTokenFile,
		CAFile:       inClusterCAFile,
	}, true
}

// EndpointSliceInformer watches Kubernetes discovery.k8s.io/v1 EndpointSlices for a
// Service and pushes ready pod endpoints to an EndpointResolver via UpdateEndpoints.
type EndpointSliceInformer struct {
	cfg      EndpointSliceInformerConfig
	resolver *EndpointResolver
	client   *http.Client

	mu       sync.Mutex
	slices   map[string]K8sEndpointSlice
	syncedCh chan struct{}
	syncOnce sync.Once

	syncCount   atomic.Int64
	watchEvents atomic.Int64

	cancel   context.CancelFunc
	doneCh   chan struct{}
	stopOnce sync.Once
	started  atomic.Bool
}

// NewEndpointSliceInformer validates cfg and creates an EndpointSliceInformer.
func NewEndpointSliceInformer(cfg EndpointSliceInformerConfig, resolver *EndpointResolver) (*EndpointSliceInformer, error) {
	if resolver == nil {
		return nil, errors.New("pluginv2/transport: EndpointResolver is required")
	}
	if strings.TrimSpace(cfg.APIServerURL) == "" {
		return nil, errors.New("pluginv2/transport: APIServerURL is required")
	}
	if strings.TrimSpace(cfg.Namespace) == "" || strings.TrimSpace(cfg.ServiceName) == "" {
		return nil, errors.New("pluginv2/transport: Namespace and ServiceName are required")
	}
	cfg.ServiceName = normalizeEndpointSliceServiceName(cfg.Namespace, cfg.ServiceName)
	cfg.APIServerURL = strings.TrimRight(strings.TrimSpace(cfg.APIServerURL), "/")
	if cfg.WatchTimeout <= 0 {
		cfg.WatchTimeout = defaultWatchTimeout
	}
	if cfg.RetryMin <= 0 {
		cfg.RetryMin = defaultRetryMin
	}
	if cfg.RetryMax <= 0 {
		cfg.RetryMax = defaultRetryMax
	}
	if cfg.RetryMax < cfg.RetryMin {
		cfg.RetryMax = cfg.RetryMin
	}

	httpClient := cfg.HTTPClient
	if httpClient == nil {
		tr := &http.Transport{
			DialContext:         (&net.Dialer{Timeout: 5 * time.Second, KeepAlive: 30 * time.Second}).DialContext,
			TLSHandshakeTimeout: 5 * time.Second,
			ForceAttemptHTTP2:   true,
		}
		if cfg.CAFile != "" {
			caPEM, err := os.ReadFile(cfg.CAFile)
			if err != nil {
				return nil, fmt.Errorf("pluginv2/transport: read K8s CA file %q: %w", cfg.CAFile, err)
			}
			pool := x509.NewCertPool()
			if !pool.AppendCertsFromPEM(caPEM) {
				return nil, fmt.Errorf("pluginv2/transport: invalid PEM in K8s CA file %q", cfg.CAFile)
			}
			tr.TLSClientConfig = &tls.Config{
				MinVersion: tls.VersionTLS12,
				RootCAs:    pool,
			}
		}
		httpClient = &http.Client{Transport: tr}
	}

	return &EndpointSliceInformer{
		cfg:      cfg,
		resolver: resolver,
		client:   httpClient,
		slices:   make(map[string]K8sEndpointSlice),
		syncedCh: make(chan struct{}),
		doneCh:   make(chan struct{}),
	}, nil
}

// Start launches the background list+watch loop. Safe to call once.
func (inf *EndpointSliceInformer) Start(ctx context.Context) {
	if !inf.started.CompareAndSwap(false, true) {
		return
	}
	if ctx == nil {
		ctx = context.Background()
	}
	runCtx, cancel := context.WithCancel(ctx)
	inf.cancel = cancel
	go inf.run(runCtx)
}

// Stop cancels the list+watch loop and waits for it to exit.
func (inf *EndpointSliceInformer) Stop() {
	inf.stopOnce.Do(func() {
		if inf.cancel != nil {
			inf.cancel()
		}
		if inf.started.Load() {
			<-inf.doneCh
		}
	})
}

// Synced returns a channel closed once the initial EndpointSlice list succeeds.
func (inf *EndpointSliceInformer) Synced() <-chan struct{} {
	return inf.syncedCh
}

// SyncCount returns the number of full EndpointSlice list syncs completed.
func (inf *EndpointSliceInformer) SyncCount() int64 {
	return inf.syncCount.Load()
}

// WatchEvents returns the number of watch events processed.
func (inf *EndpointSliceInformer) WatchEvents() int64 {
	return inf.watchEvents.Load()
}

func (inf *EndpointSliceInformer) run(ctx context.Context) {
	defer close(inf.doneCh)
	backoff := inf.cfg.RetryMin

	for {
		if ctx.Err() != nil {
			return
		}
		rv, err := inf.listOnce(ctx)
		if err != nil {
			if ctx.Err() != nil {
				return
			}
			inf.sleepBackoff(ctx, backoff)
			backoff = min(backoff*2, inf.cfg.RetryMax)
			continue
		}
		backoff = inf.cfg.RetryMin
		inf.syncOnce.Do(func() { close(inf.syncedCh) })

		if watchErr := inf.watchLoop(ctx, rv); watchErr != nil && ctx.Err() == nil {
			inf.sleepBackoff(ctx, backoff)
			backoff = min(backoff*2, inf.cfg.RetryMax)
		}
	}
}

func (inf *EndpointSliceInformer) sleepBackoff(ctx context.Context, d time.Duration) {
	timer := time.NewTimer(d)
	defer timer.Stop()
	select {
	case <-ctx.Done():
	case <-timer.C:
	}
}

func (inf *EndpointSliceInformer) bearerToken() string {
	if inf.cfg.BearerToken != "" {
		return inf.cfg.BearerToken
	}
	if inf.cfg.TokenFile != "" {
		data, err := os.ReadFile(inf.cfg.TokenFile)
		if err == nil {
			return strings.TrimSpace(string(data))
		}
	}
	return ""
}

func (inf *EndpointSliceInformer) buildURL(watch bool, resourceVersion string) string {
	q := url.Values{}
	q.Set("labelSelector", "kubernetes.io/service-name="+inf.cfg.ServiceName)
	if watch {
		q.Set("watch", "true")
		q.Set("allowWatchBookmarks", "true")
		if resourceVersion != "" {
			q.Set("resourceVersion", resourceVersion)
		}
		timeoutSec := int(inf.cfg.WatchTimeout.Seconds())
		if timeoutSec <= 0 {
			timeoutSec = 60
		}
		q.Set("timeoutSeconds", strconv.Itoa(timeoutSec))
	}
	return fmt.Sprintf("%s/apis/discovery.k8s.io/v1/namespaces/%s/endpointslices?%s",
		inf.cfg.APIServerURL,
		url.PathEscape(inf.cfg.Namespace),
		q.Encode(),
	)
}

func (inf *EndpointSliceInformer) newRequest(ctx context.Context, targetURL string) (*http.Request, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, targetURL, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("Accept", "application/json")
	if tok := inf.bearerToken(); tok != "" {
		req.Header.Set("Authorization", "Bearer "+tok)
	}
	return req, nil
}

func (inf *EndpointSliceInformer) listOnce(ctx context.Context) (string, error) {
	listCtx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()

	req, err := inf.newRequest(listCtx, inf.buildURL(false, ""))
	if err != nil {
		return "", err
	}
	resp, err := inf.client.Do(req)
	if err != nil {
		return "", err
	}
	defer func() { _ = resp.Body.Close() }()

	if resp.StatusCode != http.StatusOK {
		body, _ := io.ReadAll(io.LimitReader(resp.Body, 1024))
		return "", fmt.Errorf("endpointslice list HTTP %d: %s", resp.StatusCode, strings.TrimSpace(string(body)))
	}

	var list K8sEndpointSliceList
	if err := json.NewDecoder(resp.Body).Decode(&list); err != nil {
		return "", fmt.Errorf("endpointslice list decode: %w", err)
	}

	inf.mu.Lock()
	inf.slices = make(map[string]K8sEndpointSlice, len(list.Items))
	for _, item := range list.Items {
		if item.Metadata.Name != "" {
			inf.slices[item.Metadata.Name] = item
		}
	}
	addrs := inf.extractReadyLocked()
	inf.mu.Unlock()

	inf.resolver.UpdateEndpoints(addrs)
	inf.syncCount.Add(1)
	return list.Metadata.ResourceVersion, nil
}

func (inf *EndpointSliceInformer) watchLoop(ctx context.Context, resourceVersion string) error {
	for {
		if ctx.Err() != nil {
			return ctx.Err()
		}
		watchCtx, cancel := context.WithTimeout(ctx, inf.cfg.WatchTimeout+10*time.Second)
		req, err := inf.newRequest(watchCtx, inf.buildURL(true, resourceVersion))
		if err != nil {
			cancel()
			return err
		}
		resp, err := inf.client.Do(req)
		if err != nil {
			cancel()
			return err
		}
		if resp.StatusCode != http.StatusOK {
			body, _ := io.ReadAll(io.LimitReader(resp.Body, 1024))
			_ = resp.Body.Close()
			cancel()
			return fmt.Errorf("endpointslice watch HTTP %d: %s", resp.StatusCode, strings.TrimSpace(string(body)))
		}

		nextRV, needRelist, streamErr := inf.consumeWatchStream(resp.Body, resourceVersion)
		_ = resp.Body.Close()
		cancel()

		if nextRV != "" {
			resourceVersion = nextRV
		}
		if needRelist {
			return errors.New("endpointslice watch requested relist")
		}
		if streamErr != nil {
			return streamErr
		}
	}
}

func (inf *EndpointSliceInformer) consumeWatchStream(r io.Reader, currentRV string) (string, bool, error) {
	scanner := bufio.NewScanner(r)
	// Allow EndpointSlice JSON lines up to 4 MiB.
	scanner.Buffer(make([]byte, 64*1024), 4*1024*1024)

	rv := currentRV
	for scanner.Scan() {
		line := strings.TrimSpace(scanner.Text())
		if line == "" {
			continue
		}
		var ev K8sWatchEvent
		if err := json.Unmarshal([]byte(line), &ev); err != nil {
			return rv, false, fmt.Errorf("endpointslice watch decode: %w", err)
		}
		inf.watchEvents.Add(1)

		switch strings.ToUpper(ev.Type) {
		case "ERROR":
			var st k8sStatus
			_ = json.Unmarshal(ev.Object, &st)
			// 410 Gone (or any watch ERROR) triggers a clean re-list.
			return rv, true, nil
		case "BOOKMARK":
			var slice K8sEndpointSlice
			if err := json.Unmarshal(ev.Object, &slice); err == nil && slice.Metadata.ResourceVersion != "" {
				rv = slice.Metadata.ResourceVersion
			}
		case "ADDED", "MODIFIED", "DELETED":
			var slice K8sEndpointSlice
			if err := json.Unmarshal(ev.Object, &slice); err != nil {
				return rv, false, fmt.Errorf("endpointslice watch object decode: %w", err)
			}
			if slice.Metadata.ResourceVersion != "" {
				rv = slice.Metadata.ResourceVersion
			}
			inf.ApplySliceEvent(ev.Type, slice)
		}
	}
	if err := scanner.Err(); err != nil {
		return rv, false, err
	}
	return rv, false, nil
}

// ApplySliceEvent applies a single ADDED, MODIFIED, or DELETED EndpointSlice event
// and pushes the recomputed ready endpoint list to the resolver.
func (inf *EndpointSliceInformer) ApplySliceEvent(eventType string, slice K8sEndpointSlice) {
	inf.mu.Lock()
	switch strings.ToUpper(eventType) {
	case "DELETED":
		delete(inf.slices, slice.Metadata.Name)
	default:
		if slice.Metadata.Name != "" {
			inf.slices[slice.Metadata.Name] = slice
		}
	}
	addrs := inf.extractReadyLocked()
	inf.mu.Unlock()

	inf.resolver.UpdateEndpoints(addrs)
}

func (inf *EndpointSliceInformer) extractReadyLocked() []string {
	var out []string
	for _, slice := range inf.slices {
		port := inf.resolveSlicePort(slice)
		for _, ep := range slice.Endpoints {
			if !isEndpointReady(ep.Conditions) {
				continue
			}
			for _, addr := range ep.Addresses {
				addr = strings.TrimSpace(addr)
				if addr == "" {
					continue
				}
				if port != "" {
					if _, _, err := net.SplitHostPort(addr); err != nil {
						addr = net.JoinHostPort(addr, port)
					}
				}
				out = append(out, addr)
			}
		}
	}
	return out
}

func (inf *EndpointSliceInformer) resolveSlicePort(slice K8sEndpointSlice) string {
	if inf.cfg.TargetPortName != "" {
		for _, p := range slice.Ports {
			if p.Name == inf.cfg.TargetPortName && p.Port != nil && *p.Port > 0 {
				return strconv.Itoa(int(*p.Port))
			}
		}
	}
	for _, p := range slice.Ports {
		if p.Port != nil && *p.Port > 0 {
			return strconv.Itoa(int(*p.Port))
		}
	}
	return inf.cfg.DefaultPort
}

func isEndpointReady(cond K8sEndpointConditions) bool {
	if cond.Terminating != nil && *cond.Terminating {
		return false
	}
	if cond.Ready != nil && !*cond.Ready {
		return false
	}
	return true
}
