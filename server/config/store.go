// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

package config

import (
	"encoding/json"
	"maps"
	"reflect"
	"sync"
	"time"

	"github.com/pkg/errors"

	"github.com/mattermost/mattermost/server/public/model"
	"github.com/mattermost/mattermost/server/public/shared/i18n"
	"github.com/mattermost/mattermost/server/public/utils"
)

var (
	// ErrReadOnlyStore is returned when an attempt to modify a read-only
	// configuration store is made.
	ErrReadOnlyStore = errors.New("configuration store is read-only")

	// ErrHistoryNotSupported is returned when the configuration history is requested
	// from a backing store that does not keep one.
	ErrHistoryNotSupported = errors.New("configuration history is only kept for configurations stored in the database")

	// ErrHistoricalConfigNotFound is returned when no saved configuration has the requested id.
	ErrHistoricalConfigNotFound = errors.New("saved configuration not found")
)

// Store is the higher level object that handles storing and retrieval of config data.
// To do so it relies on a variety of backing stores (e.g. file, database, memory).
type Store struct {
	emitter
	backingStore BackingStore

	configLock           sync.RWMutex
	config               *model.Config
	configNoEnv          *model.Config
	configCustomDefaults *model.Config
	overlay              Overlay
	overlayWriter        OverlayWriter

	readOnly   bool
	readOnlyFF bool
}

// BackingStore defines the behaviour exposed by the underlying store
// implementation (e.g. file, database).
type BackingStore interface {
	// Set replaces the current configuration in its entirety and updates the backing store.
	Set(*model.Config) error

	// Load retrieves the configuration stored. If there is no configuration stored
	// the io.ReadCloser will be nil
	Load() ([]byte, error)

	// GetFile fetches the contents of a previously persisted configuration file.
	// If no such file exists, an empty byte array will be returned without error.
	GetFile(name string) ([]byte, error)

	// SetFile sets or replaces the contents of a configuration file.
	SetFile(name string, data []byte) error

	// HasFile returns true if the given file was previously persisted.
	HasFile(name string) (bool, error)

	// RemoveFile removes a previously persisted configuration file.
	RemoveFile(name string) error

	// String describes the backing store for the config.
	String() string

	// Close cleans up resources associated with the store.
	Close() error
}

// NewStoreFromBacking creates and returns a new config store given a backing store.
func NewStoreFromBacking(backingStore BackingStore, customDefaults *model.Config, readOnly bool) (*Store, error) {
	store := &Store{
		backingStore:         backingStore,
		configCustomDefaults: customDefaults,
		readOnly:             readOnly,
		readOnlyFF:           true,
	}

	if err := store.Load(); err != nil {
		return nil, errors.Wrap(err, "unable to load on store creation")
	}

	return store, nil
}

// NewStoreFromDSN creates and returns a new config store backed by either a database or file store
// depending on the value of the given data source name string.
func NewStoreFromDSN(dsn string, readOnly bool, customDefaults *model.Config, createFileIfNotExist bool) (*Store, error) {
	var err error
	var backingStore BackingStore
	if IsDatabaseDSN(dsn) {
		backingStore, err = NewDatabaseStore(dsn)
	} else {
		backingStore, err = NewFileStore(dsn, createFileIfNotExist)
	}
	if err != nil {
		return nil, err
	}

	store, err := NewStoreFromBacking(backingStore, customDefaults, readOnly)
	if err != nil {
		backingStore.Close()
		return nil, errors.Wrap(err, "failed to create store")
	}

	return store, nil
}

// TestCustomDefaults points SMTP at the Inbucket test mail server and disables
// shutdown delays so test servers tear down immediately.
func TestCustomDefaults() *model.Config {
	return &model.Config{
		EmailSettings: model.EmailSettings{
			SMTPServer: new("localhost"),
			SMTPPort:   new("10025"),
		},
		ServiceSettings: model.ServiceSettings{
			ShutdownDelaySeconds:   new(0),
			WebSocketDrainSeconds:  new(0),
			ShutdownTimeoutSeconds: new(1),
		},
	}
}

// NewTestMemoryStore returns a new config store backed by a memory store
// to be used for testing purposes.
func NewTestMemoryStore() *Store {
	// Custom defaults only fill unset settings, so apply them before SetDefaults.
	initialConfig := TestCustomDefaults()
	initialConfig.SetDefaults()
	memoryStore, err := NewMemoryStoreWithOptions(&MemoryStoreOptions{InitialConfig: initialConfig})
	if err != nil {
		panic("failed to initialize memory store: " + err.Error())
	}

	configStore, err := NewStoreFromBacking(memoryStore, nil, false)
	if err != nil {
		panic("failed to initialize config store: " + err.Error())
	}

	return configStore
}

// Get fetches the current, cached configuration.
func (s *Store) Get() *model.Config {
	s.configLock.RLock()
	defer s.configLock.RUnlock()
	return s.config
}

// GetNoEnv fetches the current cached configuration without environment variable overrides.
func (s *Store) GetNoEnv() *model.Config {
	s.configLock.RLock()
	defer s.configLock.RUnlock()
	return s.configNoEnv
}

// GetEnvironmentOverrides fetches the configuration fields overridden by environment variables.
func (s *Store) GetEnvironmentOverrides() map[string]any {
	return generateEnvironmentMap(GetEnvironment(), nil)
}

// GetEnvironmentOverridesWithFilter fetches the configuration fields overridden by environment variables.
// If filter is not nil and returns false for a struct field, that field will be omitted.
func (s *Store) GetEnvironmentOverridesWithFilter(filter func(reflect.StructField) bool) map[string]any {
	return generateEnvironmentMap(GetEnvironment(), filter)
}

// RemoveEnvironmentOverrides returns a new config without the environment
// overrides or the overlay, as it would be stored.
func (s *Store) RemoveEnvironmentOverrides(cfg *model.Config) *model.Config {
	s.configLock.RLock()
	defer s.configLock.RUnlock()
	noEnv := removeEnvOverrides(cfg, s.configNoEnv, s.GetEnvironmentOverrides())
	stored, err := removeOverlay(noEnv, s.configNoEnv, s.overlay)
	if err != nil {
		return noEnv
	}
	return stored
}

// SetReadOnlyFF sets whether feature flags should be written out to
// config or treated as read-only.
func (s *Store) SetReadOnlyFF(readOnly bool) {
	s.configLock.Lock()
	defer s.configLock.Unlock()
	s.readOnlyFF = readOnly
}

// Set replaces the current configuration in its entirety and updates the backing store.
// It returns both old and new versions of the config. A change to an overlaid
// setting is saved by the overlay writer instead, and the backing store keeps
// its value; when nothing else changed, nothing is persisted, so a read-only
// backing store allows it.
func (s *Store) Set(newCfg *model.Config) (*model.Config, *model.Config, error) {
	s.configLock.Lock()
	defer s.configLock.Unlock()

	if s.readOnly {
		return nil, nil, ErrReadOnlyStore
	}

	newCfg = newCfg.Clone()
	oldCfg := s.config.Clone()
	oldCfgNoEnv := s.configNoEnv

	// Setting defaults allows us to accept partial config objects.
	newCfg.SetDefaults()

	// Sometimes the config is received with "fake" data in sensitive fields. Apply the real
	// data from the existing config as necessary.
	Desanitize(oldCfg, newCfg)

	overlayChanges, err := s.overlayChanges(newCfg)
	if err != nil {
		return nil, nil, err
	}
	overlay := s.overlay
	if len(overlayChanges) > 0 {
		if s.overlayWriter == nil {
			return nil, nil, errors.New("overlaid settings cannot be changed without an overlay writer")
		}
		overlay = maps.Clone(s.overlay)
		maps.Copy(overlay, overlayChanges)
	}

	// The overlay and then environment overrides are applied back since the
	// input config may or may not have them applied.
	newCfg, err = applyOverlay(newCfg, overlay)
	if err != nil {
		return nil, nil, errors.Wrap(err, "failed to apply the config overlay")
	}
	newCfg = applyEnvironmentMap(newCfg, GetEnvironment())
	fixConfig(newCfg)

	if err := newCfg.IsValid(); err != nil {
		return nil, nil, errors.Wrap(err, "new configuration is invalid")
	}

	// We attempt to remove any environment override that may be present in the input config.
	newCfgNoEnv := removeEnvOverrides(newCfg, oldCfgNoEnv, s.GetEnvironmentOverrides())
	// The stored config keeps its own values for the overlaid settings.
	newCfgNoEnv, err = removeOverlay(newCfgNoEnv, oldCfgNoEnv, overlay)
	if err != nil {
		return nil, nil, errors.Wrap(err, "failed to remove the config overlay")
	}

	// Don't store feature flags unless we are on MM cloud
	// MM cloud uses config in the DB as a cache of the feature flag
	// settings in case the management system is down when a pod starts.

	// Backing up feature flags section in case we need to restore them later on.
	oldCfgFF := oldCfg.FeatureFlags
	oldCfgNoEnvFF := oldCfgNoEnv.FeatureFlags
	storedBefore := oldCfgNoEnv
	// Clearing FF sections to avoid both comparing and persisting them.
	if s.readOnlyFF {
		oldCfg.FeatureFlags = nil
		newCfg.FeatureFlags = nil
		newCfgNoEnv.FeatureFlags = nil
		storedBefore = oldCfgNoEnv.Clone()
		storedBefore.FeatureFlags = nil
	}

	persist := true
	if len(overlayChanges) > 0 {
		if persist, err = equal(storedBefore, newCfgNoEnv); err != nil {
			return nil, nil, errors.Wrap(err, "failed to compare configs")
		}
	}
	if persist {
		if err = s.backingStore.Set(newCfgNoEnv); err != nil {
			return nil, nil, errors.Wrap(err, "failed to persist")
		}
	}
	overlayWriter := s.overlayWriter
	if len(overlayChanges) > 0 {
		if err = overlayWriter.WriteOverlay(overlayChanges); err != nil {
			if persist {
				if restoreErr := s.backingStore.Set(storedBefore); restoreErr != nil {
					err = errors.Wrapf(err, "the rest of the config was saved and could not be restored: %v", restoreErr)
				}
			}
			return nil, nil, errors.Wrap(err, "failed to save the overlaid settings")
		}
		s.overlay = overlay
	}

	hasChanged, err := equal(oldCfg, newCfg)
	if err != nil {
		return nil, nil, errors.Wrap(err, "failed to compare configs")
	}

	// We restore the previously cleared feature flags sections back.
	if s.readOnlyFF {
		oldCfg.FeatureFlags = oldCfgFF
		newCfg.FeatureFlags = oldCfgFF
		newCfgNoEnv.FeatureFlags = oldCfgNoEnvFF
	}

	s.configNoEnv = newCfgNoEnv
	s.config = newCfg

	newCfgCopy := newCfg.Clone()

	if hasChanged || len(overlayChanges) > 0 {
		s.configLock.Unlock()
		if hasChanged {
			s.invokeConfigListeners(oldCfg, newCfgCopy.Clone())
		}
		if len(overlayChanges) > 0 {
			overlayWriter.OverlayWritten(overlayChanges)
		}
		s.configLock.Lock()
	}

	return oldCfg, newCfgCopy, nil
}

// overlayChanges returns the overlaid settings newCfg changes, leaving out
// those set by environment variables.
func (s *Store) overlayChanges(newCfg *model.Config) (Overlay, error) {
	if len(s.overlay) == 0 {
		return nil, nil
	}
	envOverrides := s.GetEnvironmentOverrides()
	probe := newCfg.Clone()
	changes := Overlay{}
	for key, value := range s.overlay {
		if IsEnvOverridden(envOverrides, key) {
			continue
		}
		field, err := overlaySetting(probe, key)
		if err != nil {
			return nil, err
		}
		if newValue := field.Interface(); !reflect.DeepEqual(newValue, value) {
			changes[key] = newValue
		}
	}
	return changes, nil
}

// SetOverlayWriter sets what saves changes to overlaid settings made through
// Set. Without one, Set refuses such changes.
func (s *Store) SetOverlayWriter(writer OverlayWriter) {
	s.configLock.Lock()
	defer s.configLock.Unlock()
	s.overlayWriter = writer
}

// ApplyOverlay returns a copy of cfg with the current overlay laid over it. A
// config from another node carries that node's stored values for the overlaid
// settings; laying the overlay over it before Set keeps them from reading as
// changes.
func (s *Store) ApplyOverlay(cfg *model.Config) *model.Config {
	s.configLock.RLock()
	defer s.configLock.RUnlock()
	applied, err := applyOverlay(cfg, s.overlay)
	if err != nil {
		return cfg.Clone()
	}
	return applied
}

// WriteOverlayToBackingStore writes the given overlaid settings' current
// values into the backing store, which otherwise always keeps its own. The
// effective config does not change.
func (s *Store) WriteOverlayToBackingStore(keys []string) error {
	s.configLock.Lock()
	defer s.configLock.Unlock()

	if s.readOnly {
		return ErrReadOnlyStore
	}
	values := Overlay{}
	for _, key := range keys {
		value, ok := s.overlay[key]
		if !ok {
			return errors.Errorf("setting %q is not overlaid", key)
		}
		values[key] = value
	}

	newCfgNoEnv, err := applyOverlay(s.configNoEnv, values)
	if err != nil {
		return errors.Wrap(err, "failed to apply the overlaid settings")
	}
	if appErr := newCfgNoEnv.IsValid(); appErr != nil {
		appErr.Translate(i18n.GetUserTranslations("en"))
		return errors.Wrap(appErr, "the overlaid settings make the stored config invalid")
	}
	persisted := newCfgNoEnv
	if s.readOnlyFF {
		persisted = newCfgNoEnv.Clone()
		persisted.FeatureFlags = nil
	}
	if err := s.backingStore.Set(persisted); err != nil {
		return errors.Wrap(err, "failed to persist")
	}
	s.configNoEnv = newCfgNoEnv
	return nil
}

// SetOverlay lays overlay over the stored config, under environment
// variables, in place of any earlier overlay. A nil overlay leaves the stored
// config in effect. Nothing is written to the backing store. Listeners are
// called when the effective config changes.
func (s *Store) SetOverlay(overlay Overlay) error {
	s.configLock.Lock()
	defer s.configLock.Unlock()

	oldCfg := s.config.Clone()
	newCfg, err := applyOverlay(s.configNoEnv, overlay)
	if err != nil {
		return errors.Wrap(err, "failed to apply the config overlay")
	}
	newCfg = applyEnvironmentMap(newCfg, GetEnvironment())
	fixConfig(newCfg)
	// The overlay never holds feature flags, and the effective flags may come
	// from outside the stored config.
	newCfg.FeatureFlags = oldCfg.FeatureFlags
	if appErr := newCfg.IsValid(); appErr != nil {
		appErr.Translate(i18n.GetUserTranslations("en"))
		return errors.Wrap(appErr, "the config overlay makes the config invalid")
	}

	hasChanged, err := equal(oldCfg, newCfg)
	if err != nil {
		return errors.Wrap(err, "failed to compare configs")
	}

	s.overlay = overlay
	s.config = newCfg

	if hasChanged {
		newCfgCopy := newCfg.Clone()
		s.configLock.Unlock()
		s.invokeConfigListeners(oldCfg, newCfgCopy)
		s.configLock.Lock()
	}
	return nil
}

// Load updates the current configuration from the backing store, possibly initializing.
func (s *Store) Load() error {
	s.configLock.Lock()
	defer s.configLock.Unlock()

	oldCfg := &model.Config{}
	if s.config != nil {
		oldCfg = s.config.Clone()
	}

	configBytes, err := s.backingStore.Load()
	if err != nil {
		return err
	}

	loadedCfg := &model.Config{}
	if len(configBytes) != 0 {
		if err = json.Unmarshal(configBytes, &loadedCfg); err != nil {
			return utils.HumanizeJSONError(err, configBytes)
		}
	}

	// If we have custom defaults set, the initial config is merged on
	// top of them and we delete them not to be used again in the
	// configuration reloads
	if s.configCustomDefaults != nil {
		var mErr error
		loadedCfg, mErr = Merge(s.configCustomDefaults, loadedCfg, nil)
		if mErr != nil {
			return errors.Wrap(mErr, "failed to merge custom config defaults")
		}
		s.configCustomDefaults = nil
	}

	// We set the SiteURL to empty (if nil) so that the following call to
	// SetDefaults() will generate missing data. This avoids an additional write
	// to the backing store.
	if loadedCfg.ServiceSettings.SiteURL == nil {
		loadedCfg.ServiceSettings.SiteURL = new("")
	}

	// Setting defaults allows us to accept partial config objects.
	loadedCfg.SetDefaults()

	// No need to clone here since the below call to applyEnvironmentMap
	// already does that internally.
	loadedCfgNoEnv := loadedCfg
	fixConfig(loadedCfgNoEnv)

	loadedCfg, err = applyOverlay(loadedCfg, s.overlay)
	if err != nil {
		return errors.Wrap(err, "failed to apply the config overlay")
	}
	loadedCfg = applyEnvironmentMap(loadedCfg, GetEnvironment())
	fixConfig(loadedCfg)
	if appErr := loadedCfg.IsValid(); appErr != nil {
		// Translating the error before displaying it in the console.
		// Defaulting to english for server side language.
		appErr.Translate(i18n.GetUserTranslations("en"))
		return errors.Wrap(appErr, "invalid config")
	}

	// Backing up feature flags section in case we need to restore them later on.
	oldCfgFF := oldCfg.FeatureFlags
	loadedCfgFF := loadedCfg.FeatureFlags
	loadedCfgNoEnvFF := loadedCfgNoEnv.FeatureFlags
	// Clearing FF sections to avoid both comparing and persisting them.
	if s.readOnlyFF {
		oldCfg.FeatureFlags = nil
		loadedCfg.FeatureFlags = nil
		loadedCfgNoEnv.FeatureFlags = nil
	}

	// Check for changes that may have happened on load to the backing store.
	hasChanged, err := equal(oldCfg, loadedCfg)
	if err != nil {
		return errors.Wrap(err, "failed to compare configs")
	}

	// We write back to the backing store only if the store is not read-only
	// and the config has either changed or is missing.
	if !s.readOnly && (hasChanged || len(configBytes) == 0) {
		err := s.backingStore.Set(loadedCfgNoEnv)
		if err != nil && !errors.Is(err, ErrReadOnlyConfiguration) {
			return errors.Wrap(err, "failed to persist")
		}
	}

	// We restore the previously cleared feature flags sections back.
	if s.readOnlyFF {
		oldCfg.FeatureFlags = oldCfgFF
		loadedCfg.FeatureFlags = loadedCfgFF
		loadedCfgNoEnv.FeatureFlags = loadedCfgNoEnvFF
	}

	s.config = loadedCfg
	s.configNoEnv = loadedCfgNoEnv

	loadedCfgCopy := loadedCfg.Clone()

	if hasChanged {
		s.configLock.Unlock()
		s.invokeConfigListeners(oldCfg, loadedCfgCopy)
		s.configLock.Lock()
	}

	return nil
}

// GetFile fetches the contents of a previously persisted configuration file.
// If no such file exists, an empty byte array will be returned without error.
func (s *Store) GetFile(name string) ([]byte, error) {
	s.configLock.RLock()
	defer s.configLock.RUnlock()
	return s.backingStore.GetFile(name)
}

// SetFile sets or replaces the contents of a configuration file.
func (s *Store) SetFile(name string, data []byte) error {
	s.configLock.Lock()
	defer s.configLock.Unlock()
	if s.readOnly {
		return ErrReadOnlyStore
	}
	return s.backingStore.SetFile(name, data)
}

// HasFile returns true if the given file was previously persisted.
func (s *Store) HasFile(name string) (bool, error) {
	s.configLock.RLock()
	defer s.configLock.RUnlock()
	return s.backingStore.HasFile(name)
}

// RemoveFile removes a previously persisted configuration file.
func (s *Store) RemoveFile(name string) error {
	s.configLock.Lock()
	defer s.configLock.Unlock()
	if s.readOnly {
		return ErrReadOnlyStore
	}
	return s.backingStore.RemoveFile(name)
}

// String describes the backing store for the config.
func (s *Store) String() string {
	return s.backingStore.String()
}

// Close cleans up resources associated with the store.
func (s *Store) Close() error {
	s.configLock.Lock()
	defer s.configLock.Unlock()
	return s.backingStore.Close()
}

// IsReadOnly returns whether or not the store is read-only.
func (s *Store) IsReadOnly() bool {
	s.configLock.RLock()
	defer s.configLock.RUnlock()
	return s.readOnly
}

// Cleanup removes outdated configurations from the database.
// this is a no-op function for FileStore type backing store.
func (s *Store) CleanUp() error {
	switch bs := s.backingStore.(type) {
	case *DatabaseStore:
		dur := time.Duration(*s.config.JobSettings.CleanupConfigThresholdDays) * time.Hour * 24
		expiry := model.GetMillisForTime(time.Now().Add(-dur))
		return bs.cleanUp(expiry)
	default:
		return nil
	}
}

// HistoryEntry is a configuration saved by a DatabaseStore, as GetHistory lists it.
type HistoryEntry struct {
	*model.ConfigHistoryEntry
	// Config is the saved configuration, loaded as GetHistoricalConfig loads it. It is nil when
	// the configuration can't be loaded, with the reason in LoadErr.
	Config  *model.Config
	LoadErr error
}

// GetHistory returns the saved configurations, newest first, skipping the first offset. One that
// can't be loaded is still listed, marked unreadable, so that it doesn't hide the others.
// Only a DatabaseStore backing store keeps a history.
func (s *Store) GetHistory(offset, limit int) ([]*HistoryEntry, error) {
	bs, ok := s.backingStore.(*DatabaseStore)
	if !ok {
		return nil, ErrHistoryNotSupported
	}

	entries, values, err := bs.getHistory(offset, limit)
	if err != nil {
		return nil, err
	}

	history := make([]*HistoryEntry, len(entries))
	for i, entry := range entries {
		cfg, loadErr := loadHistoricalConfig(values[i])
		entry.Unreadable = loadErr != nil
		history[i] = &HistoryEntry{ConfigHistoryEntry: entry, Config: cfg, LoadErr: loadErr}
	}

	return history, nil
}

// GetHistoricalConfig returns the saved configuration with the given id, loaded as Load would
// load it, so that it is the configuration the server would run with if it were active.
// Only a DatabaseStore backing store keeps a history.
func (s *Store) GetHistoricalConfig(id string) (*model.Config, error) {
	bs, ok := s.backingStore.(*DatabaseStore)
	if !ok {
		return nil, ErrHistoryNotSupported
	}

	configBytes, err := bs.getHistoricalConfig(id)
	if err != nil {
		return nil, err
	}

	return loadHistoricalConfig(configBytes)
}

// loadHistoricalConfig loads the value of a saved configuration as Load would load it.
func loadHistoricalConfig(configBytes []byte) (*model.Config, error) {
	cfg := &model.Config{}
	if err := json.Unmarshal(configBytes, cfg); err != nil {
		return nil, utils.HumanizeJSONError(err, configBytes)
	}
	// A configuration saved by an older server lacks the settings added since, and may hold
	// values this server rejects. Saved configurations never include environment overrides.
	cfg.SetDefaults()
	cfg = applyEnvironmentMap(cfg, GetEnvironment())
	fixConfig(cfg)

	return cfg, nil
}
