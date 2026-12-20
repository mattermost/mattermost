// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

package transport

import (
	"context"
	"errors"
	"net"
	"sort"
	"sync"
	"sync/atomic"
	"time"
)

// ResolutionMode selects how Core discovers remote plugin pod endpoints (P3).
type ResolutionMode string

const (
	ModeEndpointSlice ResolutionMode = "endpointslice"
	ModeDNS           ResolutionMode = "dns"
)

// ErrNoEndpoints is returned when no ready pod endpoints have ever been discovered.
var ErrNoEndpoints = errors.New("pluginv2/transport: no ready endpoints available")

// LookupFunc resolves a headless Service host into pod IP/host:port endpoints.
type LookupFunc func(ctx context.Context, host string) ([]string, error)

// EndpointResolver maintains the active pod endpoint list for a Mode 2 plugin.
//   - EndpointSlice mode: applies updates pushed from a K8s EndpointSlice informer,
//     enforcing the non-empty endpoint guard so a transient empty slice never drops
//     all active connections.
//   - DNS mode (zero-RBAC fallback): refreshes on RefreshInterval (default 30s) AND
//     triggers an immediate debounced ResolveNow() when a transport UNAVAILABLE error occurs.
type EndpointResolver struct {
	mode            ResolutionMode
	host            string
	port            string
	lookup          LookupFunc
	refreshInterval time.Duration
	debounce        time.Duration

	mu              sync.RWMutex
	endpoints       []string
	lastResolve     time.Time
	emptyGuardDrops atomic.Int64
	resolveCount    atomic.Int64
	rr              atomic.Uint64

	resolveCh chan struct{}
	stopCh    chan struct{}
	doneCh    chan struct{}
	closeOnce sync.Once
}

type ResolverConfig struct {
	Mode            ResolutionMode
	Host            string
	Port            string
	Lookup          LookupFunc
	RefreshInterval time.Duration
	Debounce        time.Duration
}

func NewEndpointResolver(cfg ResolverConfig) *EndpointResolver {
	if cfg.Mode == "" {
		cfg.Mode = ModeEndpointSlice
	}
	if cfg.RefreshInterval <= 0 {
		cfg.RefreshInterval = 30 * time.Second
	}
	if cfg.Debounce <= 0 {
		cfg.Debounce = 25 * time.Millisecond
	}
	if cfg.Lookup == nil {
		cfg.Lookup = net.DefaultResolver.LookupHost
	}

	r := &EndpointResolver{
		mode:            cfg.Mode,
		host:            cfg.Host,
		port:            cfg.Port,
		lookup:          cfg.Lookup,
		refreshInterval: cfg.RefreshInterval,
		debounce:        cfg.Debounce,
		resolveCh:       make(chan struct{}, 1),
		stopCh:          make(chan struct{}),
		doneCh:          make(chan struct{}),
	}

	if r.mode == ModeDNS {
		_ = r.resolveDNSNow(context.Background())
		go r.dnsLoop()
	} else {
		close(r.doneCh)
	}
	return r
}

// UpdateEndpoints applies a new set of ready pod addresses in EndpointSlice mode.
// Non-empty endpoint guard: an empty slice is ignored when previous endpoints exist.
func (r *EndpointResolver) UpdateEndpoints(addrs []string) bool {
	cleaned := normalizeAddrs(addrs, r.port)
	r.mu.Lock()
	defer r.mu.Unlock()

	if len(cleaned) == 0 && len(r.endpoints) > 0 {
		r.emptyGuardDrops.Add(1)
		return false
	}
	r.endpoints = cleaned
	return true
}

// EmptyGuardDrops returns how many empty endpoint updates were safely ignored.
func (r *EndpointResolver) EmptyGuardDrops() int64 {
	return r.emptyGuardDrops.Load()
}

// ResolveCount returns the total number of DNS resolutions executed.
func (r *EndpointResolver) ResolveCount() int64 {
	return r.resolveCount.Load()
}

// ResolveNow schedules an immediate (debounced) DNS re-resolution on UNAVAILABLE.
func (r *EndpointResolver) ResolveNow() {
	if r.mode != ModeDNS {
		return
	}
	select {
	case r.resolveCh <- struct{}{}:
	default:
	}
}

// ResolveNowSync forces an immediate synchronous DNS resolution (used on transport failover).
func (r *EndpointResolver) ResolveNowSync(ctx context.Context) error {
	if r.mode != ModeDNS {
		return nil
	}
	return r.resolveDNSNow(ctx)
}

func (r *EndpointResolver) dnsLoop() {
	defer close(r.doneCh)
	ticker := time.NewTicker(r.refreshInterval)
	defer ticker.Stop()

	for {
		select {
		case <-r.stopCh:
			return
		case <-ticker.C:
			_ = r.resolveDNSNow(context.Background())
		case <-r.resolveCh:
			r.mu.RLock()
			since := time.Since(r.lastResolve)
			r.mu.RUnlock()
			if since < r.debounce {
				timer := time.NewTimer(r.debounce - since)
				select {
				case <-r.stopCh:
					timer.Stop()
					return
				case <-timer.C:
				}
			}
			_ = r.resolveDNSNow(context.Background())
		}
	}
}

func (r *EndpointResolver) resolveDNSNow(ctx context.Context) error {
	resolveCtx, cancel := context.WithTimeout(ctx, 2*time.Second)
	defer cancel()

	addrs, err := r.lookup(resolveCtx, r.host)
	r.resolveCount.Add(1)
	if err != nil {
		return err
	}
	cleaned := normalizeAddrs(addrs, r.port)
	r.mu.Lock()
	defer r.mu.Unlock()
	r.lastResolve = time.Now()
	if len(cleaned) == 0 && len(r.endpoints) > 0 {
		r.emptyGuardDrops.Add(1)
		return nil
	}
	r.endpoints = cleaned
	return nil
}

// Endpoints returns a copy of the currently active endpoints.
func (r *EndpointResolver) Endpoints() []string {
	r.mu.RLock()
	defer r.mu.RUnlock()
	out := make([]string, len(r.endpoints))
	copy(out, r.endpoints)
	return out
}

// NextEndpoints returns endpoints rotated by round-robin so callers can attempt the
// primary target first and fail over across remaining replicas on transport error.
func (r *EndpointResolver) NextEndpoints() ([]string, error) {
	eps := r.Endpoints()
	if len(eps) == 0 {
		return nil, ErrNoEndpoints
	}
	idx := int(r.rr.Add(1)-1) % len(eps)
	rotated := make([]string, len(eps))
	for i := range eps {
		rotated[i] = eps[(idx+i)%len(eps)]
	}
	return rotated, nil
}

func (r *EndpointResolver) Close() {
	r.closeOnce.Do(func() {
		close(r.stopCh)
		<-r.doneCh
	})
}

func normalizeAddrs(addrs []string, defaultPort string) []string {
	seen := make(map[string]struct{}, len(addrs))
	out := make([]string, 0, len(addrs))
	for _, a := range addrs {
		if a == "" {
			continue
		}
		if _, _, err := net.SplitHostPort(a); err != nil && defaultPort != "" {
			a = net.JoinHostPort(a, defaultPort)
		}
		if _, dup := seen[a]; dup {
			continue
		}
		seen[a] = struct{}{}
		out = append(out, a)
	}
	sort.Strings(out)
	return out
}
