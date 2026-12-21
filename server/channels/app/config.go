// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

package app

import (
	"crypto/ecdsa"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"net/http"
	"net/url"
	"reflect"
	"strconv"
	"time"

	"github.com/pkg/errors"

	"github.com/mattermost/mattermost/server/public/model"
	"github.com/mattermost/mattermost/server/public/shared/mlog"
	"github.com/mattermost/mattermost/server/public/shared/request"
	"github.com/mattermost/mattermost/server/v8/channels/utils"
	"github.com/mattermost/mattermost/server/v8/config"
	"github.com/mattermost/mattermost/server/v8/platform/shared/mail"
)

const (
	ErrorTermsOfServiceNoRowsFound = "app.terms_of_service.get.no_rows.app_error"
)

func (s *Server) Config() *model.Config {
	return s.platform.Config()
}

func (a *App) Config() *model.Config {
	return a.ch.cfgSvc.Config()
}

func (a *App) EnvironmentConfig(filter func(reflect.StructField) bool) map[string]any {
	return a.Srv().platform.GetEnvironmentOverridesWithFilter(filter)
}

func (a *App) UpdateConfig(f func(*model.Config)) {
	a.Srv().platform.UpdateConfig(f)
}

func (a *App) IsConfigReadOnly() bool {
	return a.Srv().platform.IsConfigReadOnly()
}

func (a *App) ReloadConfig() error {
	return a.Srv().platform.ReloadConfig()
}

func (a *App) ClientConfig() map[string]string {
	return a.ch.srv.platform.ClientConfig()
}

func (a *App) ClientConfigHash() string {
	return a.ch.ClientConfigHash()
}

func (a *App) LimitedClientConfig() map[string]string {
	return a.ch.srv.platform.LimitedClientConfig()
}

func (a *App) AddConfigListener(listener func(*model.Config, *model.Config)) string {
	return a.Srv().platform.AddConfigListener(listener)
}

func (a *App) AddLicenseListener(listener func(oldLicense, newLicense *model.License)) string {
	return a.Srv().platform.AddLicenseListener(listener)
}

// Removes a listener function by the unique ID returned when AddConfigListener was called
func (a *App) RemoveConfigListener(id string) {
	a.Srv().platform.RemoveConfigListener(id)
}

// ensurePostActionCookieSecret ensures that the key for encrypting PostActionCookie exists
// and future calls to PostActionCookieSecret will always return a valid key, same on all
// servers in the cluster
func (ch *Channels) ensurePostActionCookieSecret() error {
	if ch.postActionCookieSecret != nil {
		return nil
	}

	var secret *model.SystemPostActionCookieSecret

	value, err := ch.srv.Store().System().GetByName(model.SystemPostActionCookieSecretKey)
	if err == nil {
		if err := json.Unmarshal([]byte(value.Value), &secret); err != nil {
			return err
		}
	}

	// If we don't already have a key, try to generate one.
	if secret == nil {
		newSecret := &model.SystemPostActionCookieSecret{
			Secret: make([]byte, 32),
		}
		_, err := rand.Reader.Read(newSecret.Secret)
		if err != nil {
			return err
		}

		system := &model.System{
			Name: model.SystemPostActionCookieSecretKey,
		}
		v, err := json.Marshal(newSecret)
		if err != nil {
			return err
		}
		system.Value = string(v)
		// If we were able to save the key, use it, otherwise log the error.
		if err = ch.srv.Store().System().Save(system); err != nil {
			mlog.Warn("Failed to save PostActionCookieSecret", mlog.Err(err))
		} else {
			secret = newSecret
		}
	}

	// If we weren't able to save a new key above, another server must have beat us to it. Get the
	// key from the database, and if that fails, error out.
	if secret == nil {
		value, err := ch.srv.Store().System().GetByName(model.SystemPostActionCookieSecretKey)
		if err != nil {
			return err
		}

		if err := json.Unmarshal([]byte(value.Value), &secret); err != nil {
			return err
		}
	}

	ch.postActionCookieSecret = secret.Secret
	return nil
}

// ensurePluginEventBusCauseKey ensures that the key signing plugin event bus cause tokens exists
// and is the same on all servers in the cluster.
func (ch *Channels) ensurePluginEventBusCauseKey() error {
	if ch.eventBusCauseKey.Load() != nil {
		return nil
	}

	systems := ch.srv.Store().System()
	load := func() ([]byte, error) {
		value, err := systems.GetByName(model.SystemPluginEventBusCauseKey)
		if err != nil {
			return nil, err
		}
		key, err := hex.DecodeString(value.Value)
		if err != nil || len(key) == 0 {
			// Remove the unusable key so a new one can be saved, unless another server already replaced it.
			if _, delErr := systems.DeleteIfValueEquals(model.SystemPluginEventBusCauseKey, value.Value); delErr != nil {
				return nil, delErr
			}
			return nil, errors.New("the stored plugin event bus cause key is unusable")
		}
		return key, nil
	}

	key, err := load()
	if err != nil {
		newKey := make([]byte, 32)
		if _, err := rand.Reader.Read(newKey); err != nil {
			return err
		}
		system := &model.System{Name: model.SystemPluginEventBusCauseKey, Value: hex.EncodeToString(newKey)}
		if err := systems.Save(system); err != nil {
			// Another server saved a key first.
			if key, err = load(); err != nil {
				return err
			}
		} else {
			key = newKey
		}
	}

	ch.eventBusCauseKey.Store(&key)
	return nil
}

// ensureSamlRelayStateSigningKey ensures that the key for signing SAML RelayState exists
// and future calls to SamlRelayStateSigningKey will always return a valid key, same on all
// servers in the cluster
func (ch *Channels) ensureSamlRelayStateSigningKey() error {
	if ch.samlRelayStateSigningKey != nil {
		return nil
	}

	var secret *model.SystemSamlRelayStateSigningKey

	value, err := ch.srv.Store().System().GetByName(model.SystemSamlRelayStateSigningKeyKey)
	if err == nil {
		if err := json.Unmarshal([]byte(value.Value), &secret); err != nil {
			return err
		}
	}

	// If we don't already have a key, try to generate one.
	if secret == nil {
		newSecret := &model.SystemSamlRelayStateSigningKey{
			Secret: make([]byte, 32),
		}
		_, err := rand.Reader.Read(newSecret.Secret)
		if err != nil {
			return err
		}

		system := &model.System{
			Name: model.SystemSamlRelayStateSigningKeyKey,
		}
		v, err := json.Marshal(newSecret)
		if err != nil {
			return err
		}
		system.Value = string(v)
		// If we were able to save the key, use it, otherwise log the error.
		if err = ch.srv.Store().System().Save(system); err != nil {
			mlog.Warn("Failed to save SamlRelayStateSigningKey", mlog.Err(err))
		} else {
			secret = newSecret
		}
	}

	// If we weren't able to save a new key above, another server must have beat us to it. Get the
	// key from the database, and if that fails, error out.
	if secret == nil {
		value, err := ch.srv.Store().System().GetByName(model.SystemSamlRelayStateSigningKeyKey)
		if err != nil {
			return err
		}

		if err := json.Unmarshal([]byte(value.Value), &secret); err != nil {
			return err
		}
	}

	ch.samlRelayStateSigningKey = secret.Secret
	return nil
}

func (s *Server) ensureInstallationDate() error {
	_, appErr := s.platform.GetSystemInstallDate()
	if appErr == nil {
		return nil
	}

	installDate, nErr := s.Store().User().InferSystemInstallDate()
	var installationDate int64
	if nErr == nil && installDate > 0 {
		installationDate = installDate
	} else {
		installationDate = utils.MillisFromTime(time.Now())
	}

	if err := s.Store().System().SaveOrUpdate(&model.System{
		Name:  model.SystemInstallationDateKey,
		Value: strconv.FormatInt(installationDate, 10),
	}); err != nil {
		return err
	}
	return nil
}

func (s *Server) ensureFirstServerRunTimestamp() error {
	_, err := s.getFirstServerRunTimestamp()
	if err == nil {
		return nil
	}

	if err := s.Store().System().SaveOrUpdate(&model.System{
		Name:  model.SystemFirstServerRunTimestampKey,
		Value: strconv.FormatInt(utils.MillisFromTime(time.Now()), 10),
	}); err != nil {
		return err
	}
	return nil
}

// AsymmetricSigningKey will return a private key that can be used for asymmetric signing.
func (ch *Channels) AsymmetricSigningKey() *ecdsa.PrivateKey {
	return ch.srv.platform.AsymmetricSigningKey()
}

func (a *App) AsymmetricSigningKey() *ecdsa.PrivateKey {
	return a.ch.AsymmetricSigningKey()
}

func (ch *Channels) PostActionCookieSecret() []byte {
	return ch.postActionCookieSecret
}

func (a *App) PostActionCookieSecret() []byte {
	return a.ch.PostActionCookieSecret()
}

func (ch *Channels) SamlRelayStateSigningKey() []byte {
	return ch.samlRelayStateSigningKey
}

func (a *App) SamlRelayStateSigningKey() []byte {
	return a.ch.SamlRelayStateSigningKey()
}

func (a *App) GetCookieDomain() string {
	if *a.Config().ServiceSettings.AllowCookiesForSubdomains {
		if siteURL, err := url.Parse(*a.Config().ServiceSettings.SiteURL); err == nil {
			return siteURL.Hostname()
		}
	}
	return ""
}

func (a *App) GetSiteURL() string {
	return *a.Config().ServiceSettings.SiteURL
}

// GetConfigFile proxies access to the given configuration file to the underlying config store.
func (a *App) GetConfigFile(name string) ([]byte, error) {
	data, err := a.Srv().platform.GetConfigFile(name)
	if err != nil {
		return nil, errors.Wrapf(err, "failed to get config file %s", name)
	}

	return data, nil
}

// GetSanitizedConfig gets the configuration for a system admin without any secrets.
func (a *App) GetSanitizedConfig() *model.Config {
	cfg := a.Config().Clone()

	a.SanitizedConfig(cfg)

	return cfg
}

// SanitizedConfig sanitizes a given configuration for a system admin without any secrets.
func (a *App) SanitizedConfig(cfg *model.Config) {
	a.ConfigSanitizer(nil)(cfg)
}

// ConfigSanitizer returns a function that sanitizes a configuration as SanitizedConfig does,
// with the given options. It reads the plugin manifests only once, for sanitizing many
// configurations.
func (a *App) ConfigSanitizer(opts *model.SanitizeOptions) func(*model.Config) {
	manifests, err := a.getPluginManifests()
	if err != nil {
		// GetPluginManifests might error, e.g. when plugins are disabled.
		// Sanitize all plugin settings in this case.
		manifests = nil
	}

	return func(cfg *model.Config) {
		cfg.Sanitize(manifests, opts)
	}
}

// GetEnvironmentConfig returns a map of configuration keys whose values have been overridden by an environment variable.
// If filter is not nil and returns false for a struct field, that field will be omitted.
func (a *App) GetEnvironmentConfig(filter func(reflect.StructField) bool) map[string]any {
	return a.EnvironmentConfig(filter)
}

// SaveConfig replaces the active configuration, optionally notifying cluster peers.
func (a *App) SaveConfig(newCfg *model.Config, sendConfigChangeClusterMessage bool) (*model.Config, *model.Config, *model.AppError) {
	if err := a.Srv().validatePluginV2Config(newCfg); err != nil {
		return nil, nil, model.NewAppError("SaveConfig", "app.plugin_v2.postgres_version.app_error", nil, err.Error(), http.StatusBadRequest)
	}
	return a.Srv().platform.SaveConfig(newCfg, sendConfigChangeClusterMessage)
}

// GetConfigHistory returns the saved configurations, newest first, skipping the first offset,
// each with the configuration it saved, loaded as GetHistoricalConfig loads it.
func (a *App) GetConfigHistory(offset, limit int) ([]*config.HistoryEntry, error) {
	history, err := a.Srv().platform.GetConfigHistory(offset, limit)
	if err != nil {
		return nil, configHistoryAppError("GetConfigHistory", err)
	}
	return history, nil
}

// GetConfigHistoryChanges returns the saved configurations, newest first, skipping the first
// offset, each with the settings that changed from the configuration saved before it. filter, if
// not nil, copies a configuration with only the settings to compare, and values are compared as
// sanitize leaves them, so a change to a value it masks is listed without the value. A
// configuration that can't be loaded is listed without its changes, as is the one saved after it.
func (a *App) GetConfigHistoryChanges(rctx request.CTX, offset, limit int, filter func(*model.Config) (*model.Config, error), sanitize func(*model.Config)) ([]*model.ConfigHistoryEntry, error) {
	// The oldest entry is compared with the one saved before it, so fetch one more.
	history, err := a.GetConfigHistory(offset, limit+1)
	if err != nil {
		return nil, err
	}

	entries := make([]*model.ConfigHistoryEntry, len(history))
	var newer *model.Config
	for i, saved := range history {
		entries[i] = saved.ConfigHistoryEntry
		if saved.LoadErr != nil {
			rctx.Logger().Warn("Failed to load a saved configuration", mlog.String("config_id", saved.Id), mlog.Err(saved.LoadErr))
			newer = nil
			continue
		}

		cfg := saved.Config
		if filter != nil {
			if cfg, err = filter(cfg); err != nil {
				return nil, err
			}
		}

		if newer != nil {
			diffs, diffErr := config.SanitizedDiff(cfg, newer, sanitize)
			if diffErr != nil {
				return nil, model.NewAppError("GetConfigHistoryChanges", "api.config.get_config_history.diff.app_error", nil, "", http.StatusInternalServerError).Wrap(diffErr)
			}
			entries[i-1].Changes = diffs.ToConfigChanges()
		}
		newer = cfg
	}

	if len(entries) > limit {
		entries = entries[:limit]
	}

	return entries, nil
}

// GetHistoricalConfig returns the saved configuration with the given id, unsanitized, with the
// environment overrides the server would apply if it were active.
func (a *App) GetHistoricalConfig(id string) (*model.Config, error) {
	cfg, err := a.Srv().platform.GetHistoricalConfig(id)
	if err != nil {
		return nil, configHistoryAppError("GetHistoricalConfig", err)
	}
	return cfg, nil
}

func configHistoryAppError(where string, err error) error {
	switch {
	case errors.Is(err, config.ErrHistoryNotSupported):
		return model.NewAppError(where, "app.config.history.not_supported.app_error", nil, "", http.StatusNotImplemented).Wrap(err)
	case errors.Is(err, config.ErrHistoricalConfigNotFound):
		return model.NewAppError(where, "app.config.history.not_found.app_error", nil, "", http.StatusNotFound)
	default:
		return model.NewAppError(where, "app.config.history.app_error", nil, "", http.StatusInternalServerError).Wrap(err)
	}
}

func (a *App) HandleMessageExportConfig(cfg *model.Config, appCfg *model.Config) {
	// If the Message Export feature has been toggled in the System Console, rewrite the ExportFromTimestamp field to an
	// appropriate value. The rewriting occurs here to ensure it doesn't affect values written to the config file
	// directly and not through the System Console UI.
	if *cfg.MessageExportSettings.EnableExport != *appCfg.MessageExportSettings.EnableExport {
		if *cfg.MessageExportSettings.EnableExport && model.SafeDereference(cfg.MessageExportSettings.ExportFromTimestamp) == int64(0) {
			// When the feature is toggled on, use the current timestamp as the start time for future exports.
			cfg.MessageExportSettings.ExportFromTimestamp = new(model.GetMillis())
		} else if !*cfg.MessageExportSettings.EnableExport {
			// When the feature is disabled, reset the timestamp so that the timestamp will be set if
			// the feature is re-enabled from the System Console in future.
			cfg.MessageExportSettings.ExportFromTimestamp = new(int64(0))
		}
	}
}

func (s *Server) MailServiceConfig() *mail.SMTPConfig {
	config := s.platform.Config()
	return mailServiceConfigFrom(config.EmailSettings, *config.ServiceSettings.SiteURL)
}

func mailServiceConfigFrom(emailSettings model.EmailSettings, siteURL string) *mail.SMTPConfig {
	cfg := mail.SMTPConfig{
		Hostname:                          utils.GetHostnameFromSiteURL(siteURL),
		ConnectionSecurity:                *emailSettings.ConnectionSecurity,
		SkipServerCertificateVerification: *emailSettings.SkipServerCertificateVerification,
		ServerName:                        *emailSettings.SMTPServer,
		Server:                            *emailSettings.SMTPServer,
		Port:                              *emailSettings.SMTPPort,
		ServerTimeout:                     *emailSettings.SMTPServerTimeout,
		Username:                          *emailSettings.SMTPUsername,
		Password:                          *emailSettings.SMTPPassword,
		EnableSMTPAuth:                    *emailSettings.EnableSMTPAuth,
		SendEmailNotifications:            *emailSettings.SendEmailNotifications,
		FeedbackName:                      *emailSettings.FeedbackName,
		FeedbackEmail:                     *emailSettings.FeedbackEmail,
		ReplyToAddress:                    *emailSettings.ReplyToAddress,
	}
	return &cfg
}
