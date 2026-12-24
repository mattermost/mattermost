// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

package registry

import (
	"fmt"
	"os"
	"path/filepath"
	"sync"
	"sync/atomic"

	"github.com/fsnotify/fsnotify"
	"gopkg.in/yaml.v3"

	"github.com/mattermost/mattermost/server/public/model"
)

const (
	CurrentSchemaVersion = 1

	PlacementInProcess = "inProcess"
	PlacementRemote    = "remote"

	RuntimeRunner = "runner"
	RuntimeNative = "native"

	// RunnerPort is where the runner listens. It is not 8443, because Calls uses that itself.
	RunnerPort = 9443
)

// PluginEntry describes a single plugin's placement, identity, endpoints, and Mode 2/4 policy.
type PluginEntry struct {
	PluginID        string `yaml:"plugin_id" json:"plugin_id"`
	Placement       string `yaml:"placement" json:"placement"`
	Runtime         string `yaml:"runtime,omitempty" json:"runtime,omitempty"`
	ProtocolVersion int    `yaml:"protocol_version,omitempty" json:"protocol_version,omitempty"`
	Namespace       string `yaml:"namespace,omitempty" json:"namespace,omitempty"`
	ServiceName     string `yaml:"service_name,omitempty" json:"service_name,omitempty"`
	Port            int    `yaml:"port,omitempty" json:"port,omitempty"`
	// MaxReplicas is the largest number of pods outside of an update. 0 means that it is not known.
	MaxReplicas         int                     `yaml:"max_replicas,omitempty" json:"max_replicas,omitempty"`
	Endpoints           []string                `yaml:"endpoints,omitempty" json:"endpoints,omitempty"`
	BridgeSchemaVersion string                  `yaml:"bridge_schema_version,omitempty" json:"bridge_schema_version,omitempty"`
	StaticFilters       map[string]StaticFilter `yaml:"static_filters,omitempty" json:"static_filters,omitempty"`
	// ConsentApproved approves the permissions whose hash is PermissionsSHA256, and no others.
	ConsentApproved    bool   `yaml:"consent_approved,omitempty" json:"consent_approved,omitempty"`
	Privileged         bool   `yaml:"privileged,omitempty" json:"privileged,omitempty"`
	PrivilegedApproved bool   `yaml:"privileged_approved,omitempty" json:"privileged_approved,omitempty"`
	ManagedBy          string `yaml:"managed_by,omitempty" json:"managed_by,omitempty"` // "gitops" | "console"
	// DatabaseAccess is empty for no direct database access, or "all_tables".
	DatabaseAccess    string `yaml:"database_access,omitempty" json:"database_access,omitempty"`
	PermissionsSHA256 string `yaml:"permissions_sha256,omitempty" json:"permissions_sha256,omitempty"`

	// Plugin v2 Gateway grant declarations (populated from registry.yaml / MattermostPlugin CR).
	Scopes                   []string `yaml:"scopes,omitempty" json:"scopes,omitempty"`
	AllowedFilestorePrefixes []string `yaml:"allowed_filestore_prefixes,omitempty" json:"allowed_filestore_prefixes,omitempty"`
	QPSLimit                 int      `yaml:"qps_limit,omitempty" json:"qps_limit,omitempty"`
	Hooks                    []string `yaml:"hooks,omitempty" json:"hooks,omitempty"`
	DeclaredCommandTriggers  []string `yaml:"declared_command_triggers,omitempty" json:"declared_command_triggers,omitempty"`
	DeclaredSecretKeys       []string `yaml:"declared_secret_keys,omitempty" json:"declared_secret_keys,omitempty"`
	// HookFailPolicies is permissions.hook_fail_policies of the manifest.
	HookFailPolicies map[string]string `yaml:"hook_fail_policies,omitempty" json:"hook_fail_policies,omitempty"`
	// EgressHosts and CoreMetrics are permissions.egress_hosts and permissions.core_metrics of a v2
	// plugin's manifest.
	EgressHosts []string `yaml:"egress_hosts,omitempty" json:"egress_hosts,omitempty"`
	CoreMetrics bool     `yaml:"core_metrics,omitempty" json:"core_metrics,omitempty"`

	// Derived canonical identity fields populated on load/upsert.
	DNSSlug string `yaml:"-" json:"dns_slug"`
	PGSlug  string `yaml:"-" json:"pg_slug"`
	SAN     string `yaml:"-" json:"san"`
}

// ShouldDispatchHook evaluates any configured StaticFilter for hookName.
// Returns true when no static filter is configured or when the filter matches.
func (e *PluginEntry) ShouldDispatchHook(hookName string, in FilterInput) bool {
	if e == nil {
		return true
	}
	f, ok := e.StaticFilters[hookName]
	return !ok || f.Matches(in)
}

// PluginRegistry is the unified Core lookup interface backed by either the Mattermost
// Operator CR watcher (OperatorRegistry) or a CRD-free Helm ConfigMap (StaticYAMLRegistry).
type PluginRegistry interface {
	Get(pluginID string) (*PluginEntry, bool)
	LookupBySAN(san string) (*PluginEntry, bool)
	List() []*PluginEntry
}

type snapshot struct {
	byID      map[string]*PluginEntry
	bySAN     map[string]*PluginEntry
	byDNSSlug map[string]string
	byPGSlug  map[string]string
}

func buildSnapshot(entries []PluginEntry) (*snapshot, error) {
	s := &snapshot{
		byID:      make(map[string]*PluginEntry, len(entries)),
		bySAN:     make(map[string]*PluginEntry, len(entries)),
		byDNSSlug: make(map[string]string, len(entries)),
		byPGSlug:  make(map[string]string, len(entries)),
	}
	for i := range entries {
		e := entries[i]
		if e.PluginID == "" {
			return nil, fmt.Errorf("registry entry at index %d has empty plugin_id", i)
		}
		if e.Placement == "" {
			e.Placement = PlacementInProcess
		}
		if e.Placement != PlacementInProcess && e.Placement != PlacementRemote {
			return nil, fmt.Errorf("plugin %q has invalid placement %q", e.PluginID, e.Placement)
		}
		if err := checkRuntime(&e); err != nil {
			return nil, err
		}
		if err := checkDatabaseAccess(&e); err != nil {
			return nil, err
		}
		if err := model.ValidateEgressHosts(e.EgressHosts); err != nil {
			return nil, fmt.Errorf("plugin %q: %w", e.PluginID, err)
		}
		if e.ProtocolVersion == 0 {
			if e.Runtime == RuntimeNative {
				e.ProtocolVersion = 2
			} else {
				e.ProtocolVersion = 1
			}
		}
		if e.Port == 0 && e.Placement == PlacementRemote {
			e.Port = 8443
			if e.IsRunner() {
				e.Port = RunnerPort
			}
		}
		e.DNSSlug = DNSSlug(e.PluginID)
		e.PGSlug = PGSlug(e.PluginID)
		if prev, dup := s.byDNSSlug[e.DNSSlug]; dup && prev != e.PluginID {
			return nil, fmt.Errorf("DNS slug collision %q between %q and %q", e.DNSSlug, prev, e.PluginID)
		}
		if prev, dup := s.byPGSlug[e.PGSlug]; dup && prev != e.PluginID {
			return nil, fmt.Errorf("Postgres slug collision %q between %q and %q", e.PGSlug, prev, e.PluginID)
		}
		s.byDNSSlug[e.DNSSlug] = e.PluginID
		s.byPGSlug[e.PGSlug] = e.PluginID

		if e.Namespace != "" {
			e.SAN = SANForPlugin(e.PluginID, e.Namespace)
			s.bySAN[e.SAN] = &e
		}
		s.byID[e.PluginID] = &e
	}
	return s, nil
}

// checkRuntime makes sure that the runtime alone says how a remote plugin runs. A plugin-runner
// (Mode 2) plugin has the whole v1 API and needs a Privileged approval, so a missing runtime must
// not pass as something less.
func checkRuntime(e *PluginEntry) error {
	switch e.Runtime {
	case RuntimeRunner:
		if e.ProtocolVersion >= 2 {
			return fmt.Errorf("plugin %q has runtime %q but protocol_version %d", e.PluginID, e.Runtime, e.ProtocolVersion)
		}
	case RuntimeNative:
		if e.ProtocolVersion == 1 {
			return fmt.Errorf("plugin %q has runtime %q but protocol_version 1", e.PluginID, e.Runtime)
		}
	case "":
		if e.Placement == PlacementRemote {
			return fmt.Errorf("remote plugin %q must set runtime to %q or %q", e.PluginID, RuntimeRunner, RuntimeNative)
		}
	default:
		return fmt.Errorf("plugin %q has invalid runtime %q", e.PluginID, e.Runtime)
	}
	return nil
}

func checkDatabaseAccess(e *PluginEntry) error {
	switch e.DatabaseAccess {
	case "", "all_tables":
		return nil
	case "own_tables":
		return fmt.Errorf("plugin %q: database_access %q is not supported yet", e.PluginID, e.DatabaseAccess)
	default:
		return fmt.Errorf("plugin %q: invalid database_access %q", e.PluginID, e.DatabaseAccess)
	}
}

// IsRunner reports whether the plugin is a v1 plugin in a plugin-runner pod (Mode 2), which is the
// only kind that may use the legacy v1 API bridge.
func (e *PluginEntry) IsRunner() bool {
	return e.Placement == PlacementRemote && e.Runtime == RuntimeRunner
}

type staticYAMLFile struct {
	SchemaVersion int           `yaml:"schema_version,omitempty" json:"schema_version,omitempty"`
	Plugins       []PluginEntry `yaml:"plugins" json:"plugins"`
}

// snapshotView serves PluginRegistry lookups from an atomically swapped snapshot.
type snapshotView struct {
	snap atomic.Pointer[snapshot]
}

func (v *snapshotView) Get(pluginID string) (*PluginEntry, bool) {
	e, ok := v.snap.Load().byID[pluginID]
	return e, ok
}

func (v *snapshotView) LookupBySAN(san string) (*PluginEntry, bool) {
	e, ok := v.snap.Load().bySAN[san]
	return e, ok
}

func (v *snapshotView) List() []*PluginEntry {
	s := v.snap.Load()
	out := make([]*PluginEntry, 0, len(s.byID))
	for _, e := range s.byID {
		out = append(out, e)
	}
	return out
}

// StaticYAMLRegistry backs PluginRegistry with a CRD-free Helm-rendered registry.yaml
// ConfigMap file and watches its parent directory via fsnotify for atomic K8s ConfigMap swaps.
type StaticYAMLRegistry struct {
	snapshotView
	path    string
	watcher *fsnotify.Watcher
	stopCh  chan struct{}
	doneCh  chan struct{}
	once    sync.Once
}

// NewStaticYAMLRegistry loads path immediately and starts watching its directory for live updates.
func NewStaticYAMLRegistry(path string) (*StaticYAMLRegistry, error) {
	r := &StaticYAMLRegistry{
		path:   path,
		stopCh: make(chan struct{}),
		doneCh: make(chan struct{}),
	}
	if err := r.Reload(); err != nil {
		return nil, err
	}

	w, err := fsnotify.NewWatcher()
	if err != nil {
		return nil, fmt.Errorf("create fsnotify watcher: %w", err)
	}
	if err := w.Add(filepath.Dir(path)); err != nil {
		_ = w.Close()
		return nil, fmt.Errorf("watch registry dir: %w", err)
	}
	r.watcher = w
	go r.watchLoop()
	return r, nil
}

func (r *StaticYAMLRegistry) Reload() error {
	data, err := os.ReadFile(r.path)
	if err != nil {
		return fmt.Errorf("read registry yaml %q: %w", r.path, err)
	}
	var doc staticYAMLFile
	if err = yaml.Unmarshal(data, &doc); err != nil {
		return fmt.Errorf("parse registry yaml %q: %w", r.path, err)
	}
	if doc.SchemaVersion != 0 && doc.SchemaVersion != CurrentSchemaVersion {
		return fmt.Errorf("unsupported registry schema_version %d (supported: %d)", doc.SchemaVersion, CurrentSchemaVersion)
	}
	snap, err := buildSnapshot(doc.Plugins)
	if err != nil {
		return err
	}
	r.snap.Store(snap)
	return nil
}

func (r *StaticYAMLRegistry) watchLoop() {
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

func (r *StaticYAMLRegistry) Close() error {
	var err error
	r.once.Do(func() {
		close(r.stopCh)
		err = r.watcher.Close()
		<-r.doneCh
	})
	return err
}

// OperatorRegistry backs PluginRegistry with live MattermostPlugin CR updates pushed
// by the Operator CR watcher / reconciler.
type OperatorRegistry struct {
	snapshotView
	mu      sync.Mutex
	entries map[string]PluginEntry
}

func NewOperatorRegistry() *OperatorRegistry {
	r := &OperatorRegistry{
		entries: make(map[string]PluginEntry),
	}
	r.snap.Store(&snapshot{})
	return r
}

// OperatorRegistry errors for privileged CR approval and GitOps precedence.
var (
	ErrPrivilegedNotApproved = fmt.Errorf("registry: privileged plugin refused: MattermostPlugin CR must set privilegedApproved: true")
	ErrGitOpsPrecedence      = fmt.Errorf("registry: GitOps-managed MattermostPlugin CR takes precedence over Console mutations")
)

// Upsert applies a MattermostPlugin CR entry atomically, rejecting slug collisions,
// refusing privileged plugins without privilegedApproved: true, and preserving GitOps precedence.
func (r *OperatorRegistry) Upsert(entry PluginEntry) error {
	if entry.Privileged && !entry.PrivilegedApproved {
		return ErrPrivilegedNotApproved
	}

	r.mu.Lock()
	defer r.mu.Unlock()

	prev, existed := r.entries[entry.PluginID]
	if existed && prev.ManagedBy == "gitops" && entry.ManagedBy == "console" {
		return ErrGitOpsPrecedence
	}
	r.entries[entry.PluginID] = entry
	if err := r.rebuildLocked(); err != nil {
		if existed {
			r.entries[entry.PluginID] = prev
		} else {
			delete(r.entries, entry.PluginID)
		}
		return err
	}
	return nil
}

// UpsertFromConsoleInstall applies a Console-driven plugin install to OperatorRegistry.
// For privileged plugins, it sets privilegedApproved: true ONLY after the admin has
// explicitly acknowledged the privileged warning and passed the Privileged tier consent gate.
// GitOps-managed CRs always take precedence over Console mutations.
func (r *OperatorRegistry) UpsertFromConsoleInstall(entry PluginEntry, consentAllowed, privilegedAcknowledged bool) error {
	entry.ManagedBy = "console"
	if entry.Privileged {
		if !consentAllowed || !privilegedAcknowledged {
			return ErrPrivilegedNotApproved
		}
		entry.PrivilegedApproved = true
		entry.ConsentApproved = true
	}
	return r.Upsert(entry)
}

// Delete removes a plugin entry when its MattermostPlugin CR is deleted.
func (r *OperatorRegistry) Delete(pluginID string) {
	r.mu.Lock()
	defer r.mu.Unlock()
	delete(r.entries, pluginID)
	_ = r.rebuildLocked()
}

func (r *OperatorRegistry) rebuildLocked() error {
	list := make([]PluginEntry, 0, len(r.entries))
	for _, e := range r.entries {
		list = append(list, e)
	}
	snap, err := buildSnapshot(list)
	if err != nil {
		return err
	}
	r.snap.Store(snap)
	return nil
}
