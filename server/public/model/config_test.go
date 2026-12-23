// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

package model

import (
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/x509"
	"encoding/json"
	"encoding/pem"
	"fmt"
	"maps"
	"math"
	"math/big"
	"net"
	"net/url"
	"os"
	"path/filepath"
	"reflect"
	"runtime"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/mattermost/mattermost/server/public/shared/mlog"
)

func TestConfigDefaults(t *testing.T) {
	t.Parallel()

	t.Run("somewhere nil when uninitialized", func(t *testing.T) {
		c := Config{}
		require.False(t, checkNowhereNil(t, "config", c))
	})

	t.Run("nowhere nil when initialized", func(t *testing.T) {
		c := Config{}
		c.SetDefaults()
		require.True(t, checkNowhereNil(t, "config", c))
	})

	t.Run("nowhere nil when partially initialized", func(t *testing.T) {
		var recursivelyUninitialize func(*Config, string, reflect.Value)
		recursivelyUninitialize = func(config *Config, name string, v reflect.Value) {
			if v.Type().Kind() == reflect.Pointer {
				// Set every pointer we find in the tree to nil
				v.Set(reflect.Zero(v.Type()))
				require.True(t, v.IsNil())

				// SetDefaults on the root config should make it non-nil, otherwise
				// it means that SetDefaults isn't being called recursively in
				// all cases.
				config.SetDefaults()
				if assert.False(t, v.IsNil(), "%s should be non-nil after SetDefaults()", name) {
					recursivelyUninitialize(config, fmt.Sprintf("(*%s)", name), v.Elem())
				}
			} else if v.Type().Kind() == reflect.Struct {
				for i := range v.NumField() {
					recursivelyUninitialize(config, fmt.Sprintf("%s.%s", name, v.Type().Field(i).Name), v.Field(i))
				}
			}
		}

		c := Config{}
		c.SetDefaults()
		recursivelyUninitialize(&c, "config", reflect.ValueOf(&c).Elem())
	})
	t.Run("report a problem defaults", func(t *testing.T) {
		c := Config{}
		c.SetDefaults()
		require.Equal(t, SupportSettingsDefaultReportAProblemType, *c.SupportSettings.ReportAProblemType)
		require.Equal(t, SupportSettingsDefaultReportAProblemLink, *c.SupportSettings.ReportAProblemLink)
		require.Equal(t, "", *c.SupportSettings.ReportAProblemMail)
		require.Equal(t, true, *c.SupportSettings.AllowDownloadLogs)
	})
	t.Run("access control audit logging default", func(t *testing.T) {
		c := Config{}
		c.SetDefaults()
		require.NotNil(t, c.AccessControlSettings.EnableAccessControlAuditLogging)
		require.False(t, *c.AccessControlSettings.EnableAccessControlAuditLogging)
	})
}

func TestConfigIsValid(t *testing.T) {
	t.Run("report a problem values", func(t *testing.T) {
		t.Run("email", func(t *testing.T) {
			c := Config{}
			c.SetDefaults()
			c.SupportSettings.ReportAProblemType = new(string(SupportSettingsReportAProblemTypeMail))
			c.SupportSettings.ReportAProblemMail = nil
			require.NotNil(t, c.IsValid())

			c.SupportSettings.ReportAProblemMail = new("")
			require.NotNil(t, c.IsValid())

			c.SupportSettings.ReportAProblemMail = new("invalid")
			require.NotNil(t, c.IsValid())

			c.SupportSettings.ReportAProblemMail = new("valid@email.com")
			require.Nil(t, c.IsValid())
		})

		t.Run("link", func(t *testing.T) {
			c := Config{}
			c.SetDefaults()
			c.SupportSettings.ReportAProblemType = new(string(SupportSettingsReportAProblemTypeLink))
			c.SupportSettings.ReportAProblemLink = nil
			require.NotNil(t, c.IsValid())

			c.SupportSettings.ReportAProblemLink = new("")
			require.NotNil(t, c.IsValid())

			c.SupportSettings.ReportAProblemLink = new("invalid")
			require.NotNil(t, c.IsValid())

			c.SupportSettings.ReportAProblemLink = new("http://valid.com")
			require.Nil(t, c.IsValid())
		})
	})

	t.Run("export settings", func(t *testing.T) {
		c := Config{}
		c.SetDefaults()
		*c.ExportSettings.Directory = ""

		appErr := c.IsValid()
		require.NotNil(t, appErr)
		require.Equal(t, "model.config.is_valid.export.directory.app_error", appErr.Id)
	})
}

func TestSupportSettingsIsValid(t *testing.T) {
	t.Run("defaults are valid", func(t *testing.T) {
		settings := &SupportSettings{}
		settings.SetDefaults()

		require.Nil(t, settings.isValid())
	})

	t.Run("invalid support email", func(t *testing.T) {
		settings := &SupportSettings{
			SupportEmail: NewPointer("not-an-email"),
		}
		settings.SetDefaults()

		appErr := settings.isValid()
		require.NotNil(t, appErr)
		require.Equal(t, "model.config.is_valid.email_address.app_error", appErr.Id)
	})

	t.Run("negative custom terms reacceptance period", func(t *testing.T) {
		settings := &SupportSettings{
			CustomTermsOfServiceReAcceptancePeriod: NewPointer(-1),
		}
		settings.SetDefaults()

		appErr := settings.isValid()
		require.NotNil(t, appErr)
		require.Equal(t, "model.config.is_valid.non_negative_number.app_error", appErr.Id)
	})

	t.Run("report a problem mail requires valid email", func(t *testing.T) {
		settings := &SupportSettings{
			ReportAProblemType: new(string(SupportSettingsReportAProblemTypeMail)),
			ReportAProblemMail: nil,
		}
		settings.SetDefaults()
		settings.ReportAProblemMail = nil

		appErr := settings.isValid()
		require.NotNil(t, appErr)
		require.Equal(t, "model.config.is_valid.report_a_problem_mail.missing.app_error", appErr.Id)

		settings.ReportAProblemMail = new("invalid")
		appErr = settings.isValid()
		require.NotNil(t, appErr)
		require.Equal(t, "model.config.is_valid.report_a_problem_mail.invalid.app_error", appErr.Id)

		settings.ReportAProblemMail = new("valid@email.com")
		require.Nil(t, settings.isValid())
	})

	t.Run("report a problem link requires valid url", func(t *testing.T) {
		settings := &SupportSettings{
			ReportAProblemType: new(string(SupportSettingsReportAProblemTypeLink)),
			ReportAProblemLink: nil,
		}
		settings.SetDefaults()
		settings.ReportAProblemLink = nil

		appErr := settings.isValid()
		require.NotNil(t, appErr)
		require.Equal(t, "model.config.is_valid.report_a_problem_link.missing.app_error", appErr.Id)

		settings.ReportAProblemLink = new("invalid")
		appErr = settings.isValid()
		require.NotNil(t, appErr)
		require.Equal(t, "model.config.is_valid.report_a_problem_link.invalid.app_error", appErr.Id)

		settings.ReportAProblemLink = new("http://valid.com")
		require.Nil(t, settings.isValid())
	})
}

func TestClusterSettingsIsValid(t *testing.T) {
	t.Run("defaults are valid", func(t *testing.T) {
		settings := &ClusterSettings{}
		settings.SetDefaults()

		require.Nil(t, settings.isValid())
	})

	t.Run("gossip port must be a valid port number", func(t *testing.T) {
		settings := &ClusterSettings{
			GossipPort: NewPointer(0),
		}
		settings.SetDefaults()

		appErr := settings.isValid()
		require.NotNil(t, appErr)
		require.Equal(t, "model.config.is_valid.cluster_gossip_port.app_error", appErr.Id)

		settings.GossipPort = NewPointer(65536)
		appErr = settings.isValid()
		require.NotNil(t, appErr)
		require.Equal(t, "model.config.is_valid.cluster_gossip_port.app_error", appErr.Id)

		settings.GossipPort = NewPointer(8074)
		require.Nil(t, settings.isValid())
	})
}

func TestCacheSettingsIsValid(t *testing.T) {
	t.Run("defaults are valid", func(t *testing.T) {
		settings := &CacheSettings{}
		settings.SetDefaults()

		require.Nil(t, settings.isValid())
	})

	t.Run("redis cache prefix", func(t *testing.T) {
		for _, prefix := range []string{"", "hub", "c4ja3w3h8tgwiy5c5dbmhmkpje", "my-prefix_1"} {
			t.Run("valid "+prefix, func(t *testing.T) {
				settings := &CacheSettings{
					CacheType:        NewPointer(CacheTypeRedis),
					RedisAddress:     NewPointer("localhost:6379"),
					RedisDB:          NewPointer(0),
					RedisCachePrefix: NewPointer(prefix),
				}
				settings.SetDefaults()

				assert.Nil(t, settings.isValid())
			})
		}

		for _, prefix := range []string{"hub:", "a:b", "hub*", "hub?", "hub[0]", `hub\`} {
			t.Run("invalid "+prefix, func(t *testing.T) {
				settings := &CacheSettings{
					CacheType:        NewPointer(CacheTypeRedis),
					RedisAddress:     NewPointer("localhost:6379"),
					RedisDB:          NewPointer(0),
					RedisCachePrefix: NewPointer(prefix),
				}
				settings.SetDefaults()

				appErr := settings.isValid()
				require.NotNil(t, appErr)
				assert.Equal(t, "model.config.is_valid.invalid_redis_cache_prefix.app_error", appErr.Id)
			})
		}
	})

	t.Run("redis cache prefix is ignored for lru", func(t *testing.T) {
		settings := &CacheSettings{
			CacheType:        NewPointer(CacheTypeLRU),
			RedisCachePrefix: NewPointer("a:b"),
		}
		settings.SetDefaults()

		assert.Nil(t, settings.isValid())
	})
	t.Run("redis tls client cert and key", func(t *testing.T) {
		for name, tc := range map[string]struct {
			enableTLS bool
			cert      string
			key       string
			valid     bool
		}{
			"neither":            {enableTLS: true, valid: true},
			"both":               {enableTLS: true, cert: "client.crt", key: "client.key", valid: true},
			"cert only":          {enableTLS: true, cert: "client.crt", valid: false},
			"key only":           {enableTLS: true, key: "client.key", valid: false},
			"cert only, tls off": {enableTLS: false, cert: "client.crt", valid: true},
		} {
			t.Run(name, func(t *testing.T) {
				settings := &CacheSettings{
					CacheType:          NewPointer(CacheTypeRedis),
					RedisAddress:       NewPointer("localhost:6379"),
					RedisDB:            NewPointer(0),
					RedisEnableTLS:     NewPointer(tc.enableTLS),
					RedisTLSClientCert: NewPointer(tc.cert),
					RedisTLSClientKey:  NewPointer(tc.key),
				}
				settings.SetDefaults()

				appErr := settings.isValid()
				if tc.valid {
					assert.Nil(t, appErr)
					return
				}
				require.NotNil(t, appErr)
				assert.Equal(t, "model.config.is_valid.redis_tls_client_cert_key.app_error", appErr.Id)
			})
		}
	})
}

func TestAnnouncementSettingsIsValid(t *testing.T) {
	t.Run("defaults are valid", func(t *testing.T) {
		settings := &AnnouncementSettings{}
		settings.SetDefaults()

		require.Nil(t, settings.isValid())
	})

	t.Run("notices fetch frequency must be positive", func(t *testing.T) {
		settings := &AnnouncementSettings{
			NoticesFetchFrequency: NewPointer(0),
		}
		settings.SetDefaults()

		appErr := settings.isValid()
		require.NotNil(t, appErr)
		require.Equal(t, "model.config.is_valid.positive_number.app_error", appErr.Id)
	})
}

func TestThemeSettingsIsValid(t *testing.T) {
	for _, tc := range []struct {
		name  string
		light string
		dark  string
		errID string
	}{
		{"unset", "", "", ""},
		{"light and dark presets", "quartz", "indigo", ""},
		{"names are case-insensitive", " Sapphire ", "ONYX", ""},
		{"dark preset as the light default", "indigo", "onyx", "model.config.is_valid.theme_settings.default_light_theme.app_error"},
		{"unknown light theme", "default", "", "model.config.is_valid.theme_settings.default_light_theme.app_error"},
		{"light preset as the dark default", "denim", "quartz", "model.config.is_valid.theme_settings.default_dark_theme.app_error"},
		{"unknown dark theme", "", "mattermost dark", "model.config.is_valid.theme_settings.default_dark_theme.app_error"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			cfg := &Config{}
			cfg.SetDefaults()
			cfg.ThemeSettings.DefaultLightTheme = NewPointer(tc.light)
			cfg.ThemeSettings.DefaultDarkTheme = NewPointer(tc.dark)

			appErr := cfg.IsValid()
			if tc.errID == "" {
				require.Nil(t, appErr)
				return
			}
			require.NotNil(t, appErr)
			require.Equal(t, tc.errID, appErr.Id)
		})
	}
}

func TestFeatureFlagsIsValid(t *testing.T) {
	t.Run("defaults are valid", func(t *testing.T) {
		f := &FeatureFlags{}
		f.SetDefaults()
		require.Nil(t, f.isValid())
	})

	t.Run("AppsEnabled is rejected", func(t *testing.T) {
		f := &FeatureFlags{}
		f.SetDefaults()
		f.AppsEnabled = true

		appErr := f.isValid()
		require.NotNil(t, appErr)
		require.Equal(t, "model.config.is_valid.feature_flags.apps_enabled.app_error", appErr.Id)
	})
}

func TestConfigIsValidAppsEnabled(t *testing.T) {
	c := Config{}
	c.SetDefaults()
	require.Nil(t, c.IsValid())

	c.FeatureFlags.AppsEnabled = true
	appErr := c.IsValid()
	require.NotNil(t, appErr)
	require.Equal(t, "model.config.is_valid.feature_flags.apps_enabled.app_error", appErr.Id)

	// A nil FeatureFlags must not panic the validation chain.
	c.FeatureFlags = nil
	require.Nil(t, c.IsValid())
}

func TestAccessControlSettingsIsValid(t *testing.T) {
	for name, test := range map[string]struct {
		AccessControlSettings AccessControlSettings
		ExpectError           bool
	}{
		"sync_job_interval_zero":                {AccessControlSettings: AccessControlSettings{SyncJobIntervalSeconds: new(0)}, ExpectError: true},
		"sync_job_interval_negative":            {AccessControlSettings: AccessControlSettings{SyncJobIntervalSeconds: new(-1000)}, ExpectError: true},
		"sync_job_interval_sub-minute rejected": {AccessControlSettings: AccessControlSettings{SyncJobIntervalSeconds: new(30)}, ExpectError: true},
		"sync_job_interval_just below minimum":  {AccessControlSettings: AccessControlSettings{SyncJobIntervalSeconds: new(59)}, ExpectError: true},
		"sync_job_interval_minimum":             {AccessControlSettings: AccessControlSettings{SyncJobIntervalSeconds: new(60)}, ExpectError: false},
		"sync_job_interval_default":             {AccessControlSettings: AccessControlSettings{SyncJobIntervalSeconds: nil}, ExpectError: false}, // Test will set default
		"attribute_refresh_interval_zero":       {AccessControlSettings: AccessControlSettings{AttributeRefreshIntervalSeconds: new(0)}, ExpectError: false},
		"attribute_refresh_interval_negative":   {AccessControlSettings: AccessControlSettings{AttributeRefreshIntervalSeconds: new(-1)}, ExpectError: true},
		"attribute_refresh_interval_default":    {AccessControlSettings: AccessControlSettings{AttributeRefreshIntervalSeconds: nil}, ExpectError: false}, // Test will set default
	} {
		t.Run(name, func(t *testing.T) {
			test.AccessControlSettings.SetDefaults()

			if test.ExpectError {
				require.NotNil(t, test.AccessControlSettings.isValid())
			} else {
				require.Nil(t, test.AccessControlSettings.isValid())
			}
		})
	}
}

func TestConfigEmptySiteName(t *testing.T) {
	c1 := Config{
		TeamSettings: TeamSettings{
			SiteName: new(""),
		},
	}
	c1.SetDefaults()

	require.Equal(t, *c1.TeamSettings.SiteName, TeamSettingsDefaultSiteName)
}

func TestServiceSettingsIsValid(t *testing.T) {
	for name, test := range map[string]struct {
		ServiceSettings ServiceSettings
		ExpectError     bool
	}{
		"empty": {
			ServiceSettings: ServiceSettings{},
			ExpectError:     false,
		},
		"OutgoingIntegrationRequestsTimeout is negative": {
			ServiceSettings: ServiceSettings{
				OutgoingIntegrationRequestsTimeout: new(int64(-1)),
			},
			ExpectError: true,
		},
		"OutgoingIntegrationRequestsTimeout is zero": {
			ServiceSettings: ServiceSettings{
				OutgoingIntegrationRequestsTimeout: new(int64(0)),
			},
			ExpectError: true,
		},
		"OutgoingIntegrationRequestsTimeout is positiv": {
			ServiceSettings: ServiceSettings{
				OutgoingIntegrationRequestsTimeout: new(int64(1)),
			},
			ExpectError: false,
		},
		"DefaultMessageEditor is markdown": {
			ServiceSettings: ServiceSettings{
				DefaultMessageEditor: new(DefaultMessageEditorMarkdown),
			},
			ExpectError: false,
		},
		"DefaultMessageEditor is rich_text": {
			ServiceSettings: ServiceSettings{
				DefaultMessageEditor: new(DefaultMessageEditorRichText),
			},
			ExpectError: false,
		},
		"DefaultMessageEditor is invalid": {
			ServiceSettings: ServiceSettings{
				DefaultMessageEditor: new("wysiwyg"),
			},
			ExpectError: true,
		},
		"PasskeyEnrollmentPrompt is after_login": {
			ServiceSettings: ServiceSettings{
				PasskeyEnrollmentPrompt: new(PasskeyEnrollmentPromptAfterLogin),
			},
			ExpectError: false,
		},
		"PasskeyEnrollmentPrompt is never": {
			ServiceSettings: ServiceSettings{
				PasskeyEnrollmentPrompt: new(PasskeyEnrollmentPromptNever),
			},
			ExpectError: false,
		},
		"PasskeyEnrollmentPrompt is invalid": {
			ServiceSettings: ServiceSettings{
				PasskeyEnrollmentPrompt: new("sometimes"),
			},
			ExpectError: true,
		},
		"FeatureFlagSyncIntervalSeconds is zero": {
			ServiceSettings: ServiceSettings{
				FeatureFlagSyncIntervalSeconds: new(0),
			},
			ExpectError: true,
		},
		"MaxEmailInvitationsPerUserPerHour is zero": {
			ServiceSettings: ServiceSettings{
				MaxEmailInvitationsPerUserPerHour: new(0),
			},
			ExpectError: true,
		},
		"MaxEmailInvitationsPerUserPerHour is above the upper limit": {
			ServiceSettings: ServiceSettings{
				MaxEmailInvitationsPerUserPerHour: new(ServiceSettingsMaxEmailInvitationsPerUserPerHourUpperLimit + 1),
			},
			ExpectError: true,
		},
		"MaxEmailInvitationsPerUserPerHour is at the upper limit": {
			ServiceSettings: ServiceSettings{
				MaxEmailInvitationsPerUserPerHour: new(ServiceSettingsMaxEmailInvitationsPerUserPerHourUpperLimit),
			},
			ExpectError: false,
		},
		"MaxEmailInvitationsPerUserPerHour is positive": {
			ServiceSettings: ServiceSettings{
				MaxEmailInvitationsPerUserPerHour: new(100),
			},
			ExpectError: false,
		},
		"FeatureFlagSyncIntervalSeconds is negative": {
			ServiceSettings: ServiceSettings{
				FeatureFlagSyncIntervalSeconds: new(-1),
			},
			ExpectError: true,
		},
		"RefreshPostStatsRunTime is invalid": {
			ServiceSettings: ServiceSettings{
				RefreshPostStatsRunTime: new("25:99"),
			},
			ExpectError: true,
		},
		"BurnOnReadDurationSeconds is zero": {
			ServiceSettings: ServiceSettings{
				BurnOnReadDurationSeconds: new(0),
			},
			ExpectError: true,
		},
		"BurnOnReadMaximumTimeToLiveSeconds is zero": {
			ServiceSettings: ServiceSettings{
				BurnOnReadMaximumTimeToLiveSeconds: new(0),
			},
			ExpectError: true,
		},
		"BurnOnReadSchedulerFrequencySeconds is zero": {
			ServiceSettings: ServiceSettings{
				BurnOnReadSchedulerFrequencySeconds: new(0),
			},
			ExpectError: true,
		},
		"TLSMinVer is invalid": {
			ServiceSettings: ServiceSettings{
				TLSMinVer: new("1.4"),
			},
			ExpectError: true,
		},
		"TLSStrictTransportMaxAge is negative": {
			ServiceSettings: ServiceSettings{
				TLSStrictTransportMaxAge: NewPointer(int64(-1)),
			},
			ExpectError: true,
		},
		"WebserverMode is invalid": {
			ServiceSettings: ServiceSettings{
				WebserverMode: new("unknown"),
			},
			ExpectError: true,
		},
		"WebsocketPort is out of range": {
			ServiceSettings: ServiceSettings{
				WebsocketPort: new(65536),
			},
			ExpectError: true,
		},
		"WebsocketSecurePort is negative": {
			ServiceSettings: ServiceSettings{
				WebsocketSecurePort: new(-1),
			},
			ExpectError: true,
		},
		"IdleTimeout is zero": {
			ServiceSettings: ServiceSettings{
				IdleTimeout: new(0),
			},
			ExpectError: true,
		},
		"SessionLengthMobileInDays is zero": {
			ServiceSettings: ServiceSettings{
				SessionLengthMobileInDays: new(0),
			},
			ExpectError: true,
		},
		"SessionLengthMobileInHours is zero": {
			ServiceSettings: ServiceSettings{
				SessionLengthMobileInHours: new(0),
			},
			ExpectError: true,
		},
		"SessionLengthSSOInDays is zero": {
			ServiceSettings: ServiceSettings{
				SessionLengthSSOInDays: new(0),
			},
			ExpectError: true,
		},
		"SessionLengthSSOInHours is zero": {
			ServiceSettings: ServiceSettings{
				SessionLengthSSOInHours: new(0),
			},
			ExpectError: true,
		},
		"SessionCacheInMinutes is zero": {
			ServiceSettings: ServiceSettings{
				SessionCacheInMinutes: new(0),
			},
			ExpectError: true,
		},
		"SessionIdleTimeoutInMinutes is zero": {
			ServiceSettings: ServiceSettings{
				SessionIdleTimeoutInMinutes: new(0),
			},
			ExpectError: false,
		},
		"SessionIdleTimeoutInMinutes is negative": {
			ServiceSettings: ServiceSettings{
				SessionIdleTimeoutInMinutes: new(-1),
			},
			ExpectError: true,
		},
		"MinimumHashtagLength is zero": {
			ServiceSettings: ServiceSettings{
				MinimumHashtagLength: new(0),
			},
			ExpectError: true,
		},
		"ClusterLogTimeoutMilliseconds is zero": {
			ServiceSettings: ServiceSettings{
				ClusterLogTimeoutMilliseconds: new(0),
			},
			ExpectError: true,
		},
		"AWSMeteringTimeoutSeconds is zero": {
			ServiceSettings: ServiceSettings{
				AWSMeteringTimeoutSeconds: new(0),
			},
			ExpectError: true,
		},
		"MaximumPersonalAccessTokenLifetimeDays zero (unlimited) is accepted": {
			ServiceSettings: ServiceSettings{
				MaximumPersonalAccessTokenLifetimeDays: new(0),
			},
			ExpectError: false,
		},
		"MaximumPersonalAccessTokenLifetimeDays negative is rejected": {
			ServiceSettings: ServiceSettings{
				MaximumPersonalAccessTokenLifetimeDays: new(-1),
			},
			ExpectError: true,
		},
		"MaximumPersonalAccessTokenLifetimeDays at upper bound is accepted": {
			ServiceSettings: ServiceSettings{
				MaximumPersonalAccessTokenLifetimeDays: new(MaxPersonalAccessTokenLifetimeDays),
			},
			ExpectError: false,
		},
		"MaximumPersonalAccessTokenLifetimeDays beyond upper bound is rejected": {
			ServiceSettings: ServiceSettings{
				MaximumPersonalAccessTokenLifetimeDays: new(MaxPersonalAccessTokenLifetimeDays + 1),
			},
			ExpectError: true,
		},
	} {
		t.Run(name, func(t *testing.T) {
			test.ServiceSettings.SetDefaults(false)

			appErr := test.ServiceSettings.isValid()
			if test.ExpectError {
				assert.NotNil(t, appErr)
			} else {
				assert.Nil(t, appErr)
			}
		})
	}
}

func TestSqlSettingsIsValid(t *testing.T) {
	for name, test := range map[string]struct {
		settings *SqlSettings
		errorID  string
	}{
		"negative migrations statement timeout": {
			settings: &SqlSettings{
				MigrationsStatementTimeoutSeconds: NewPointer(-1),
			},
			errorID: "model.config.is_valid.sql_migrations_statement_timeout_seconds.app_error",
		},
		"zero replica monitor interval": {
			settings: &SqlSettings{
				ReplicaMonitorIntervalSeconds: NewPointer(0),
			},
			errorID: "model.config.is_valid.sql_replica_monitor_interval_seconds.app_error",
		},
		"negative replica monitor interval": {
			settings: &SqlSettings{
				ReplicaMonitorIntervalSeconds: NewPointer(-1),
			},
			errorID: "model.config.is_valid.sql_replica_monitor_interval_seconds.app_error",
		},
	} {
		t.Run(name, func(t *testing.T) {
			test.settings.SetDefaults(false)

			appErr := test.settings.isValid()
			require.NotNil(t, appErr)
			require.Equal(t, test.errorID, appErr.Id)
		})
	}

	t.Run("zero migrations statement timeout is valid", func(t *testing.T) {
		settings := &SqlSettings{
			MigrationsStatementTimeoutSeconds: NewPointer(0),
		}
		settings.SetDefaults(false)

		require.Nil(t, settings.isValid())
	})
}

func TestEmailSettingsSetDefaultsLeavesSMTPEmpty(t *testing.T) {
	for _, isUpdate := range []bool{false, true} {
		t.Run(fmt.Sprintf("isUpdate=%t", isUpdate), func(t *testing.T) {
			settings := &EmailSettings{}
			settings.SetDefaults(isUpdate)

			require.NotNil(t, settings.SMTPServer)
			require.NotNil(t, settings.SMTPPort)
			assert.Empty(t, *settings.SMTPServer)
			assert.Empty(t, *settings.SMTPPort)
		})
	}
}

func TestEmailSettingsIsValid(t *testing.T) {
	t.Run("default is valid", func(t *testing.T) {
		settings := &EmailSettings{}
		settings.SetDefaults(false)

		require.Nil(t, settings.isValid())
	})

	for name, server := range map[string]string{"without a server": "", "with a server": "smtp.example.com"} {
		t.Run("empty SMTP port "+name, func(t *testing.T) {
			cfg := &Config{}
			cfg.SetDefaults()
			cfg.EmailSettings.SMTPServer = NewPointer(server)
			cfg.EmailSettings.SMTPPort = NewPointer("")

			require.Nil(t, cfg.IsValid())
		})
	}

	for _, value := range []int{0, -1} {
		t.Run(fmt.Sprintf("invalid push notification buffer %d", value), func(t *testing.T) {
			settings := &EmailSettings{
				PushNotificationBuffer: NewPointer(value),
			}
			settings.SetDefaults(false)

			appErr := settings.isValid()
			require.NotNil(t, appErr)
			require.Equal(t, "model.config.is_valid.email_push_notification_buffer.app_error", appErr.Id)
		})
	}

	for _, tc := range []struct {
		name   string
		mutate func(*EmailSettings)
		errID  string
	}{
		{
			name: "invalid feedback email",
			mutate: func(settings *EmailSettings) {
				settings.FeedbackEmail = NewPointer("not-an-email")
			},
			errID: "model.config.is_valid.email_address.app_error",
		},
		{
			name: "invalid reply-to address",
			mutate: func(settings *EmailSettings) {
				settings.ReplyToAddress = NewPointer("not-an-email")
			},
			errID: "model.config.is_valid.email_address.app_error",
		},
		{
			name: "invalid SMTP port",
			mutate: func(settings *EmailSettings) {
				settings.SMTPPort = NewPointer("65536")
			},
			errID: "model.config.is_valid.port.app_error",
		},
		{
			name: "non-numeric SMTP port",
			mutate: func(settings *EmailSettings) {
				settings.SMTPServer = NewPointer("smtp.example.com")
				settings.SMTPPort = NewPointer("smtp")
			},
			errID: "model.config.is_valid.port.app_error",
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			settings := &EmailSettings{}
			settings.SetDefaults(false)
			tc.mutate(settings)

			appErr := settings.isValid()
			require.NotNil(t, appErr)
			require.Equal(t, tc.errID, appErr.Id)
		})
	}
}

func TestEmailSettingsIsSMTPConfigured(t *testing.T) {
	t.Run("defaults are not configured", func(t *testing.T) {
		settings := &EmailSettings{}
		settings.SetDefaults(false)

		assert.False(t, settings.IsSMTPConfigured())
	})

	for _, tc := range []struct {
		name       string
		server     *string
		port       *string
		configured bool
	}{
		{name: "server unset", configured: false},
		{name: "empty server", server: NewPointer(""), port: NewPointer("587"), configured: false},
		{name: "default server and port", server: NewPointer("localhost"), port: NewPointer("10025"), configured: false},
		{name: "localhost relay on port 25", server: NewPointer("localhost"), port: NewPointer("25"), configured: true},
		{name: "loopback address on the default port", server: NewPointer("127.0.0.1"), port: NewPointer("10025"), configured: true},
		{name: "remote server", server: NewPointer("smtp.example.com"), port: NewPointer("587"), configured: true},
		{name: "remote server, port unset", server: NewPointer("smtp.example.com"), configured: false},
		{name: "remote server, empty port", server: NewPointer("smtp.example.com"), port: NewPointer(""), configured: false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			settings := &EmailSettings{SMTPServer: tc.server, SMTPPort: tc.port}

			assert.Equal(t, tc.configured, settings.IsSMTPConfigured())
		})
	}
}

func TestServiceSettingsCompressResponses(t *testing.T) {
	for mode, expected := range map[string]struct {
		compress bool
		brotli   bool
	}{
		"gzip":         {compress: true, brotli: true},
		"uncompressed": {compress: false, brotli: false},
		"disabled":     {compress: false, brotli: false},
	} {
		t.Run(mode, func(t *testing.T) {
			ss := ServiceSettings{WebserverMode: new(mode)}

			assert.Equal(t, expected.compress, ss.CompressResponses())
			assert.Equal(t, expected.brotli, ss.CompressResponsesWithBrotli(true))
			assert.False(t, ss.CompressResponsesWithBrotli(false),
				"brotli must stay off regardless of WebserverMode when the feature flag is off")
		})
	}
}

func TestServiceSettingsHardenedModeMigration(t *testing.T) {
	t.Run("defaults to disabled without the deprecated setting", func(t *testing.T) {
		ss := ServiceSettings{}
		ss.SetDefaults(false)

		require.False(t, *ss.EnableHardenedMode)
		require.False(t, *ss.ExperimentalEnableHardenedMode)
		assert.Nil(t, ss.isValid())
	})

	t.Run("accepts the renamed setting", func(t *testing.T) {
		ss := ServiceSettings{EnableHardenedMode: new(true)}
		ss.SetDefaults(false)

		assert.Nil(t, ss.isValid())
	})

	t.Run("migrates the deprecated setting to the renamed setting", func(t *testing.T) {
		ss := ServiceSettings{ExperimentalEnableHardenedMode: new(true)}
		ss.SetDefaults(false)

		require.True(t, *ss.EnableHardenedMode)
		require.True(t, *ss.ExperimentalEnableHardenedMode)
		assert.Nil(t, ss.isValid())
	})

	t.Run("explicit new key wins over deprecated key", func(t *testing.T) {
		ss := ServiceSettings{
			EnableHardenedMode:             new(false),
			ExperimentalEnableHardenedMode: new(true),
		}
		ss.SetDefaults(false)

		require.False(t, *ss.EnableHardenedMode)
		require.True(t, *ss.ExperimentalEnableHardenedMode)
		assert.Nil(t, ss.isValid())
	})
}

func TestConfigEnableDeveloper(t *testing.T) {
	testCases := []struct {
		Description     string
		EnableDeveloper *bool
		ExpectedSiteURL string
	}{
		{"enable developer is true", new(true), ServiceSettingsDefaultSiteURL},
		{"enable developer is false", new(false), ""},
		{"enable developer is nil", nil, ""},
	}

	for _, testCase := range testCases {
		t.Run(testCase.Description, func(t *testing.T) {
			c1 := Config{
				ServiceSettings: ServiceSettings{
					EnableDeveloper: testCase.EnableDeveloper,
				},
			}
			c1.SetDefaults()

			require.Equal(t, testCase.ExpectedSiteURL, *c1.ServiceSettings.SiteURL)
		})
	}
}

func TestConfigDefaultFileSettingsDirectory(t *testing.T) {
	c1 := Config{}
	c1.SetDefaults()

	require.Equal(t, *c1.FileSettings.Directory, "./data/")
}

func TestConfigDefaultEmailNotificationContentsType(t *testing.T) {
	c1 := Config{}
	c1.SetDefaults()

	require.Equal(t, *c1.EmailSettings.EmailNotificationContentsType, EmailNotificationContentsFull)
}

func TestConfigDefaultFileSettingsS3SSE(t *testing.T) {
	c1 := Config{}
	c1.SetDefaults()

	require.False(t, *c1.FileSettings.AmazonS3SSE)
}

func TestFileSettingsDirectoryWhitespaceValidation(t *testing.T) {
	// Define Unicode whitespace characters to test
	unicodeWhitespaces := []struct {
		name string
		char string
	}{
		{"Regular Space", " "},
		{"Standard Space (U+0020)", "\u0020"},
		{"No-Break Space (U+00A0)", "\u00A0"},
		{"En Space (U+2002)", "\u2002"},
	}

	// Define all FileSettings path fields to test
	pathSettings := []struct {
		name         string
		validValue   string
		configSetter func(*Config, *string)
	}{
		{
			"Directory",
			"/path/to/directory",
			func(cfg *Config, value *string) { cfg.FileSettings.Directory = value },
		},
		{
			"AmazonS3PathPrefix",
			"files/",
			func(cfg *Config, value *string) { cfg.FileSettings.AmazonS3PathPrefix = value },
		},
		{
			"ExportAmazonS3PathPrefix",
			"exports/",
			func(cfg *Config, value *string) { cfg.FileSettings.ExportAmazonS3PathPrefix = value },
		},
		{
			"ExportDirectory",
			"/path/to/exports",
			func(cfg *Config, value *string) { cfg.FileSettings.ExportDirectory = value },
		},
	}

	// Test valid paths first
	for _, setting := range pathSettings {
		t.Run(fmt.Sprintf("Valid %s", setting.name), func(t *testing.T) {
			cfg := &Config{}
			cfg.SetDefaults()
			setting.configSetter(cfg, new(setting.validValue))

			err := cfg.FileSettings.isValid()
			require.Nil(t, err, "Expected no error but got: %v", err)
		})
	}

	// Test path with space in the middle (should be valid)
	t.Run("Directory with space in the middle (valid)", func(t *testing.T) {
		cfg := &Config{}
		cfg.SetDefaults()
		cfg.FileSettings.Directory = new("/path/to/my directory")

		err := cfg.FileSettings.isValid()
		require.Nil(t, err, "Expected no error but got: %v", err)
	})

	// Test all combinations of settings, whitespace characters, and positions
	for _, setting := range pathSettings {
		for _, ws := range unicodeWhitespaces {
			for _, position := range []string{"leading", "trailing"} {
				t.Run(fmt.Sprintf("%s with %s %s whitespace", setting.name, position, ws.name), func(t *testing.T) {
					cfg := &Config{}
					cfg.SetDefaults()

					var testValue string
					if position == "leading" {
						testValue = ws.char + setting.validValue
					} else {
						testValue = setting.validValue + ws.char
					}

					setting.configSetter(cfg, new(testValue))

					err := cfg.FileSettings.isValid()
					require.NotNil(t, err, "Expected an error but got none")
					assert.Equal(t, "model.config.is_valid.directory_whitespace.app_error", err.Id)
				})
			}
		}
	}
}

func TestFileSettingsAzureRequestTimeoutBounds(t *testing.T) {
	cases := []struct {
		name         string
		value        int64
		configSetter func(*Config, *int64)
		errID        string
	}{
		{"AzureRequestTimeoutMilliseconds zero", 0, func(cfg *Config, v *int64) { cfg.FileSettings.AzureRequestTimeoutMilliseconds = v }, "model.config.is_valid.azure_timeout.app_error"},
		{"AzureRequestTimeoutMilliseconds negative", -1, func(cfg *Config, v *int64) { cfg.FileSettings.AzureRequestTimeoutMilliseconds = v }, "model.config.is_valid.azure_timeout.app_error"},
		{"AzureRequestTimeoutMilliseconds above ceiling", maxAzureRequestTimeoutMilliseconds + 1, func(cfg *Config, v *int64) { cfg.FileSettings.AzureRequestTimeoutMilliseconds = v }, "model.config.is_valid.azure_timeout.app_error"},
		{"ExportAzureRequestTimeoutMilliseconds zero", 0, func(cfg *Config, v *int64) { cfg.FileSettings.ExportAzureRequestTimeoutMilliseconds = v }, "model.config.is_valid.export_azure_timeout.app_error"},
		{"ExportAzureRequestTimeoutMilliseconds above ceiling", maxAzureRequestTimeoutMilliseconds + 1, func(cfg *Config, v *int64) { cfg.FileSettings.ExportAzureRequestTimeoutMilliseconds = v }, "model.config.is_valid.export_azure_timeout.app_error"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			cfg := &Config{}
			cfg.SetDefaults()
			tc.configSetter(cfg, NewPointer(tc.value))

			err := cfg.FileSettings.isValid()
			require.NotNil(t, err)
			assert.Equal(t, tc.errID, err.Id)
		})
	}
}

func TestFileSettingsExtractContentTimeout(t *testing.T) {
	t.Run("default is valid", func(t *testing.T) {
		cfg := &Config{}
		cfg.SetDefaults()
		require.NotNil(t, cfg.FileSettings.ExtractContentTimeout)
		assert.Equal(t, 10, *cfg.FileSettings.ExtractContentTimeout)
		assert.Nil(t, cfg.FileSettings.isValid())
	})

	t.Run("zero disables the timeout and is valid", func(t *testing.T) {
		cfg := &Config{}
		cfg.SetDefaults()
		cfg.FileSettings.ExtractContentTimeout = NewPointer(0)
		assert.Nil(t, cfg.FileSettings.isValid())
	})

	t.Run("a positive value is valid", func(t *testing.T) {
		cfg := &Config{}
		cfg.SetDefaults()
		cfg.FileSettings.ExtractContentTimeout = NewPointer(10)
		assert.Nil(t, cfg.FileSettings.isValid())
	})

	t.Run("a negative value is rejected", func(t *testing.T) {
		cfg := &Config{}
		cfg.SetDefaults()
		cfg.FileSettings.ExtractContentTimeout = NewPointer(-1)
		err := cfg.FileSettings.isValid()
		require.NotNil(t, err)
		assert.Equal(t, "model.config.is_valid.extract_content_timeout.app_error", err.Id)
	})
}

func TestFileSettingsLowerConfidenceBounds(t *testing.T) {
	for _, tc := range []struct {
		name   string
		mutate func(*FileSettings)
		errID  string
	}{
		{
			name: "MaxImageResolution zero",
			mutate: func(settings *FileSettings) {
				settings.MaxImageResolution = NewPointer(int64(0))
			},
			errID: "model.config.is_valid.positive_number.app_error",
		},
		{
			name: "AmazonS3UploadPartSizeBytes below S3 minimum",
			mutate: func(settings *FileSettings) {
				settings.AmazonS3UploadPartSizeBytes = NewPointer(int64(FileSettingsDefaultS3UploadPartSizeBytes - 1))
			},
			errID: "model.config.is_valid.s3_upload_part_size.app_error",
		},
		{
			name: "ExportAmazonS3UploadPartSizeBytes below S3 minimum",
			mutate: func(settings *FileSettings) {
				settings.ExportAmazonS3UploadPartSizeBytes = NewPointer(int64(FileSettingsDefaultS3UploadPartSizeBytes - 1))
			},
			errID: "model.config.is_valid.s3_upload_part_size.app_error",
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			cfg := &Config{}
			cfg.SetDefaults()
			tc.mutate(&cfg.FileSettings)

			appErr := cfg.FileSettings.isValid()
			require.NotNil(t, appErr)
			require.Equal(t, tc.errID, appErr.Id)
		})
	}
}

func TestFileSettingsAzureAuthMode(t *testing.T) {
	t.Run("defaults to shared_key", func(t *testing.T) {
		cfg := &Config{}
		cfg.SetDefaults()
		require.NotNil(t, cfg.FileSettings.AzureAuthMode)
		require.NotNil(t, cfg.FileSettings.ExportAzureAuthMode)
		assert.Equal(t, AzureAuthModeSharedKey, *cfg.FileSettings.AzureAuthMode)
		assert.Equal(t, AzureAuthModeSharedKey, *cfg.FileSettings.ExportAzureAuthMode)
	})

	t.Run("default_credential is accepted", func(t *testing.T) {
		cfg := &Config{}
		cfg.SetDefaults()
		cfg.FileSettings.AzureAuthMode = NewPointer(AzureAuthModeDefaultCredential)
		cfg.FileSettings.ExportAzureAuthMode = NewPointer(AzureAuthModeDefaultCredential)

		assert.Nil(t, cfg.FileSettings.isValid())
	})

	t.Run("unknown primary mode is rejected", func(t *testing.T) {
		cfg := &Config{}
		cfg.SetDefaults()
		cfg.FileSettings.AzureAuthMode = NewPointer("oauth2")

		err := cfg.FileSettings.isValid()
		require.NotNil(t, err)
		assert.Equal(t, "model.config.is_valid.azure_auth_mode.app_error", err.Id)
	})

	t.Run("unknown export mode is rejected", func(t *testing.T) {
		cfg := &Config{}
		cfg.SetDefaults()
		cfg.FileSettings.ExportAzureAuthMode = NewPointer("oauth2")

		err := cfg.FileSettings.isValid()
		require.NotNil(t, err)
		assert.Equal(t, "model.config.is_valid.export_azure_auth_mode.app_error", err.Id)
	})
}

func TestFileSettingsExportDriverNameIsValid(t *testing.T) {
	for _, driverName := range []string{ImageDriverLocal, ImageDriverS3, ImageDriverAzure} {
		t.Run("valid "+driverName, func(t *testing.T) {
			cfg := &Config{}
			cfg.SetDefaults()
			cfg.FileSettings.ExportDriverName = NewPointer(driverName)
			if driverName == ImageDriverAzure {
				cfg.FileSettings.ExportAzureStorageAccount = NewPointer("acmemattermost")
			}

			require.Nil(t, cfg.FileSettings.isValid())
		})
	}

	t.Run("invalid", func(t *testing.T) {
		cfg := &Config{}
		cfg.SetDefaults()
		cfg.FileSettings.ExportDriverName = NewPointer("garbage")

		appErr := cfg.FileSettings.isValid()
		require.NotNil(t, appErr)
		require.Equal(t, "model.config.is_valid.export_file_driver.app_error", appErr.Id)
	})
}

func TestFileSettingsAzureCloudValidation(t *testing.T) {
	t.Run("unknown cloud values are rejected", func(t *testing.T) {
		cases := []struct {
			name         string
			configSetter func(*Config, *string)
			errID        string
		}{
			{"AzureCloud", func(cfg *Config, v *string) { cfg.FileSettings.AzureCloud = v }, "model.config.is_valid.azure_cloud.app_error"},
			{"ExportAzureCloud", func(cfg *Config, v *string) { cfg.FileSettings.ExportAzureCloud = v }, "model.config.is_valid.azure_cloud.app_error"},
		}
		for _, tc := range cases {
			t.Run(tc.name, func(t *testing.T) {
				cfg := &Config{}
				cfg.SetDefaults()
				tc.configSetter(cfg, NewPointer("not-a-real-cloud"))

				err := cfg.FileSettings.isValid()
				require.NotNil(t, err)
				assert.Equal(t, tc.errID, err.Id)
			})
		}
	})

	t.Run("custom cloud requires endpoint", func(t *testing.T) {
		cases := []struct {
			name        string
			cloudSetter func(*Config, *string)
			errID       string
		}{
			{"AzureCloud", func(cfg *Config, v *string) { cfg.FileSettings.AzureCloud = v }, "model.config.is_valid.azure_custom_endpoint.app_error"},
			{"ExportAzureCloud", func(cfg *Config, v *string) { cfg.FileSettings.ExportAzureCloud = v }, "model.config.is_valid.azure_custom_endpoint.app_error"},
		}
		for _, tc := range cases {
			t.Run(tc.name, func(t *testing.T) {
				cfg := &Config{}
				cfg.SetDefaults()
				tc.cloudSetter(cfg, NewPointer(AzureCloudCustom))

				err := cfg.FileSettings.isValid()
				require.NotNil(t, err)
				assert.Equal(t, tc.errID, err.Id)
			})
		}
	})

	t.Run("custom cloud with a valid endpoint passes validation", func(t *testing.T) {
		cases := []struct {
			name           string
			cloudSetter    func(*Config, *string)
			endpointSetter func(*Config, *string)
		}{
			{
				"AzureCloud",
				func(cfg *Config, v *string) { cfg.FileSettings.AzureCloud = v },
				func(cfg *Config, v *string) { cfg.FileSettings.AzureEndpoint = v },
			},
			{
				"ExportAzureCloud",
				func(cfg *Config, v *string) { cfg.FileSettings.ExportAzureCloud = v },
				func(cfg *Config, v *string) { cfg.FileSettings.ExportAzureEndpoint = v },
			},
		}
		for _, tc := range cases {
			t.Run(tc.name, func(t *testing.T) {
				cfg := &Config{}
				cfg.SetDefaults()
				tc.cloudSetter(cfg, NewPointer(AzureCloudCustom))
				tc.endpointSetter(cfg, NewPointer("https://account.blob.core.windows.net/"))

				err := cfg.FileSettings.isValid()
				require.Nil(t, err)
			})
		}
	})
}

func TestFileSettingsAzureStorageAccountValidation(t *testing.T) {
	// Managed clouds put the account name in the service hostname, so it must
	// match Azure's documented format.
	type accessors struct {
		driver  func(*Config, *string)
		cloud   func(*Config, *string)
		account func(*Config, *string)
	}
	variants := []struct {
		name string
		accessors
	}{
		{
			"upload",
			accessors{
				func(cfg *Config, v *string) { cfg.FileSettings.DriverName = v },
				func(cfg *Config, v *string) { cfg.FileSettings.AzureCloud = v },
				func(cfg *Config, v *string) { cfg.FileSettings.AzureStorageAccount = v },
			},
		},
		{
			"export",
			accessors{
				func(cfg *Config, v *string) { cfg.FileSettings.ExportDriverName = v },
				func(cfg *Config, v *string) { cfg.FileSettings.ExportAzureCloud = v },
				func(cfg *Config, v *string) { cfg.FileSettings.ExportAzureStorageAccount = v },
			},
		},
	}

	for _, variant := range variants {
		t.Run(variant.name, func(t *testing.T) {
			t.Run("malformed account name is rejected for commercial cloud", func(t *testing.T) {
				for _, bad := range []string{"", "ab", strings.Repeat("a", 25), "WithUppercase", "with-dash", "with.dot", "with/slash", "with#hash"} {
					cfg := &Config{}
					cfg.SetDefaults()
					variant.driver(cfg, NewPointer(ImageDriverAzure))
					variant.cloud(cfg, NewPointer(AzureCloudCommercial))
					variant.account(cfg, NewPointer(bad))

					err := cfg.FileSettings.isValid()
					require.NotNil(t, err, "expected %q to be rejected", bad)
					assert.Equal(t, "model.config.is_valid.azure_storage_account.app_error", err.Id)
				}
			})

			t.Run("valid account name passes for managed clouds", func(t *testing.T) {
				// Empty cloud is treated as commercial, so it is validated too.
				for _, cloud := range []string{AzureCloudCommercial, AzureCloudGovernment, ""} {
					cfg := &Config{}
					cfg.SetDefaults()
					variant.driver(cfg, NewPointer(ImageDriverAzure))
					variant.cloud(cfg, NewPointer(cloud))
					variant.account(cfg, NewPointer("acmemattermost"))

					err := cfg.FileSettings.isValid()
					require.Nil(t, err)
				}
			})

			t.Run("malformed account name is rejected for empty (commercial) cloud", func(t *testing.T) {
				cfg := &Config{}
				cfg.SetDefaults()
				variant.driver(cfg, NewPointer(ImageDriverAzure))
				variant.cloud(cfg, NewPointer(""))
				variant.account(cfg, NewPointer("with#hash"))

				err := cfg.FileSettings.isValid()
				require.NotNil(t, err)
				assert.Equal(t, "model.config.is_valid.azure_storage_account.app_error", err.Id)
			})

			t.Run("custom cloud skips account name validation", func(t *testing.T) {
				cfg := &Config{}
				cfg.SetDefaults()
				variant.driver(cfg, NewPointer(ImageDriverAzure))
				variant.cloud(cfg, NewPointer(AzureCloudCustom))
				variant.account(cfg, NewPointer("with#hash"))
				// Custom mode derives the host from the endpoint, not the account.
				if variant.name == "upload" {
					cfg.FileSettings.AzureEndpoint = NewPointer("https://blob.example.com/")
				} else {
					cfg.FileSettings.ExportAzureEndpoint = NewPointer("https://blob.example.com/")
				}

				err := cfg.FileSettings.isValid()
				require.Nil(t, err)
			})

			t.Run("non-azure driver skips account name validation", func(t *testing.T) {
				cfg := &Config{}
				cfg.SetDefaults()
				// DriverName stays at its default (local); the malformed Azure
				// account name must not block an unrelated driver's config.
				variant.cloud(cfg, NewPointer(AzureCloudCommercial))
				variant.account(cfg, NewPointer("with#hash"))

				err := cfg.FileSettings.isValid()
				require.Nil(t, err)
			})
		})
	}
}

func TestFileSettingsAzurePathPrefixTraversal(t *testing.T) {
	cases := []struct {
		name         string
		configSetter func(*Config, *string)
	}{
		{
			"AzurePathPrefix",
			func(cfg *Config, value *string) { cfg.FileSettings.AzurePathPrefix = value },
		},
		{
			"ExportAzurePathPrefix",
			func(cfg *Config, value *string) { cfg.FileSettings.ExportAzurePathPrefix = value },
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			cfg := &Config{}
			cfg.SetDefaults()
			tc.configSetter(cfg, NewPointer("../escape"))

			err := cfg.FileSettings.isValid()
			require.NotNil(t, err)
			assert.Equal(t, "model.config.is_valid.directory_traversal.app_error", err.Id)
		})
	}
}

func TestConfigDefaultSignatureAlgorithm(t *testing.T) {
	c1 := Config{}
	c1.SetDefaults()

	require.Equal(t, *c1.SamlSettings.SignatureAlgorithm, SamlSettingsDefaultSignatureAlgorithm)
	require.Equal(t, *c1.SamlSettings.CanonicalAlgorithm, SamlSettingsDefaultCanonicalAlgorithm)
}

func TestConfigOverwriteSignatureAlgorithm(t *testing.T) {
	const testAlgorithm = "FakeAlgorithm"
	c1 := Config{
		SamlSettings: SamlSettings{
			CanonicalAlgorithm: NewPointer(testAlgorithm),
			SignatureAlgorithm: NewPointer(testAlgorithm),
		},
	}

	c1.SetDefaults()

	require.Equal(t, *c1.SamlSettings.SignatureAlgorithm, testAlgorithm)
	require.Equal(t, *c1.SamlSettings.CanonicalAlgorithm, testAlgorithm)
}

func TestSamlSettingsVerifyAudienceDefaults(t *testing.T) {
	t.Run("fresh install defaults VerifyAudience to true", func(t *testing.T) {
		cfg := Config{}
		cfg.SetDefaults()
		require.NotNil(t, cfg.SamlSettings.VerifyAudience)
		assert.True(t, *cfg.SamlSettings.VerifyAudience)
	})

	t.Run("upgrade without SAML enabled defaults VerifyAudience to true", func(t *testing.T) {
		cfg := Config{
			ServiceSettings: ServiceSettings{
				SiteURL: new("https://example.com"),
			},
		}
		cfg.SetDefaults()
		require.NotNil(t, cfg.SamlSettings.VerifyAudience)
		assert.True(t, *cfg.SamlSettings.VerifyAudience)
	})

	t.Run("upgrade with SAML enabled defaults VerifyAudience to false", func(t *testing.T) {
		cfg := Config{
			ServiceSettings: ServiceSettings{
				SiteURL: new("https://example.com"),
			},
			SamlSettings: SamlSettings{
				Enable: new(true),
			},
		}
		cfg.SetDefaults()
		require.NotNil(t, cfg.SamlSettings.VerifyAudience)
		assert.False(t, *cfg.SamlSettings.VerifyAudience)
	})

	t.Run("explicit VerifyAudience is preserved regardless of SAML Enable", func(t *testing.T) {
		enabledCfg := Config{
			ServiceSettings: ServiceSettings{
				SiteURL: new("https://example.com"),
			},
			SamlSettings: SamlSettings{
				Enable:         new(true),
				VerifyAudience: new(true),
			},
		}
		enabledCfg.SetDefaults()
		require.NotNil(t, enabledCfg.SamlSettings.VerifyAudience)
		assert.True(t, *enabledCfg.SamlSettings.VerifyAudience)

		disabledCfg := Config{
			SamlSettings: SamlSettings{
				Enable:         new(false),
				VerifyAudience: new(false),
			},
		}
		disabledCfg.SetDefaults()
		require.NotNil(t, disabledCfg.SamlSettings.VerifyAudience)
		assert.False(t, *disabledCfg.SamlSettings.VerifyAudience)
	})

	t.Run("SamlSettings.SetDefaults keys off Enable", func(t *testing.T) {
		disabled := SamlSettings{}
		disabled.SetDefaults()
		require.NotNil(t, disabled.VerifyAudience)
		assert.True(t, *disabled.VerifyAudience)

		enabled := SamlSettings{Enable: new(true)}
		enabled.SetDefaults()
		require.NotNil(t, enabled.VerifyAudience)
		assert.False(t, *enabled.VerifyAudience)
	})
}
func TestConfigIsValidDefaultAlgorithms(t *testing.T) {
	c1 := Config{}
	c1.SetDefaults()

	*c1.SamlSettings.Enable = true
	*c1.SamlSettings.Verify = false
	*c1.SamlSettings.Encrypt = false

	*c1.SamlSettings.IdpURL = "http://test.url.com"
	*c1.SamlSettings.IdpDescriptorURL = "http://test.url.com"
	*c1.SamlSettings.IdpCertificateFile = "certificatefile"
	*c1.SamlSettings.ServiceProviderIdentifier = "http://test.url.com"
	*c1.SamlSettings.EmailAttribute = "Email"
	*c1.SamlSettings.UsernameAttribute = "Username"

	appErr := c1.SamlSettings.isValid()
	require.Nil(t, appErr)
}

func TestConfigServiceProviderDefault(t *testing.T) {
	c1 := &Config{
		SamlSettings: SamlSettings{
			Enable:             new(true),
			Verify:             new(false),
			Encrypt:            new(false),
			IdpURL:             new("http://test.url.com"),
			IdpDescriptorURL:   new("http://test2.url.com"),
			IdpCertificateFile: new("certificatefile"),
			EmailAttribute:     new("Email"),
			UsernameAttribute:  new("Username"),
		},
	}

	c1.SetDefaults()
	assert.Equal(t, *c1.SamlSettings.ServiceProviderIdentifier, *c1.SamlSettings.IdpDescriptorURL)

	appErr := c1.SamlSettings.isValid()
	require.Nil(t, appErr)
}

func TestConfigIsValidFakeAlgorithm(t *testing.T) {
	c1 := Config{}
	c1.SetDefaults()

	*c1.SamlSettings.Enable = true
	*c1.SamlSettings.Verify = false
	*c1.SamlSettings.Encrypt = false

	*c1.SamlSettings.IdpURL = "http://test.url.com"
	*c1.SamlSettings.IdpDescriptorURL = "http://test.url.com"
	*c1.SamlSettings.IdpMetadataURL = "http://test.url.com"
	*c1.SamlSettings.IdpCertificateFile = "certificatefile"
	*c1.SamlSettings.ServiceProviderIdentifier = "http://test.url.com"
	*c1.SamlSettings.EmailAttribute = "Email"
	*c1.SamlSettings.UsernameAttribute = "Username"

	temp := *c1.SamlSettings.CanonicalAlgorithm
	*c1.SamlSettings.CanonicalAlgorithm = "Fake Algorithm"
	appErr := c1.SamlSettings.isValid()
	require.NotNil(t, appErr)

	require.Equal(t, "model.config.is_valid.saml_canonical_algorithm.app_error", appErr.Message)
	*c1.SamlSettings.CanonicalAlgorithm = temp

	*c1.SamlSettings.SignatureAlgorithm = "Fake Algorithm"
	appErr = c1.SamlSettings.isValid()
	require.NotNil(t, appErr)

	require.Equal(t, "model.config.is_valid.saml_signature_algorithm.app_error", appErr.Message)
}

func TestConfigOverwriteGuestSettings(t *testing.T) {
	const attribute = "FakeAttributeName"
	c1 := Config{
		SamlSettings: SamlSettings{
			GuestAttribute: NewPointer(attribute),
		},
	}

	c1.SetDefaults()

	require.Equal(t, *c1.SamlSettings.GuestAttribute, attribute)
}

func TestConfigOverwriteAdminSettings(t *testing.T) {
	const attribute = "FakeAttributeName"
	c1 := Config{
		SamlSettings: SamlSettings{
			AdminAttribute: NewPointer(attribute),
		},
	}

	c1.SetDefaults()

	require.Equal(t, *c1.SamlSettings.AdminAttribute, attribute)
}

func TestConfigDefaultServiceSettingsExperimentalGroupUnreadChannels(t *testing.T) {
	c1 := Config{}
	c1.SetDefaults()

	require.Equal(t, *c1.ServiceSettings.ExperimentalGroupUnreadChannels, GroupUnreadChannelsDisabled)

	// This setting was briefly a boolean, so ensure that those values still work as expected
	c1 = Config{
		ServiceSettings: ServiceSettings{
			ExperimentalGroupUnreadChannels: new("1"),
		},
	}
	c1.SetDefaults()

	require.Equal(t, *c1.ServiceSettings.ExperimentalGroupUnreadChannels, GroupUnreadChannelsDefaultOn)

	c1 = Config{
		ServiceSettings: ServiceSettings{
			ExperimentalGroupUnreadChannels: new("0"),
		},
	}
	c1.SetDefaults()

	require.Equal(t, *c1.ServiceSettings.ExperimentalGroupUnreadChannels, GroupUnreadChannelsDisabled)
}

func TestConfigDefaultNPSPluginState(t *testing.T) {
	t.Run("should enable NPS plugin by default", func(t *testing.T) {
		c1 := Config{}
		c1.SetDefaults()

		assert.True(t, c1.PluginSettings.PluginStates["com.mattermost.nps"].Enable)
	})

	t.Run("should enable NPS plugin if diagnostics are enabled", func(t *testing.T) {
		c1 := Config{
			LogSettings: LogSettings{
				EnableDiagnostics: new(true),
			},
		}

		c1.SetDefaults()

		assert.True(t, c1.PluginSettings.PluginStates["com.mattermost.nps"].Enable)
	})

	t.Run("should not enable NPS plugin if diagnostics are disabled", func(t *testing.T) {
		c1 := Config{
			LogSettings: LogSettings{
				EnableDiagnostics: new(false),
			},
		}

		c1.SetDefaults()

		assert.False(t, c1.PluginSettings.PluginStates["com.mattermost.nps"].Enable)
	})

	t.Run("should not re-enable NPS plugin after it has been disabled", func(t *testing.T) {
		c1 := Config{
			PluginSettings: PluginSettings{
				PluginStates: map[string]*PluginState{
					"com.mattermost.nps": {
						Enable: false,
					},
				},
			},
		}

		c1.SetDefaults()

		assert.False(t, c1.PluginSettings.PluginStates["com.mattermost.nps"].Enable)
	})
}

func TestConfigDefaultMetricsPluginState(t *testing.T) {
	t.Run("should not enable metrics plugin by default", func(t *testing.T) {
		c1 := Config{}
		c1.SetDefaults()

		assert.NotContains(t, c1.PluginSettings.PluginStates, PluginIdMetrics)
	})

	t.Run("should enable metrics plugin once performance monitoring gets enabled", func(t *testing.T) {
		c1 := Config{}
		c1.SetDefaults()

		*c1.MetricsSettings.Enable = true
		c1.SetDefaults()

		require.Contains(t, c1.PluginSettings.PluginStates, PluginIdMetrics)
		assert.True(t, c1.PluginSettings.PluginStates[PluginIdMetrics].Enable)
	})

	t.Run("should enable metrics plugin if performance monitoring is enabled", func(t *testing.T) {
		c1 := Config{
			MetricsSettings: MetricsSettings{
				Enable: new(true),
			},
		}

		c1.SetDefaults()

		assert.True(t, c1.PluginSettings.PluginStates[PluginIdMetrics].Enable)
	})

	t.Run("should not re-enable metrics plugin after it has been disabled", func(t *testing.T) {
		c1 := Config{
			MetricsSettings: MetricsSettings{
				Enable: new(true),
			},
			PluginSettings: PluginSettings{
				PluginStates: map[string]*PluginState{
					PluginIdMetrics: {
						Enable: false,
					},
				},
			},
		}

		c1.SetDefaults()

		assert.False(t, c1.PluginSettings.PluginStates[PluginIdMetrics].Enable)
	})
}

func TestConfigDefaultChannelExportPluginState(t *testing.T) {
	t.Run("should not enable ChannelExport plugin by default", func(t *testing.T) {
		BuildEnterpriseReady = "true"
		c1 := Config{}
		c1.SetDefaults()

		assert.Nil(t, c1.PluginSettings.PluginStates["com.mattermost.plugin-channel-export"])
	})
}

func TestPluginSettingsSetDefaultsRemovesNilPluginStates(t *testing.T) {
	const arbitraryPluginID = "com.example.someplugin"
	const otherPluginID = "com.example.otherplugin"

	testCases := []struct {
		name   string
		states map[string]*PluginState
	}{
		{
			name:   "nil entry for an arbitrary plugin",
			states: map[string]*PluginState{arbitraryPluginID: nil},
		},
		{
			name:   "nil entry for the channel export plugin",
			states: map[string]*PluginState{"com.mattermost.plugin-channel-export": nil},
		},
		{
			name: "nil entry alongside non-nil entries",
			states: map[string]*PluginState{
				arbitraryPluginID: nil,
				otherPluginID:     {Enable: true},
			},
		},
		{
			name: "nil entries for built-in plugins",
			states: map[string]*PluginState{
				PluginIdNPS:       nil,
				PluginIdCalls:     nil,
				PluginIdPlaybooks: nil,
				PluginIdAI:        nil,
				arbitraryPluginID: nil,
			},
		},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			expected := map[string]PluginState{}
			for id, state := range tc.states {
				if state != nil {
					expected[id] = *state
				}
			}

			c := Config{}
			c.PluginSettings.PluginStates = tc.states
			c.SetDefaults()

			states := c.PluginSettings.PluginStates
			for id, state := range states {
				assert.NotNilf(t, state, "PluginStates[%q] must not be nil after SetDefaults", id)
			}

			for id, want := range expected {
				require.Contains(t, states, id)
				assert.Equal(t, want, *states[id])
			}

			_, present := states[arbitraryPluginID]
			assert.False(t, present, "nil entry for a non built-in plugin should be removed")
			_, present = states["com.mattermost.plugin-channel-export"]
			assert.False(t, present, "nil entry for the channel export plugin should be removed")

			require.NotNil(t, states[PluginIdNPS])
			assert.True(t, states[PluginIdNPS].Enable)
			require.NotNil(t, states[PluginIdCalls])
			assert.True(t, states[PluginIdCalls].Enable)
			require.NotNil(t, states[PluginIdPlaybooks])
			assert.True(t, states[PluginIdPlaybooks].Enable)
			require.NotNil(t, states[PluginIdAI])
			assert.True(t, states[PluginIdAI].Enable)
		})
	}
}

func TestTeamSettingsIsValidSiteNameEmpty(t *testing.T) {
	c1 := Config{}
	c1.SetDefaults()
	c1.TeamSettings.SiteName = new("")

	// should not fail if ts.SiteName is not set, defaults are used
	require.Nil(t, c1.TeamSettings.isValid())
}

func TestTeamSettingsMaxUsersAndChannelsPerTeam(t *testing.T) {
	t.Run("defaults to no limit", func(t *testing.T) {
		config := Config{}
		config.SetDefaults()

		require.Equal(t, 0, *config.TeamSettings.MaxUsersPerTeam)
		require.Equal(t, int64(0), *config.TeamSettings.MaxChannelsPerTeam)
		require.Nil(t, config.TeamSettings.isValid())
	})

	for name, testCase := range map[string]struct {
		value        int
		expectsError bool
	}{
		"zero means no limit": {value: 0},
		"positive":            {value: 50},
		"negative":            {value: -1, expectsError: true},
	} {
		t.Run(name, func(t *testing.T) {
			t.Run("MaxUsersPerTeam", func(t *testing.T) {
				config := Config{}
				config.SetDefaults()
				config.TeamSettings.MaxUsersPerTeam = new(testCase.value)

				appErr := config.TeamSettings.isValid()
				if testCase.expectsError {
					require.NotNil(t, appErr)
					require.Equal(t, "model.config.is_valid.max_users.app_error", appErr.Id)
				} else {
					require.Nil(t, appErr)
				}
			})

			t.Run("MaxChannelsPerTeam", func(t *testing.T) {
				config := Config{}
				config.SetDefaults()
				config.TeamSettings.MaxChannelsPerTeam = new(int64(testCase.value))

				appErr := config.TeamSettings.isValid()
				if testCase.expectsError {
					require.NotNil(t, appErr)
					require.Equal(t, "model.config.is_valid.max_channels.app_error", appErr.Id)
				} else {
					require.Nil(t, appErr)
				}
			})
		})
	}
}

func TestTeamSettingsLockProfileFieldsForEmailUsersIsValid(t *testing.T) {
	for name, testCase := range map[string]struct {
		value        string
		expectsError bool
	}{
		"none":              {value: TeamSettingsLockProfileFieldsNone},
		"name and username": {value: TeamSettingsLockProfileFieldsNameAndUsername},
		"all":               {value: TeamSettingsLockProfileFieldsAll},
		"invalid":           {value: "invalid", expectsError: true},
	} {
		t.Run(name, func(t *testing.T) {
			config := Config{}
			config.SetDefaults()
			config.TeamSettings.LockProfileFieldsForEmailUsers = new(testCase.value)

			if testCase.expectsError {
				require.NotNil(t, config.TeamSettings.isValid())
			} else {
				require.Nil(t, config.TeamSettings.isValid())
			}
		})
	}
}

func TestTeamSettingsDefaultJoinLeaveMessage(t *testing.T) {
	c1 := Config{}
	c1.SetDefaults()

	// should default to true
	require.Equal(t, new(true), c1.TeamSettings.EnableJoinLeaveMessageByDefault)
}

func TestMessageExportSettingsIsValidEnableExportNotSet(t *testing.T) {
	mes := &MessageExportSettings{}

	// should fail fast because mes.EnableExport is not set
	require.NotNil(t, mes.isValid())
}

func TestMessageExportSettingsIsValidEnableExportFalse(t *testing.T) {
	mes := &MessageExportSettings{
		EnableExport: new(false),
	}

	// should fail fast because message export isn't enabled
	require.Nil(t, mes.isValid())
}

func TestMessageExportSettingsIsValidExportFromTimestampInvalid(t *testing.T) {
	mes := &MessageExportSettings{
		EnableExport: new(true),
	}

	// should fail fast because export from timestamp isn't set
	require.NotNil(t, mes.isValid())

	mes.ExportFromTimestamp = new(int64(-1))

	// should fail fast because export from timestamp isn't valid
	require.NotNil(t, mes.isValid())

	mes.ExportFromTimestamp = new(GetMillis() + 10000)

	// should fail fast because export from timestamp is greater than current time
	require.NotNil(t, mes.isValid())
}

func TestMessageExportSettingsIsValidDailyRunTimeInvalid(t *testing.T) {
	mes := &MessageExportSettings{
		EnableExport:        new(true),
		ExportFromTimestamp: new(int64(0)),
	}

	// should fail fast because daily runtime isn't set
	require.NotNil(t, mes.isValid())

	mes.DailyRunTime = new("33:33:33")

	// should fail fast because daily runtime is invalid format
	require.NotNil(t, mes.isValid())
}

func TestMessageExportSettingsIsValidBatchSizeInvalid(t *testing.T) {
	mes := &MessageExportSettings{
		EnableExport:        new(true),
		ExportFromTimestamp: new(int64(0)),
		DailyRunTime:        new("15:04"),
	}

	// should fail fast because batch size isn't set
	require.NotNil(t, mes.isValid())
}

func TestMessageExportSettingsIsValidExportFormatInvalid(t *testing.T) {
	mes := &MessageExportSettings{
		EnableExport:        new(true),
		ExportFromTimestamp: new(int64(0)),
		DailyRunTime:        new("15:04"),
		BatchSize:           new(100),
	}

	// should fail fast because export format isn't set
	require.NotNil(t, mes.isValid())
}

func TestMessageExportSettingsIsValidGlobalRelayEmailAddressInvalid(t *testing.T) {
	mes := &MessageExportSettings{
		EnableExport:        new(true),
		ExportFormat:        new(ComplianceExportTypeGlobalrelay),
		ExportFromTimestamp: new(int64(0)),
		DailyRunTime:        new("15:04"),
		BatchSize:           new(100),
	}

	// should fail fast because global relay email address isn't set
	require.NotNil(t, mes.isValid())
}

func TestMessageExportSettingsIsValidActiance(t *testing.T) {
	mes := &MessageExportSettings{
		EnableExport:        new(true),
		ExportFormat:        new(ComplianceExportTypeActiance),
		ExportFromTimestamp: new(int64(0)),
		DailyRunTime:        new("15:04"),
		BatchSize:           new(100),
	}

	// should pass because everything is valid
	require.Nil(t, mes.isValid())
}

func TestMessageExportSettingsIsValidGlobalRelaySettingsMissing(t *testing.T) {
	mes := &MessageExportSettings{
		EnableExport:        new(true),
		ExportFormat:        new(ComplianceExportTypeGlobalrelay),
		ExportFromTimestamp: new(int64(0)),
		DailyRunTime:        new("15:04"),
		BatchSize:           new(100),
	}

	// should fail because globalrelay settings are missing
	require.NotNil(t, mes.isValid())
}

func TestMessageExportSettingsIsValidGlobalRelaySettingsInvalidCustomerType(t *testing.T) {
	mes := &MessageExportSettings{
		EnableExport:        new(true),
		ExportFormat:        new(ComplianceExportTypeGlobalrelay),
		ExportFromTimestamp: new(int64(0)),
		DailyRunTime:        new("15:04"),
		BatchSize:           new(100),
		GlobalRelaySettings: &GlobalRelayMessageExportSettings{
			CustomerType: new("Invalid"),
			EmailAddress: new("valid@mattermost.com"),
			SMTPUsername: new("SomeUsername"),
			SMTPPassword: new("SomePassword"),
		},
	}

	// should fail because customer type is invalid
	require.NotNil(t, mes.isValid())
}

// func TestMessageExportSettingsIsValidGlobalRelaySettingsInvalidEmailAddress(t *testing.T) {
func customRelaySettings(name, value string) *GlobalRelayMessageExportSettings {
	return &GlobalRelayMessageExportSettings{
		CustomerType:         new(GlobalrelayCustomerTypeCustom),
		EmailAddress:         new("valid@mattermost.com"),
		SMTPUsername:         new("SomeUsername"),
		SMTPPassword:         new("SomePassword"),
		CustomSMTPServerName: new("feeds.example.com"),
		CustomSMTPPort:       new("25"),
		CustomHeaderName:     new(name),
		CustomHeaderValue:    new(value),
	}
}

func customRelaySettingsWithPort(port string) *GlobalRelayMessageExportSettings {
	settings := customRelaySettings("", "")
	settings.CustomSMTPPort = new(port)
	return settings
}

func TestMessageExportSettingsGlobalRelaySettings(t *testing.T) {
	tests := []struct {
		name    string
		value   *GlobalRelayMessageExportSettings
		success bool
		errorId string
	}{
		{
			"Invalid email address",
			&GlobalRelayMessageExportSettings{
				CustomerType: new(GlobalrelayCustomerTypeA9),
				EmailAddress: new("invalidEmailAddress"),
				SMTPUsername: new("SomeUsername"),
				SMTPPassword: new("SomePassword"),
			},
			false,
			"",
		},
		{
			"Email address containing '@' but failing stricter validation",
			&GlobalRelayMessageExportSettings{
				CustomerType: new(GlobalrelayCustomerTypeA9),
				EmailAddress: new("notanemail@"),
				SMTPUsername: new("SomeUsername"),
				SMTPPassword: new("SomePassword"),
			},
			false,
			"model.config.is_valid.message_export.global_relay.email_address.app_error",
		},
		{
			"Custom SMTP port out of range",
			customRelaySettingsWithPort("65536"),
			false,
			"model.config.is_valid.message_export.global_relay.custom_smtp_port.app_error",
		},
		{
			"Custom SMTP port non-numeric",
			customRelaySettingsWithPort("not-a-port"),
			false,
			"model.config.is_valid.message_export.global_relay.custom_smtp_port.app_error",
		},
		{
			"Missing smtp username",
			&GlobalRelayMessageExportSettings{
				CustomerType: new(GlobalrelayCustomerTypeA10),
				EmailAddress: new("valid@mattermost.com"),
				SMTPPassword: new("SomePassword"),
			},
			false,
			"",
		},
		{
			"Invalid smtp username",
			&GlobalRelayMessageExportSettings{
				CustomerType: new(GlobalrelayCustomerTypeA10),
				EmailAddress: new("valid@mattermost.com"),
				SMTPUsername: new(""),
				SMTPPassword: new("SomePassword"),
			},
			false,
			"",
		},
		{
			"Invalid smtp password",
			&GlobalRelayMessageExportSettings{
				CustomerType: new(GlobalrelayCustomerTypeA10),
				EmailAddress: new("valid@mattermost.com"),
				SMTPUsername: new("SomeUsername"),
				SMTPPassword: new(""),
			},
			false,
			"",
		},
		{
			"Valid data",
			&GlobalRelayMessageExportSettings{
				CustomerType: new(GlobalrelayCustomerTypeA9),
				EmailAddress: new("valid@mattermost.com"),
				SMTPUsername: new("SomeUsername"),
				SMTPPassword: new("SomePassword"),
			},
			true,
			"",
		},
		{
			"A9 with only custom header name set is ignored",
			&GlobalRelayMessageExportSettings{
				CustomerType:     new(GlobalrelayCustomerTypeA9),
				EmailAddress:     new("valid@mattermost.com"),
				SMTPUsername:     new("SomeUsername"),
				SMTPPassword:     new("SomePassword"),
				CustomHeaderName: new("X-Custom"),
			},
			true,
			"",
		},
		{
			"Valid custom header",
			customRelaySettings("X-ProofpointArchiveMediaType", "Message"),
			true,
			"",
		},
		{
			"Custom header name with CRLF",
			customRelaySettings("X-Custom\r\nInjected", "Message"),
			false,
			"model.config.is_valid.message_export.global_relay.custom_header_name.app_error",
		},
		{
			"Custom header value with CRLF",
			customRelaySettings("X-Custom", "Message\r\nInjected: evil"),
			false,
			"model.config.is_valid.message_export.global_relay.custom_header_value.app_error",
		},
		{
			"Custom header name with invalid character",
			customRelaySettings("X-Custom:Header", "Message"),
			false,
			"model.config.is_valid.message_export.global_relay.custom_header_name.app_error",
		},
		{
			"Custom header name with a space",
			customRelaySettings("X Custom", "Message"),
			false,
			"model.config.is_valid.message_export.global_relay.custom_header_name.app_error",
		},
		{
			"Custom header value may contain spaces and colons",
			customRelaySettings("X-Custom", "some value: with punctuation"),
			true,
			"",
		},
		{
			"Custom header name set without a value",
			customRelaySettings("X-Custom", ""),
			false,
			"model.config.is_valid.message_export.global_relay.custom_header_incomplete.app_error",
		},
		{
			"Custom header value set without a name",
			customRelaySettings("", "Message"),
			false,
			"model.config.is_valid.message_export.global_relay.custom_header_incomplete.app_error",
		},
		{
			"Custom header both empty",
			customRelaySettings("", ""),
			true,
			"",
		},
		{
			"Custom header value may contain non-ASCII",
			customRelaySettings("X-Custom", "Café Meeting"),
			true,
			"",
		},
		{
			"Custom header name with a non-token character",
			customRelaySettings("X-Custom(Foo)", "Message"),
			false,
			"model.config.is_valid.message_export.global_relay.custom_header_name.app_error",
		},
		{
			"Custom header name reserved: From",
			customRelaySettings("From", "attacker@example.com"),
			false,
			"model.config.is_valid.message_export.global_relay.custom_header_reserved.app_error",
		},
		{
			"Custom header name reserved: to (case-insensitive)",
			customRelaySettings("to", "attacker@example.com"),
			false,
			"model.config.is_valid.message_export.global_relay.custom_header_reserved.app_error",
		},
		{
			"Custom header name reserved: X-GlobalRelay-MsgType",
			customRelaySettings(GlobalRelayMsgTypeHeader, "NotMattermost"),
			false,
			"model.config.is_valid.message_export.global_relay.custom_header_reserved.app_error",
		},
		{
			"Custom header name reserved: Content-Type",
			customRelaySettings("Content-Type", "text/plain"),
			false,
			"model.config.is_valid.message_export.global_relay.custom_header_reserved.app_error",
		},
		{
			"Custom header name reserved: mixed-case fRoM",
			customRelaySettings("fRoM", "attacker@example.com"),
			false,
			"model.config.is_valid.message_export.global_relay.custom_header_reserved.app_error",
		},
		{
			"Custom header name reserved: mixed-case x-globalrelay-MSGTYPE",
			customRelaySettings("x-globalrelay-MSGTYPE", "NotMattermost"),
			false,
			"model.config.is_valid.message_export.global_relay.custom_header_reserved.app_error",
		},
		{
			"Custom header value is whitespace-only",
			customRelaySettings("X-Custom", "   "),
			false,
			"model.config.is_valid.message_export.global_relay.custom_header_incomplete.app_error",
		},
		{
			"Empty sender address is valid",
			&GlobalRelayMessageExportSettings{
				CustomerType:  new(GlobalrelayCustomerTypeA9),
				EmailAddress:  new("valid@mattermost.com"),
				SMTPUsername:  new("SomeUsername"),
				SMTPPassword:  new("SomePassword"),
				SenderAddress: new(""),
			},
			true,
			"",
		},
		{
			"Valid sender address",
			&GlobalRelayMessageExportSettings{
				CustomerType:  new(GlobalrelayCustomerTypeA9),
				EmailAddress:  new("valid@mattermost.com"),
				SMTPUsername:  new("SomeUsername"),
				SMTPPassword:  new("SomePassword"),
				SenderAddress: new("compliance-export@mattermost.com"),
			},
			true,
			"",
		},
		{
			"Invalid sender address",
			&GlobalRelayMessageExportSettings{
				CustomerType:  new(GlobalrelayCustomerTypeA9),
				EmailAddress:  new("valid@mattermost.com"),
				SMTPUsername:  new("SomeUsername"),
				SMTPPassword:  new("SomePassword"),
				SenderAddress: new("not-an-email"),
			},
			false,
			"model.config.is_valid.message_export.global_relay.sender_address.app_error",
		},
		{
			"Sender address with multiple at-signs",
			&GlobalRelayMessageExportSettings{
				CustomerType:  new(GlobalrelayCustomerTypeA9),
				EmailAddress:  new("valid@mattermost.com"),
				SMTPUsername:  new("SomeUsername"),
				SMTPPassword:  new("SomePassword"),
				SenderAddress: new("invalid@@mattermost.com"),
			},
			false,
			"model.config.is_valid.message_export.global_relay.sender_address.app_error",
		},
		{
			"Sender address with trailing at-sign",
			&GlobalRelayMessageExportSettings{
				CustomerType:  new(GlobalrelayCustomerTypeA9),
				EmailAddress:  new("valid@mattermost.com"),
				SMTPUsername:  new("SomeUsername"),
				SMTPPassword:  new("SomePassword"),
				SenderAddress: new("sender@"),
			},
			false,
			"model.config.is_valid.message_export.global_relay.sender_address.app_error",
		},
		{
			"Sender address with surrounding whitespace",
			&GlobalRelayMessageExportSettings{
				CustomerType:  new(GlobalrelayCustomerTypeA9),
				EmailAddress:  new("valid@mattermost.com"),
				SMTPUsername:  new("SomeUsername"),
				SMTPPassword:  new("SomePassword"),
				SenderAddress: new(" compliance-export@mattermost.com "),
			},
			false,
			"model.config.is_valid.message_export.global_relay.sender_address.app_error",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			mes := &MessageExportSettings{
				EnableExport:        new(true),
				ExportFormat:        new(ComplianceExportTypeGlobalrelay),
				ExportFromTimestamp: new(int64(0)),
				DailyRunTime:        new("15:04"),
				BatchSize:           new(100),
				GlobalRelaySettings: tt.value,
			}

			if tt.success {
				require.Nil(t, mes.isValid())
			} else {
				appErr := mes.isValid()
				require.NotNil(t, appErr)
				if tt.errorId != "" {
					require.Equal(t, tt.errorId, appErr.Id)
				}
			}
		})
	}
}

func TestMessageExportSetDefaults(t *testing.T) {
	mes := &MessageExportSettings{}
	mes.SetDefaults()

	require.False(t, *mes.EnableExport)
	require.Equal(t, "01:00", *mes.DailyRunTime)
	require.Equal(t, int64(0), *mes.ExportFromTimestamp)
	require.Equal(t, 10000, *mes.BatchSize)
	require.Equal(t, ComplianceExportTypeActiance, *mes.ExportFormat)
}

func TestGlobalRelayMessageExportSetDefaultsCustomHeader(t *testing.T) {
	grs := &GlobalRelayMessageExportSettings{}
	grs.SetDefaults()

	require.Equal(t, "", *grs.CustomHeaderName)
	require.Equal(t, "", *grs.CustomHeaderValue)
	require.Equal(t, "", *grs.SenderAddress)
}

func TestMessageExportSettingsGlobalRelayZipSenderAddress(t *testing.T) {
	mes := &MessageExportSettings{
		EnableExport:        new(true),
		ExportFormat:        new(ComplianceExportTypeGlobalrelayZip),
		ExportFromTimestamp: new(int64(0)),
		DailyRunTime:        new("15:04"),
		BatchSize:           new(100),
		GlobalRelaySettings: &GlobalRelayMessageExportSettings{
			CustomerType:  new(GlobalrelayCustomerTypeA9),
			SenderAddress: new("not-an-email"),
		},
	}

	appErr := mes.isValid()
	require.NotNil(t, appErr)
	require.Equal(t, "model.config.is_valid.message_export.global_relay.sender_address.app_error", appErr.Id)
}

func TestMessageExportSettingsGlobalRelayZipCustomHeader(t *testing.T) {
	mes := &MessageExportSettings{
		EnableExport:        new(true),
		ExportFormat:        new(ComplianceExportTypeGlobalrelayZip),
		ExportFromTimestamp: new(int64(0)),
		DailyRunTime:        new("15:04"),
		BatchSize:           new(100),
		GlobalRelaySettings: &GlobalRelayMessageExportSettings{
			CustomerType:      new(GlobalrelayCustomerTypeCustom),
			CustomHeaderName:  new("X-Custom\r\nInjected"),
			CustomHeaderValue: new("Message"),
		},
	}

	appErr := mes.isValid()
	require.NotNil(t, appErr)
	require.Equal(t, "model.config.is_valid.message_export.global_relay.custom_header_name.app_error", appErr.Id)
}

func TestMessageExportSetDefaultsExportEnabledExportFromTimestampNil(t *testing.T) {
	// Test retained as protection against regression of MM-13185
	mes := &MessageExportSettings{
		EnableExport: new(true),
	}
	mes.SetDefaults()

	require.True(t, *mes.EnableExport)
	require.Equal(t, "01:00", *mes.DailyRunTime)
	require.Equal(t, int64(0), *mes.ExportFromTimestamp)
	require.True(t, *mes.ExportFromTimestamp <= GetMillis())
	require.Equal(t, 10000, *mes.BatchSize)
}

func TestMessageExportSetDefaultsExportEnabledExportFromTimestampZero(t *testing.T) {
	// Test retained as protection against regression of MM-13185
	mes := &MessageExportSettings{
		EnableExport:        new(true),
		ExportFromTimestamp: new(int64(0)),
	}
	mes.SetDefaults()

	require.True(t, *mes.EnableExport)
	require.Equal(t, "01:00", *mes.DailyRunTime)
	require.Equal(t, int64(0), *mes.ExportFromTimestamp)
	require.True(t, *mes.ExportFromTimestamp <= GetMillis())
	require.Equal(t, 10000, *mes.BatchSize)
}

func TestMessageExportSetDefaultsExportEnabledExportFromTimestampNonZero(t *testing.T) {
	mes := &MessageExportSettings{
		EnableExport:        new(true),
		ExportFromTimestamp: new(int64(12345)),
	}
	mes.SetDefaults()

	require.True(t, *mes.EnableExport)
	require.Equal(t, "01:00", *mes.DailyRunTime)
	require.Equal(t, int64(12345), *mes.ExportFromTimestamp)
	require.Equal(t, 10000, *mes.BatchSize)
}

func TestMessageExportSetDefaultsExportDisabledExportFromTimestampNil(t *testing.T) {
	mes := &MessageExportSettings{
		EnableExport: new(false),
	}
	mes.SetDefaults()

	require.False(t, *mes.EnableExport)
	require.Equal(t, "01:00", *mes.DailyRunTime)
	require.Equal(t, int64(0), *mes.ExportFromTimestamp)
	require.Equal(t, 10000, *mes.BatchSize)
}

func TestMessageExportSetDefaultsExportDisabledExportFromTimestampZero(t *testing.T) {
	mes := &MessageExportSettings{
		EnableExport:        new(false),
		ExportFromTimestamp: new(int64(0)),
	}
	mes.SetDefaults()

	require.False(t, *mes.EnableExport)
	require.Equal(t, "01:00", *mes.DailyRunTime)
	require.Equal(t, int64(0), *mes.ExportFromTimestamp)
	require.Equal(t, 10000, *mes.BatchSize)
}

func TestMessageExportSetDefaultsExportDisabledExportFromTimestampNonZero(t *testing.T) {
	// Test retained as protection against regression of MM-13185
	mes := &MessageExportSettings{
		EnableExport:        new(false),
		ExportFromTimestamp: new(int64(12345)),
	}
	mes.SetDefaults()

	require.False(t, *mes.EnableExport)
	require.Equal(t, "01:00", *mes.DailyRunTime)
	require.Equal(t, int64(12345), *mes.ExportFromTimestamp)
	require.Equal(t, 10000, *mes.BatchSize)
}

func TestDisplaySettingsIsValidCustomURLSchemes(t *testing.T) {
	tests := []struct {
		name  string
		value []string
		valid bool
	}{
		{
			name:  "empty",
			value: []string{},
			valid: true,
		},
		{
			name:  "custom protocol",
			value: []string{"steam"},
			valid: true,
		},
		{
			name:  "multiple custom protocols",
			value: []string{"bitcoin", "rss", "redis"},
			valid: true,
		},
		{
			name:  "containing numbers",
			value: []string{"ut2004", "ts3server", "h323"},
			valid: true,
		},
		{
			name:  "containing period",
			value: []string{"iris.beep"},
			valid: true,
		},
		{
			name:  "containing hyphen",
			value: []string{"ms-excel"},
			valid: true,
		},
		{
			name:  "containing plus",
			value: []string{"coap+tcp", "coap+ws"},
			valid: true,
		},
		{
			name:  "starting with number",
			value: []string{"4four"},
			valid: false,
		},
		{
			name:  "starting with period",
			value: []string{"data", ".dot"},
			valid: false,
		},
		{
			name:  "starting with hyphen",
			value: []string{"-hyphen", "dns"},
			valid: false,
		},
		{
			name:  "invalid symbols",
			value: []string{"!!fun!!"},
			valid: false,
		},
		{
			name:  "invalid letters",
			value: []string{"école"},
			valid: false,
		},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			ds := &DisplaySettings{}
			ds.SetDefaults()

			ds.CustomURLSchemes = test.value

			if appErr := ds.isValid(); appErr != nil && test.valid {
				t.Error("Expected CustomURLSchemes to be valid but got error:", appErr)
			} else if appErr == nil && !test.valid {
				t.Error("Expected CustomURLSchemes to be invalid but got no error")
			}
		})
	}
}

func TestListenAddressIsValidated(t *testing.T) {
	testValues := map[string]bool{
		":8065":                true,
		":9917":                true,
		"0.0.0.0:9917":         true,
		"[2001:db8::68]:9918":  true,
		"[::1]:8065":           true,
		"localhost:8065":       true,
		"test.com:8065":        true,
		":0":                   true,
		":33147":               true,
		"123:8065":             false,
		"[::1]:99999":          false,
		"[::1]:-1":             false,
		"[::1]:8065a":          false,
		"0.0.0:9917":           false,
		"0.0.0.0:9917/":        false,
		"0..0.0:9917/":         false,
		"0.0.0222.0:9917/":     false,
		"http://0.0.0.0:9917/": false,
		"http://0.0.0.0:9917":  false,
		"8065":                 false,
		"[2001:db8::68]":       false,
	}

	for key, expected := range testValues {
		ss := &ServiceSettings{
			ListenAddress: new(key),
		}
		ss.SetDefaults(true)
		if expected {
			require.Nil(t, ss.isValid(), fmt.Sprintf("Got an error from '%v'.", key))
		} else {
			appErr := ss.isValid()
			require.NotNil(t, appErr, fmt.Sprintf("Expected '%v' to throw an error.", key))
			require.Equal(t, "model.config.is_valid.listen_address.app_error", appErr.Message)
		}
	}
}

func TestProbeListenAddressIsValidated(t *testing.T) {
	for _, addr := range []string{"", ":8088", "0.0.0.0:8088", "[::]:8088"} {
		ss := &ServiceSettings{
			ListenAddress:      new(":8065"),
			ProbeListenAddress: new(addr),
		}
		ss.SetDefaults(true)
		require.Nil(t, ss.isValid(), fmt.Sprintf("expected %q to be valid", addr))
		require.NotNil(t, ss.ProbeListenAddress)
	}

	for _, addr := range []string{"   ", ":8088 ", " :8088", "8088", "127.0.0.1", "http://127.0.0.1:8088"} {
		ss := &ServiceSettings{
			ListenAddress:      new(":8065"),
			ProbeListenAddress: new(addr),
		}
		ss.SetDefaults(true)
		appErr := ss.isValid()
		require.NotNil(t, appErr, fmt.Sprintf("expected %q to be invalid", addr))
		require.Equal(t, "model.config.is_valid.listen_address.app_error", appErr.Message)
	}

	ss := &ServiceSettings{ListenAddress: new(":8065")}
	ss.SetDefaults(true)
	require.Equal(t, "", *ss.ProbeListenAddress)
	require.Nil(t, ss.isValid())

	// Ephemeral :0 addresses do not collide.
	ssZero := &ServiceSettings{
		ListenAddress:      new("127.0.0.1:0"),
		ProbeListenAddress: new("127.0.0.1:0"),
	}
	ssZero.SetDefaults(true)
	require.Nil(t, ssZero.isValid())

	// Colliding with ListenAddress is rejected, including zero-padded ports.
	for _, probeAddr := range []string{":8065", ":08065"} {
		ssCollide := &ServiceSettings{
			ListenAddress:      new(":8065"),
			ProbeListenAddress: new(probeAddr),
		}
		ssCollide.SetDefaults(true)
		appErr := ssCollide.isValid()
		require.NotNil(t, appErr, fmt.Sprintf("expected %q to collide with :8065", probeAddr))
		require.Equal(t, "model.config.is_valid.listen_address.app_error", appErr.Message)
	}

	// Colliding with MetricsSettings.ListenAddress is rejected only when metrics are enabled.
	cfg := &Config{}
	cfg.SetDefaults()
	*cfg.ServiceSettings.ProbeListenAddress = ":8067"
	*cfg.MetricsSettings.ListenAddress = ":8067"
	*cfg.MetricsSettings.Enable = false
	require.Nil(t, cfg.IsValid())

	*cfg.MetricsSettings.Enable = true
	appErr := cfg.IsValid()
	require.NotNil(t, appErr)
	require.Equal(t, "model.config.is_valid.listen_address.app_error", appErr.Message)
}

func TestImageProxySettingsSetDefaults(t *testing.T) {
	t.Run("default settings", func(t *testing.T) {
		ips := ImageProxySettings{}
		ips.SetDefaults()

		assert.Equal(t, false, *ips.Enable)
		assert.Equal(t, ImageProxyTypeLocal, *ips.ImageProxyType)
	})
}

func TestImageProxySettingsIsValid(t *testing.T) {
	for _, test := range []struct {
		Name           string
		Enable         bool
		ImageProxyType string
		ExpectError    bool
	}{
		{
			Name:        "disabled",
			Enable:      false,
			ExpectError: false,
		},
		{
			Name:           "disabled with bad values",
			Enable:         false,
			ImageProxyType: "garbage",
			ExpectError:    false,
		},
		{
			Name:           "atmos/camo, disabled",
			Enable:         false,
			ImageProxyType: ImageProxyTypeLegacyAtmosCamo,
			ExpectError:    false,
		},
		{
			Name:           "atmos/camo, enabled",
			Enable:         true,
			ImageProxyType: ImageProxyTypeLegacyAtmosCamo,
			ExpectError:    true,
		},
		{
			Name:           "missing type",
			Enable:         true,
			ImageProxyType: "",
			ExpectError:    true,
		},
		{
			Name:           "local",
			Enable:         true,
			ImageProxyType: "local",
			ExpectError:    false,
		},
	} {
		t.Run(test.Name, func(t *testing.T) {
			ips := &ImageProxySettings{
				Enable:         &test.Enable,
				ImageProxyType: &test.ImageProxyType,
			}

			appErr := ips.isValid()
			if test.ExpectError {
				assert.NotNil(t, appErr)
			} else {
				assert.Nil(t, appErr)
			}
		})
	}
}

func TestSSOSettingsIsValid(t *testing.T) {
	for _, test := range []struct {
		Name             string
		AdditionalScopes *string
		ExpectError      bool
	}{
		{Name: "unset", AdditionalScopes: nil},
		{Name: "empty", AdditionalScopes: new("")},
		{Name: "one scope", AdditionalScopes: new("groups")},
		{Name: "several scopes, extra spaces", AdditionalScopes: new(" groups  offline_access api://mattermost/read ")},
		{Name: "every allowed character", AdditionalScopes: new("!#[]~")},
		{Name: "double quote", AdditionalScopes: new(`gro"ups`), ExpectError: true},
		{Name: "backslash", AdditionalScopes: new(`gro\ups`), ExpectError: true},
		{Name: "tab separator", AdditionalScopes: new("groups\tprofile"), ExpectError: true},
		{Name: "newline", AdditionalScopes: new("groups\nprofile"), ExpectError: true},
		{Name: "non-ASCII", AdditionalScopes: new("gruppé"), ExpectError: true},
		{Name: "at the length limit", AdditionalScopes: new(strings.Repeat("a", SSOSettingsAdditionalScopesMaxLength))},
		{Name: "over the length limit", AdditionalScopes: new(strings.Repeat("a", SSOSettingsAdditionalScopesMaxLength+1)), ExpectError: true},
	} {
		t.Run(test.Name, func(t *testing.T) {
			settings := SSOSettings{AdditionalScopes: test.AdditionalScopes}
			appErr := settings.isValid()
			if test.ExpectError {
				require.NotNil(t, appErr)
				assert.Equal(t, "model.config.is_valid.sso_additional_scopes.app_error", appErr.Id)
			} else {
				require.Nil(t, appErr)
			}
		})
	}

	t.Run("Config.IsValid validates the OpenID Connect settings", func(t *testing.T) {
		c := Config{}
		c.SetDefaults()
		require.Equal(t, "", *c.OpenIdSettings.AdditionalScopes)
		require.Nil(t, c.IsValid())

		c.OpenIdSettings.AdditionalScopes = new("bad\"scope")
		appErr := c.IsValid()
		require.NotNil(t, appErr)
		assert.Equal(t, "model.config.is_valid.sso_additional_scopes.app_error", appErr.Id)
	})
}

func TestJoinOAuthScopes(t *testing.T) {
	assert.Equal(t, "", JoinOAuthScopes())
	assert.Equal(t, "", JoinOAuthScopes("", "  "))
	assert.Equal(t, "profile openid email", JoinOAuthScopes("profile openid email", ""))
	assert.Equal(t, "profile openid email groups", JoinOAuthScopes("profile openid email", "groups"))
	assert.Equal(t, "profile openid email groups offline_access", JoinOAuthScopes("profile  openid email", " groups openid  offline_access groups"), "duplicates dropped, first appearance kept")
}

func TestLdapSettingsIsValid(t *testing.T) {
	for _, test := range []struct {
		Name         string
		LdapSettings LdapSettings
		ExpectError  bool
	}{
		{
			Name: "disabled",
			LdapSettings: LdapSettings{
				Enable: new(false),
			},
			ExpectError: false,
		},
		{
			Name: "invalid LDAP port with LDAP disabled",
			LdapSettings: LdapSettings{
				Enable:   new(false),
				LdapPort: new(0),
			},
			ExpectError: false,
		},
		{
			Name: "invalid LDAP query timeout with LDAP disabled",
			LdapSettings: LdapSettings{
				Enable:       new(false),
				QueryTimeout: new(0),
			},
			ExpectError: false,
		},
		{
			Name: "invalid LDAP port",
			LdapSettings: LdapSettings{
				Enable:            new(true),
				LdapServer:        new("server"),
				BaseDN:            new("basedn"),
				EmailAttribute:    new("email"),
				UsernameAttribute: new("username"),
				IdAttribute:       new("id"),
				LoginIdAttribute:  new("loginid"),
				LdapPort:          new(65536),
			},
			ExpectError: true,
		},
		{
			Name: "invalid LDAP port with only sync enabled",
			LdapSettings: LdapSettings{
				Enable:     new(false),
				EnableSync: new(true),
				LdapPort:   new(0),
			},
			ExpectError: true,
		},
		{
			Name: "invalid LDAP query timeout",
			LdapSettings: LdapSettings{
				Enable:            new(true),
				LdapServer:        new("server"),
				BaseDN:            new("basedn"),
				EmailAttribute:    new("email"),
				UsernameAttribute: new("username"),
				IdAttribute:       new("id"),
				LoginIdAttribute:  new("loginid"),
				QueryTimeout:      new(0),
			},
			ExpectError: true,
		},
		{
			Name: "missing server",
			LdapSettings: LdapSettings{
				Enable:            new(true),
				LdapServer:        new(""),
				BaseDN:            new("basedn"),
				EmailAttribute:    new("email"),
				UsernameAttribute: new("username"),
				IdAttribute:       new("id"),
				LoginIdAttribute:  new("loginid"),
				UserFilter:        new(""),
			},
			ExpectError: true,
		},
		{
			Name: "empty user filter",
			LdapSettings: LdapSettings{
				Enable:            new(true),
				LdapServer:        new("server"),
				BaseDN:            new("basedn"),
				EmailAttribute:    new("email"),
				UsernameAttribute: new("username"),
				IdAttribute:       new("id"),
				LoginIdAttribute:  new("loginid"),
				UserFilter:        new(""),
			},
			ExpectError: false,
		},
		{
			Name: "valid user filter #1",
			LdapSettings: LdapSettings{
				Enable:            new(true),
				LdapServer:        new("server"),
				BaseDN:            new("basedn"),
				EmailAttribute:    new("email"),
				UsernameAttribute: new("username"),
				IdAttribute:       new("id"),
				LoginIdAttribute:  new("loginid"),
				UserFilter:        new("(property=value)"),
			},
			ExpectError: false,
		},
		{
			Name: "invalid user filter #1",
			LdapSettings: LdapSettings{
				Enable:            new(true),
				LdapServer:        new("server"),
				BaseDN:            new("basedn"),
				EmailAttribute:    new("email"),
				UsernameAttribute: new("username"),
				IdAttribute:       new("id"),
				LoginIdAttribute:  new("loginid"),
				UserFilter:        new("("),
			},
			ExpectError: true,
		},
		{
			Name: "invalid user filter #2",
			LdapSettings: LdapSettings{
				Enable:            new(true),
				LdapServer:        new("server"),
				BaseDN:            new("basedn"),
				EmailAttribute:    new("email"),
				UsernameAttribute: new("username"),
				IdAttribute:       new("id"),
				LoginIdAttribute:  new("loginid"),
				UserFilter:        new("()"),
			},
			ExpectError: true,
		},
		{
			Name: "valid user filter #2",
			LdapSettings: LdapSettings{
				Enable:            new(true),
				LdapServer:        new("server"),
				BaseDN:            new("basedn"),
				EmailAttribute:    new("email"),
				UsernameAttribute: new("username"),
				IdAttribute:       new("id"),
				LoginIdAttribute:  new("loginid"),
				UserFilter:        new("(&(property=value)(otherthing=othervalue))"),
			},
			ExpectError: false,
		},
		{
			Name: "valid user filter #3",
			LdapSettings: LdapSettings{
				Enable:            new(true),
				LdapServer:        new("server"),
				BaseDN:            new("basedn"),
				EmailAttribute:    new("email"),
				UsernameAttribute: new("username"),
				IdAttribute:       new("id"),
				LoginIdAttribute:  new("loginid"),
				UserFilter:        new("(&(property=value)(|(otherthing=othervalue)(other=thing)))"),
			},
			ExpectError: false,
		},
		{
			Name: "invalid user filter #3",
			LdapSettings: LdapSettings{
				Enable:            new(true),
				LdapServer:        new("server"),
				BaseDN:            new("basedn"),
				EmailAttribute:    new("email"),
				UsernameAttribute: new("username"),
				IdAttribute:       new("id"),
				LoginIdAttribute:  new("loginid"),
				UserFilter:        new("(&(property=value)(|(otherthing=othervalue)(other=thing))"),
			},
			ExpectError: true,
		},
		{
			Name: "invalid user filter #4",
			LdapSettings: LdapSettings{
				Enable:            new(true),
				LdapServer:        new("server"),
				BaseDN:            new("basedn"),
				EmailAttribute:    new("email"),
				UsernameAttribute: new("username"),
				IdAttribute:       new("id"),
				LoginIdAttribute:  new("loginid"),
				UserFilter:        new("(&(property=value)((otherthing=othervalue)(other=thing)))"),
			},
			ExpectError: true,
		},

		{
			Name: "valid guest filter #1",
			LdapSettings: LdapSettings{
				Enable:            new(true),
				LdapServer:        new("server"),
				BaseDN:            new("basedn"),
				EmailAttribute:    new("email"),
				UsernameAttribute: new("username"),
				IdAttribute:       new("id"),
				LoginIdAttribute:  new("loginid"),
				GuestFilter:       new("(property=value)"),
			},
			ExpectError: false,
		},
		{
			Name: "invalid guest filter #1",
			LdapSettings: LdapSettings{
				Enable:            new(true),
				LdapServer:        new("server"),
				BaseDN:            new("basedn"),
				EmailAttribute:    new("email"),
				UsernameAttribute: new("username"),
				IdAttribute:       new("id"),
				LoginIdAttribute:  new("loginid"),
				GuestFilter:       new("("),
			},
			ExpectError: true,
		},
		{
			Name: "invalid guest filter #2",
			LdapSettings: LdapSettings{
				Enable:            new(true),
				LdapServer:        new("server"),
				BaseDN:            new("basedn"),
				EmailAttribute:    new("email"),
				UsernameAttribute: new("username"),
				IdAttribute:       new("id"),
				LoginIdAttribute:  new("loginid"),
				GuestFilter:       new("()"),
			},
			ExpectError: true,
		},
		{
			Name: "valid guest filter #2",
			LdapSettings: LdapSettings{
				Enable:            new(true),
				LdapServer:        new("server"),
				BaseDN:            new("basedn"),
				EmailAttribute:    new("email"),
				UsernameAttribute: new("username"),
				IdAttribute:       new("id"),
				LoginIdAttribute:  new("loginid"),
				GuestFilter:       new("(&(property=value)(otherthing=othervalue))"),
			},
			ExpectError: false,
		},
		{
			Name: "valid guest filter #3",
			LdapSettings: LdapSettings{
				Enable:            new(true),
				LdapServer:        new("server"),
				BaseDN:            new("basedn"),
				EmailAttribute:    new("email"),
				UsernameAttribute: new("username"),
				IdAttribute:       new("id"),
				LoginIdAttribute:  new("loginid"),
				GuestFilter:       new("(&(property=value)(|(otherthing=othervalue)(other=thing)))"),
			},
			ExpectError: false,
		},
		{
			Name: "invalid guest filter #3",
			LdapSettings: LdapSettings{
				Enable:            new(true),
				LdapServer:        new("server"),
				BaseDN:            new("basedn"),
				EmailAttribute:    new("email"),
				UsernameAttribute: new("username"),
				IdAttribute:       new("id"),
				LoginIdAttribute:  new("loginid"),
				GuestFilter:       new("(&(property=value)(|(otherthing=othervalue)(other=thing))"),
			},
			ExpectError: true,
		},
		{
			Name: "invalid guest filter #4",
			LdapSettings: LdapSettings{
				Enable:            new(true),
				LdapServer:        new("server"),
				BaseDN:            new("basedn"),
				EmailAttribute:    new("email"),
				UsernameAttribute: new("username"),
				IdAttribute:       new("id"),
				LoginIdAttribute:  new("loginid"),
				GuestFilter:       new("(&(property=value)((otherthing=othervalue)(other=thing)))"),
			},
			ExpectError: true,
		},

		{
			Name: "valid Admin filter #1",
			LdapSettings: LdapSettings{
				Enable:            new(true),
				LdapServer:        new("server"),
				BaseDN:            new("basedn"),
				EmailAttribute:    new("email"),
				UsernameAttribute: new("username"),
				IdAttribute:       new("id"),
				LoginIdAttribute:  new("loginid"),
				AdminFilter:       new("(property=value)"),
			},
			ExpectError: false,
		},
		{
			Name: "invalid Admin filter #1",
			LdapSettings: LdapSettings{
				Enable:            new(true),
				LdapServer:        new("server"),
				BaseDN:            new("basedn"),
				EmailAttribute:    new("email"),
				UsernameAttribute: new("username"),
				IdAttribute:       new("id"),
				LoginIdAttribute:  new("loginid"),
				AdminFilter:       new("("),
			},
			ExpectError: true,
		},
		{
			Name: "invalid Admin filter #2",
			LdapSettings: LdapSettings{
				Enable:            new(true),
				LdapServer:        new("server"),
				BaseDN:            new("basedn"),
				EmailAttribute:    new("email"),
				UsernameAttribute: new("username"),
				IdAttribute:       new("id"),
				LoginIdAttribute:  new("loginid"),
				AdminFilter:       new("()"),
			},
			ExpectError: true,
		},
		{
			Name: "valid Admin filter #2",
			LdapSettings: LdapSettings{
				Enable:            new(true),
				LdapServer:        new("server"),
				BaseDN:            new("basedn"),
				EmailAttribute:    new("email"),
				UsernameAttribute: new("username"),
				IdAttribute:       new("id"),
				LoginIdAttribute:  new("loginid"),
				AdminFilter:       new("(&(property=value)(otherthing=othervalue))"),
			},
			ExpectError: false,
		},
		{
			Name: "valid Admin filter #3",
			LdapSettings: LdapSettings{
				Enable:            new(true),
				LdapServer:        new("server"),
				BaseDN:            new("basedn"),
				EmailAttribute:    new("email"),
				UsernameAttribute: new("username"),
				IdAttribute:       new("id"),
				LoginIdAttribute:  new("loginid"),
				AdminFilter:       new("(&(property=value)(|(otherthing=othervalue)(other=thing)))"),
			},
			ExpectError: false,
		},
		{
			Name: "invalid Admin filter #3",
			LdapSettings: LdapSettings{
				Enable:            new(true),
				LdapServer:        new("server"),
				BaseDN:            new("basedn"),
				EmailAttribute:    new("email"),
				UsernameAttribute: new("username"),
				IdAttribute:       new("id"),
				LoginIdAttribute:  new("loginid"),
				AdminFilter:       new("(&(property=value)(|(otherthing=othervalue)(other=thing))"),
			},
			ExpectError: true,
		},
		{
			Name: "invalid Admin filter #4",
			LdapSettings: LdapSettings{
				Enable:            new(true),
				LdapServer:        new("server"),
				BaseDN:            new("basedn"),
				EmailAttribute:    new("email"),
				UsernameAttribute: new("username"),
				IdAttribute:       new("id"),
				LoginIdAttribute:  new("loginid"),
				AdminFilter:       new("(&(property=value)((otherthing=othervalue)(other=thing)))"),
			},
			ExpectError: true,
		},
		{
			Name: "valid group filter",
			LdapSettings: LdapSettings{
				Enable:            new(true),
				LdapServer:        new("server"),
				BaseDN:            new("basedn"),
				EmailAttribute:    new("email"),
				UsernameAttribute: new("username"),
				IdAttribute:       new("id"),
				LoginIdAttribute:  new("loginid"),
				GroupFilter:       new("(objectClass=group)"),
			},
			ExpectError: false,
		},
		{
			Name: "invalid group filter",
			LdapSettings: LdapSettings{
				Enable:            new(true),
				LdapServer:        new("server"),
				BaseDN:            new("basedn"),
				EmailAttribute:    new("email"),
				UsernameAttribute: new("username"),
				IdAttribute:       new("id"),
				LoginIdAttribute:  new("loginid"),
				GroupFilter:       new("("),
			},
			ExpectError: true,
		},
	} {
		t.Run(test.Name, func(t *testing.T) {
			test.LdapSettings.SetDefaults()

			appErr := test.LdapSettings.isValid()
			if test.ExpectError {
				assert.NotNil(t, appErr)
			} else {
				assert.Nil(t, appErr)
			}
		})
	}
}

func TestLogSettingsIsValid(t *testing.T) {
	t.Parallel()

	for name, test := range map[string]struct {
		LogSettings LogSettings
		ExpectError bool
	}{
		"empty": {
			LogSettings: LogSettings{},
			ExpectError: false,
		},
		"AdvancedLoggingJSON contains empty string": {
			LogSettings: LogSettings{
				AdvancedLoggingJSON: json.RawMessage(``),
			},
			ExpectError: false,
		},
		"AdvancedLoggingJSON contains empty JSON": {
			LogSettings: LogSettings{
				AdvancedLoggingJSON: json.RawMessage(`{}`),
			},
			ExpectError: false,
		},
		"AdvancedLoggingJSON has JSON error ": {
			LogSettings: LogSettings{
				AdvancedLoggingJSON: json.RawMessage(`
				{
					"foo": "bar",
				`),
			},
			ExpectError: true,
		},
		"AdvancedLoggingJSON has missing target": {
			LogSettings: LogSettings{
				AdvancedLoggingJSON: json.RawMessage(`
				{
					"foo": "bar",
				}
				`),
			},
			ExpectError: true,
		},
		"AdvancedLoggingJSON has an unknown Type": {
			LogSettings: LogSettings{
				AdvancedLoggingJSON: json.RawMessage(`
				{
					"console-log": {
						"Type": "XYZ",
						"Format": "json",
						"Levels": [
							{"ID": 10, "Name": "stdlog", "Stacktrace": false},
							{"ID": 5, "Name": "debug", "Stacktrace": false},
							{"ID": 4, "Name": "info", "Stacktrace": false, "color": 36},
							{"ID": 3, "Name": "warn", "Stacktrace": false, "color": 33},
							{"ID": 2, "Name": "error", "Stacktrace": true, "color": 31},
							{"ID": 1, "Name": "fatal", "Stacktrace": true},
							{"ID": 0, "Name": "panic", "Stacktrace": true}
						],
						"Options": {
							"Out": "stdout"
						},
						"MaxQueueSize": 1000
					}
				}
				`),
			},
			ExpectError: true,
		},
		"AdvancedLoggingJSON is valid": {
			LogSettings: LogSettings{
				AdvancedLoggingJSON: json.RawMessage(`
				{
					"console-log": {
						"Type": "console",
						"Format": "json",
						"Levels": [
							{"ID": 5, "Name": "debug", "Stacktrace": false},
							{"ID": 4, "Name": "info", "Stacktrace": false, "color": 36},
							{"ID": 3, "Name": "warn", "Stacktrace": false, "color": 33},
							{"ID": 2, "Name": "error", "Stacktrace": true, "color": 31}
						],
						"Options": {
							"Out": "stdout"
						},
						"MaxQueueSize": 1000
					}
				}
				`),
			},
			ExpectError: false,
		},
		"AdvancedLoggingJSON with invalid log level": {
			LogSettings: LogSettings{
				AdvancedLoggingJSON: json.RawMessage(`
				{
					"console-log": {
						"Type": "console",
						"Format": "json",
						"Levels": [
							{"ID": 999, "Name": "info", "Stacktrace": false}
						],
						"Options": {
							"Out": "stdout"
						},
						"MaxQueueSize": 1000
					}
				}
				`),
			},
			ExpectError: true,
		},
		"AdvancedLoggingJSON with audit log level": {
			LogSettings: LogSettings{
				AdvancedLoggingJSON: json.RawMessage(`
				{
					"console-log": {
						"Type": "console",
						"Format": "json",
						"Levels": [
							{ "id": 100, "name": "audit-api" },
							{ "id": 101, "name": "audit-content" },
							{ "id": 102, "name": "audit-permissions" },
							{ "id": 103, "name": "audit-cli" }
						],
						"Options": {
							"Out": "stdout"
						},
						"MaxQueueSize": 1000
					}
				}
				`),
			},
			ExpectError: true,
		},
		"AdvancedLoggingJSON with custom log levels": {
			LogSettings: LogSettings{
				AdvancedLoggingJSON: json.RawMessage(`
				{
					"audit-log": {
						"Type": "console",
						"Format": "json",
						"Levels": [
							{"ID": 140, "Name": "LDAPError", "Stacktrace": false},
							{"ID": 141, "Name": "LDAPWarn", "Stacktrace": false},
							{"ID": 142, "Name": "LDAPInfo", "Stacktrace": false},
							{"ID": 143, "Name": "LDAPDebug", "Stacktrace": false},
							{"ID": 144, "Name": "LDAPTrace", "Stacktrace": false}
						],
						"Options": {
							"Out": "stdout"
						},
						"MaxQueueSize": 1000
					}
				}
				`),
			},
			ExpectError: false,
		},
		"invalid console level": {
			LogSettings: LogSettings{
				ConsoleLevel: new("verbose"),
			},
			ExpectError: true,
		},
		"invalid file level": {
			LogSettings: LogSettings{
				FileLevel: new("verbose"),
			},
			ExpectError: true,
		},
		"invalid console level with console disabled": {
			LogSettings: LogSettings{
				EnableConsole: new(false),
				ConsoleLevel:  new("verbose"),
			},
			ExpectError: false,
		},
		"invalid file level with file disabled": {
			LogSettings: LogSettings{
				EnableFile: new(false),
				FileLevel:  new("verbose"),
			},
			ExpectError: false,
		},
		"negative max field size": {
			LogSettings: LogSettings{
				MaxFieldSize: new(-1),
			},
			ExpectError: true,
		},
	} {
		t.Run(name, func(t *testing.T) {
			test.LogSettings.SetDefaults()

			appErr := test.LogSettings.isValid()
			if test.ExpectError {
				assert.NotNil(t, appErr)
			} else {
				assert.Nil(t, appErr)
			}
		})
	}
}

func TestConfigSanitize(t *testing.T) {
	c := Config{}
	c.SetDefaults()

	*c.LdapSettings.BindPassword = "foo"
	*c.FileSettings.AmazonS3SecretAccessKey = "bar"
	*c.FileSettings.ExportAmazonS3SecretAccessKey = "export-secret"
	*c.EmailSettings.SMTPPassword = "baz"
	*c.GitLabSettings.Secret = "bingo"
	*c.OpenIdSettings.Secret = "secret"
	*c.ServiceSettings.GoogleDeveloperKey = "google-api-key"
	*c.ServiceSettings.GiphySdkKey = "giphy-sdk-key"
	*c.AutoTranslationSettings.LibreTranslate.APIKey = "libre-api-key"
	*c.ElasticsearchSettings.Password = "elastic-password"
	*c.CacheSettings.RedisPassword = "redis-password"
	*c.TracingSettings.OTLPHeaders = "authorization=token"
	*c.ServiceSettings.SplitKey = "split-key"
	c.SqlSettings.DataSourceReplicas = []string{"stuff"}
	c.SqlSettings.DataSourceSearchReplicas = []string{"stuff"}
	c.SqlSettings.ReplicaLagSettings = []*ReplicaLagSettings{{
		DataSource:       new("DataSource"),
		QueryAbsoluteLag: new("QueryAbsoluteLag"),
		QueryTimeLag:     new("QueryTimeLag"),
	}}

	c.Sanitize(nil, nil)

	assert.Equal(t, FakeSetting, *c.LdapSettings.BindPassword)
	assert.Equal(t, FakeSetting, *c.FileSettings.PublicLinkSalt)
	assert.Equal(t, FakeSetting, *c.FileSettings.AmazonS3SecretAccessKey)
	assert.Equal(t, FakeSetting, *c.FileSettings.ExportAmazonS3SecretAccessKey)
	assert.Equal(t, FakeSetting, *c.EmailSettings.SMTPPassword)
	assert.Equal(t, FakeSetting, *c.GitLabSettings.Secret)
	assert.Equal(t, FakeSetting, *c.OpenIdSettings.Secret)
	assert.Equal(t, FakeSetting, *c.AutoTranslationSettings.LibreTranslate.APIKey)
	assert.Equal(t, FakeSetting, *c.SqlSettings.DataSource)
	assert.Equal(t, FakeSetting, *c.ElasticsearchSettings.Password)
	assert.Equal(t, FakeSetting, *c.CacheSettings.RedisPassword)
	assert.Equal(t, FakeSetting, *c.TracingSettings.OTLPHeaders)
	assert.Equal(t, FakeSetting, *c.ServiceSettings.SplitKey)
	assert.Equal(t, FakeSetting, *c.ServiceSettings.GoogleDeveloperKey)
	assert.Equal(t, FakeSetting, *c.ServiceSettings.GiphySdkKey)
	assert.Equal(t, FakeSetting, c.SqlSettings.DataSourceReplicas[0])
	assert.Equal(t, FakeSetting, c.SqlSettings.DataSourceSearchReplicas[0])

	require.Len(t, c.SqlSettings.ReplicaLagSettings, 1)
	assert.Equal(t, FakeSetting, *c.SqlSettings.ReplicaLagSettings[0].DataSource)
	assert.Equal(t, "QueryAbsoluteLag", *c.SqlSettings.ReplicaLagSettings[0].QueryAbsoluteLag)
	assert.Equal(t, "QueryTimeLag", *c.SqlSettings.ReplicaLagSettings[0].QueryTimeLag)

	t.Run("with default config", func(t *testing.T) {
		c := Config{}
		c.SetDefaults()
		c.Sanitize(nil, nil)

		assert.Len(t, c.SqlSettings.ReplicaLagSettings, 0)
	})

	t.Run("unset secrets stay empty", func(t *testing.T) {
		c := Config{}
		c.SetDefaults()
		*c.ElasticsearchSettings.Password = ""
		*c.CacheSettings.RedisPassword = ""
		*c.ServiceSettings.SplitKey = ""
		c.Sanitize(nil, nil)

		assert.Empty(t, *c.ElasticsearchSettings.Password)
		assert.Empty(t, *c.CacheSettings.RedisPassword)
		assert.Empty(t, *c.TracingSettings.OTLPHeaders)
		assert.Empty(t, *c.ServiceSettings.SplitKey)
	})

	t.Run("partially sanitize DataSource", func(t *testing.T) {
		c := Config{}
		c.SetDefaults()
		*c.SqlSettings.DataSource = "postgres://mmuser:mostest_password@localhost:5432/mattermost_test?sslmode=disable"
		c.Sanitize(nil, &SanitizeOptions{PartiallyRedactDataSources: true})

		expectedURL := "postgres://" + SanitizedPassword + ":" + SanitizedPassword + "@localhost:5432/mattermost_test?sslmode=disable"
		assert.Equal(t, expectedURL, *c.SqlSettings.DataSource)
	})
}

func TestPluginSettingsSanitize(t *testing.T) {
	const (
		pluginID1 = "plugin.id"
		pluginID2 = "another.plugin"
	)
	settingsPlugin1 := map[string]any{
		"someoldsettings": "some old value",
		"somesetting":     "some value",
		"secrettext":      "a secret",
		"secretnumber":    123,
	}

	settingsPlugin2 := map[string]any{
		"somesetting": 456,
	}

	for name, tc := range map[string]struct {
		manifests []*Manifest
		expected  map[string]map[string]any
	}{
		"nil list of manifests": {
			manifests: nil,
			expected:  map[string]map[string]any{},
		},
		"empty list of manifests": {
			manifests: []*Manifest{},
			expected:  map[string]map[string]any{},
		},
		"one plugin installed without settings schema": {
			manifests: []*Manifest{
				{
					Id:             pluginID1,
					SettingsSchema: nil,
				},
			},
			expected: map[string]map[string]any{
				pluginID1: {
					"someoldsettings": "some old value",
					"somesetting":     "some value",
					"secrettext":      "a secret",
					"secretnumber":    123,
				},
			},
		},
		"one plugin installed empty settings schema": {
			manifests: []*Manifest{
				{
					Id:             pluginID1,
					SettingsSchema: &PluginSettingsSchema{},
				},
			},
			expected: map[string]map[string]any{
				pluginID1: {
					"someoldsettings": "some old value",
					"somesetting":     "some value",
					"secrettext":      "a secret",
					"secretnumber":    123,
				},
			},
		},
		"one plugin installed empty settings list": {
			manifests: []*Manifest{
				{
					Id: pluginID1,
					SettingsSchema: &PluginSettingsSchema{
						Settings: []*PluginSetting{},
					},
				},
			},
			expected: map[string]map[string]any{
				pluginID1: {
					"someoldsettings": "some old value",
					"somesetting":     "some value",
					"secrettext":      "a secret",
					"secretnumber":    123,
				},
			},
		},
		"one plugin installed": {
			manifests: []*Manifest{
				{
					Id: pluginID1,
					SettingsSchema: &PluginSettingsSchema{
						Settings: []*PluginSetting{
							{
								Key:    "somesetting",
								Type:   "text",
								Secret: false,
							},
							{
								Key:    "secrettext",
								Type:   "text",
								Secret: true,
							},
							{
								Key:    "secretnumber",
								Type:   "number",
								Secret: true,
							},
						},
					},
				},
			},
			expected: map[string]map[string]any{
				pluginID1: {
					"someoldsettings": "some old value",
					"somesetting":     "some value",
					"secrettext":      FakeSetting,
					"secretnumber":    FakeSetting,
				},
			},
		},
		"two plugins installed": {
			manifests: []*Manifest{
				{
					Id: pluginID1,
					SettingsSchema: &PluginSettingsSchema{
						Settings: []*PluginSetting{
							{
								Key:    "somesetting",
								Type:   "text",
								Secret: false,
							},
							{
								Key:    "secrettext",
								Type:   "text",
								Secret: true,
							},
							{
								Key:    "secretnumber",
								Type:   "number",
								Secret: true,
							},
						},
					},
				},
				{
					Id: pluginID2,
					SettingsSchema: &PluginSettingsSchema{
						Settings: []*PluginSetting{
							{
								Key:    "somesetting",
								Type:   "number",
								Secret: false,
							},
						},
					},
				},
			},
			expected: map[string]map[string]any{
				pluginID1: {
					"someoldsettings": "some old value",
					"somesetting":     "some value",
					"secrettext":      FakeSetting,
					"secretnumber":    FakeSetting,
				},
				pluginID2: {
					"somesetting": 456,
				},
			},
		},
		"secret settings in sections are sanitized": {
			manifests: []*Manifest{
				{
					Id: pluginID1,
					SettingsSchema: &PluginSettingsSchema{
						Settings: []*PluginSetting{
							{
								Key:    "somesetting",
								Type:   "text",
								Secret: false,
							},
						},
						Sections: []*PluginSettingsSection{
							{
								Key: "section1",
								Settings: []*PluginSetting{
									{
										Key:    "secrettext",
										Type:   "text",
										Secret: true,
									},
									{
										Key:    "secretnumber",
										Type:   "number",
										Secret: true,
									},
								},
							},
						},
					},
				},
			},
			expected: map[string]map[string]any{
				pluginID1: {
					"someoldsettings": "some old value",
					"somesetting":     "some value",
					"secrettext":      FakeSetting,
					"secretnumber":    FakeSetting,
				},
			},
		},
		"secret settings across multiple sections": {
			manifests: []*Manifest{
				{
					Id: pluginID1,
					SettingsSchema: &PluginSettingsSchema{
						Sections: []*PluginSettingsSection{
							{
								Key: "section1",
								Settings: []*PluginSetting{
									{
										Key:    "somesetting",
										Type:   "text",
										Secret: false,
									},
									{
										Key:    "secrettext",
										Type:   "text",
										Secret: true,
									},
								},
							},
							{
								Key: "section2",
								Settings: []*PluginSetting{
									{
										Key:    "secretnumber",
										Type:   "number",
										Secret: true,
									},
								},
							},
						},
					},
				},
			},
			expected: map[string]map[string]any{
				pluginID1: {
					"someoldsettings": "some old value",
					"somesetting":     "some value",
					"secrettext":      FakeSetting,
					"secretnumber":    FakeSetting,
				},
			},
		},
	} {
		t.Run(name, func(t *testing.T) {
			c := PluginSettings{}
			c.SetDefaults(*NewLogSettings(), MetricsSettings{})

			c.Plugins[pluginID1] = make(map[string]any)
			maps.Copy(c.Plugins[pluginID1], settingsPlugin1)
			c.Plugins[pluginID2] = make(map[string]any)
			maps.Copy(c.Plugins[pluginID2], settingsPlugin2)

			c.Sanitize(tc.manifests)

			assert.Equal(t, tc.expected, c.Plugins, name)
		})
	}
}

// sanitizeSentinelPrefix marks the obviously-fake credential values used by the
// data source sanitization tests, so assertions can look for them precisely.
const sanitizeSentinelPrefix = "sentinel_pw_"

func TestSanitizeDataSource(t *testing.T) {
	// maxReportedRun is the longest run of a connection string the description
	// of a parse failure is allowed to quote: a percent sign and the two bytes
	// after it, which is what net/url names when it rejects an escape sequence.
	const maxReportedRun = 3

	redacted := SanitizedPassword + ":" + SanitizedPassword

	testCases := []struct {
		name       string
		dataSource string
		// sanitized is the value returned for a connection string that can be
		// partially redacted.
		sanitized string
		// rejected marks a connection string reported as unsupported rather
		// than described, so that the caller replaces the whole setting.
		rejected bool
		// credential is the part of the connection string that must not be
		// reported, neither in the sanitized value nor in the error, and for a
		// rejected one not in any run longer than maxReportedRun either.
		credential string
		// absent names further parts of the connection string that must not be
		// reported, so a case can cover what it is specifically about.
		absent []string
	}{
		{
			name:      "empty",
			sanitized: "",
		},
		{
			name:       "user info",
			dataSource: "postgres://mmuser:mostest_password@localhost",
			sanitized:  "postgres://" + redacted + "@localhost",
			credential: "mostest_password",
		},
		{
			name:       "user info with a path and parameters",
			dataSource: "postgres://mmuser:mostest_password@localhost/dummy?sslmode=disable",
			sanitized:  "postgres://" + redacted + "@localhost/dummy?sslmode=disable",
			credential: "mostest_password",
		},
		{
			name:       "credentials after other query parameters",
			dataSource: "postgres://localhost/dummy?sslmode=disable&user=mmuser&password=mostest_password",
			sanitized:  "postgres://" + redacted + "@localhost/dummy?sslmode=disable",
			credential: "mostest_password",
		},
		{
			name:       "credentials before other query parameters",
			dataSource: "postgres://localhost/mattermost?user=mmuser&password=sentinel_pw_charlie&sslmode=disable",
			sanitized:  "postgres://" + redacted + "@localhost/mattermost?sslmode=disable",
			credential: "sentinel_pw_charlie",
		},
		{
			name:       "user info with an explicit port",
			dataSource: "postgres://mmuser:sentinel_pw_alpha@localhost:5432/mattermost?sslmode=disable",
			sanitized:  "postgres://" + redacted + "@localhost:5432/mattermost?sslmode=disable",
			credential: "sentinel_pw_alpha",
		},
		{
			name:       "user info and query parameters together",
			dataSource: "postgres://mmuser:sentinel_pw_bravo@localhost/mattermost?user=other&password=sentinel_pw_charlie&sslmode=disable",
			sanitized:  "postgres://" + redacted + "@localhost/mattermost?sslmode=disable",
			credential: "sentinel_pw_bravo",
		},
		{
			name:       "percent encoded parameter name",
			dataSource: "postgres://localhost/mattermost?%70assword=sentinel_pw_delta&sslmode=disable",
			sanitized:  "postgres://" + redacted + "@localhost/mattermost?sslmode=disable",
			credential: "sentinel_pw_delta",
		},
		{
			name:       "repeated password parameter",
			dataSource: "postgres://localhost/mattermost?password=sentinel_pw_echo&password=sentinel_pw_foxtrot&sslmode=disable",
			sanitized:  "postgres://" + redacted + "@localhost/mattermost?sslmode=disable",
			credential: "sentinel_pw_echo",
		},
		{
			name:       "percent encoded user info",
			dataSource: "postgres://mmuser:sentinel%5Fpw%5Fgolf@localhost/mattermost",
			sanitized:  "postgres://" + redacted + "@localhost/mattermost",
			credential: "sentinel",
		},
		{
			name:       "plus sign in user info",
			dataSource: "postgres://mmuser:sentinel_pw_hotel+india@localhost/mattermost",
			sanitized:  "postgres://" + redacted + "@localhost/mattermost",
			credential: "sentinel_pw_hotel",
		},
		{
			name:       "postgresql scheme",
			dataSource: "postgresql://mmuser:sentinel_pw_juliett@localhost/mattermost",
			sanitized:  "postgresql://" + redacted + "@localhost/mattermost",
			credential: "sentinel_pw_juliett",
		},
		{
			name:       "postgresql scheme with an explicit port",
			dataSource: "postgresql://mmuser:sentinel_pw_bravo@localhost:5432/mattermost?sslmode=disable",
			sanitized:  "postgresql://" + redacted + "@localhost:5432/mattermost?sslmode=disable",
			credential: "sentinel_pw_bravo",
		},
		{
			name:       "bracketed IPv6 host",
			dataSource: "postgres://mmuser:sentinel_pw_kilo@[::1]:5432/mattermost",
			sanitized:  "postgres://" + redacted + "@[::1]:5432/mattermost",
			credential: "sentinel_pw_kilo",
		},
		{
			name:       "trailing whitespace",
			dataSource: "postgres://mmuser:sentinel_pw_lima@localhost/mattermost ",
			sanitized:  "postgres://" + redacted + "@localhost/mattermost ",
			credential: "sentinel_pw_lima",
		},
		{
			name:       "keyword/value",
			dataSource: "user=mmuser password=sentinel_pw_alpha host=localhost dbname=mattermost sslmode=disable",
			rejected:   true,
			credential: "sentinel_pw_alpha",
		},
		{
			name:       "keyword/value with a quoted value",
			dataSource: "host=localhost password='sentinel_pw_bravo with space' user=mmuser",
			rejected:   true,
			credential: "sentinel_pw_bravo with space",
		},
		{
			name:       "keyword/value, none of it reported",
			dataSource: "user=mmuser password=sentinel_pw_juliett host=localhost dbname=mattermost",
			rejected:   true,
			credential: "sentinel_pw_juliett",
			absent:     []string{"mmuser", "localhost", "dbname"},
		},
		{
			name:       "no scheme",
			dataSource: "sentinel_pw_charlie",
			rejected:   true,
			credential: "sentinel_pw_charlie",
		},
		{
			name:       "mysql scheme",
			dataSource: "mysql://mmuser:sentinel_pw_delta@localhost/mattermost",
			rejected:   true,
			credential: "sentinel_pw_delta",
		},
		{
			name:       "http scheme",
			dataSource: "http://mmuser:sentinel_pw_echo@localhost/mattermost",
			rejected:   true,
			credential: "sentinel_pw_echo",
		},
		{
			name:       "opaque postgres URL",
			dataSource: "postgres:user=mmuser password=sentinel_pw_foxtrot host=localhost",
			rejected:   true,
			credential: "sentinel_pw_foxtrot",
		},
		{
			name:       "upper case scheme",
			dataSource: "POSTGRES://mmuser:sentinel_pw_alpha@localhost/mattermost",
			rejected:   true,
			credential: "sentinel_pw_alpha",
		},
		{
			name:       "mixed case scheme",
			dataSource: "PostgreSQL://mmuser:sentinel_pw_bravo@localhost/mattermost",
			rejected:   true,
			credential: "sentinel_pw_bravo",
		},
		{
			name:       "leading whitespace before a URL",
			dataSource: " postgres://mmuser:sentinel_pw_charlie@localhost/mattermost",
			rejected:   true,
			credential: "sentinel_pw_charlie",
		},
		{
			name:       "leading whitespace before a keyword/value string",
			dataSource: " user=mmuser password=sentinel_pw_delta host=localhost",
			rejected:   true,
			credential: "sentinel_pw_delta",
		},
		{
			name:       "trailing whitespace after a keyword/value string",
			dataSource: "user=mmuser password=sentinel_pw_echo host=localhost ",
			rejected:   true,
			credential: "sentinel_pw_echo",
		},
		{
			name:       "scheme text away from the start",
			dataSource: "options=postgres:// user=mmuser password=sentinel_pw_foxtrot host=localhost",
			rejected:   true,
			credential: "sentinel_pw_foxtrot",
		},
		{
			name:       "invalid percent escape",
			dataSource: "postgres://mmuser:sentinel_pw_golf%zz@localhost/mattermost",
			rejected:   true,
			credential: "sentinel_pw_golf",
		},
		{
			name:       "unreadable escape in password",
			dataSource: "postgres://mmuser:sentinel_pw_bravo%QXtailmarker@localhost:5432/mattermost?sslmode=disable",
			rejected:   true,
			credential: "sentinel_pw_bravo",
			absent:     []string{"tailmarker"},
		},
		{
			name:       "password ends in a bare percent sign",
			dataSource: "postgres://mmuser:sentinel_pw_charlie%@localhost/mattermost",
			rejected:   true,
			credential: "sentinel_pw_charlie",
		},
		{
			name:       "password ends mid-escape",
			dataSource: "postgres://mmuser:sentinel_pw_delta%Z@localhost/mattermost",
			rejected:   true,
			credential: "sentinel_pw_delta",
		},
		{
			name:       "unreadable escape in username",
			dataSource: "postgres://mmuser%QX:sentinel_pw_echo@localhost/mattermost",
			rejected:   true,
			credential: "sentinel_pw_echo",
			absent:     []string{"mmuser"},
		},
		{
			name:       "non-numeric port",
			dataSource: "postgres://mmuser:sentinel_pw_hotel@localhost:notaport/mattermost",
			rejected:   true,
			credential: "sentinel_pw_hotel",
		},
		{
			name:       "port is not a number",
			dataSource: "postgres://mmuser:sentinel_pw_foxtrot@localhost:notaport/mattermost",
			rejected:   true,
			credential: "sentinel_pw_foxtrot",
		},
		{
			name:       "unescaped slash in password",
			dataSource: "postgres://mmuser:sentinel_pw_slash/tail@localhost:5432/mattermost",
			rejected:   true,
			credential: "sentinel_pw_slash",
			absent:     []string{"tail"},
		},
		{
			name:       "unescaped question mark in password",
			dataSource: "postgres://mmuser:sentinel_pw_query?tail@localhost:5432/mattermost",
			rejected:   true,
			credential: "sentinel_pw_query",
			absent:     []string{"tail"},
		},
		{
			name:       "unescaped hash in password",
			dataSource: "postgres://mmuser:#sentinel_pw_hash@localhost:5432/mattermost",
			rejected:   true,
			credential: "sentinel_pw_hash",
		},
		{
			name:       "unescaped hash after a numeric password start",
			dataSource: "postgres://mmuser:5432#sentinel_pw_numhash@db.internal:5432/mattermost",
			rejected:   true,
			credential: "sentinel_pw_numhash",
		},
		{
			name:       "unescaped question mark after a numeric password start",
			dataSource: "postgres://mmuser:5432?sentinel_pw_numquery@db.internal/mattermost",
			rejected:   true,
			credential: "sentinel_pw_numquery",
		},
		{
			name:       "unusable character in host",
			dataSource: "postgres://mmuser:sentinel_pw_golf@marklocal^markhost/mattermost",
			rejected:   true,
			credential: "sentinel_pw_golf",
			absent:     []string{"marklocal", "markhost"},
		},
		{
			name:       "unreadable escape in database name",
			dataSource: "postgres://mmuser:sentinel_pw_hotel@localhost/matter%QXmost",
			rejected:   true,
			credential: "sentinel_pw_hotel",
			absent:     []string{"matter", "most"},
		},
		{
			name:       "unreadable escape after a fragment marker",
			dataSource: "postgres://mmuser:sentinel_pw_india@localhost/mattermost#marker%QX",
			rejected:   true,
			credential: "sentinel_pw_india",
			absent:     []string{"marker", "mattermost"},
		},
	}

	t.Run(DatabaseDriverPostgres, func(t *testing.T) {
		for _, tc := range testCases {
			t.Run(tc.name, func(t *testing.T) {
				out, err := SanitizeDataSource(DatabaseDriverPostgres, tc.dataSource)

				if !tc.rejected {
					require.NoError(t, err)
					assert.Equal(t, tc.sanitized, out)
					assert.NotContains(t, out, sanitizeSentinelPrefix)
					if tc.credential != "" {
						assert.NotContains(t, out, tc.credential)
					}

					return
				}

				require.Error(t, err)
				assert.Empty(t, out)

				// The error is what Config.Sanitize hands to the logger, so it
				// carries the same expectation as the sanitized value.
				reported := err.Error()
				assert.NotContains(t, reported, tc.dataSource)
				assert.NotContains(t, reported, tc.credential)
				assert.NotContains(t, reported, sanitizeSentinelPrefix)
				for _, needle := range tc.absent {
					assert.NotContains(t, reported, needle)
				}
				for i := 0; i+maxReportedRun < len(tc.credential); i++ {
					assert.NotContains(t, reported, tc.credential[i:i+maxReportedRun+1],
						"more than %d consecutive bytes of the credential were reported", maxReportedRun)
				}
			})
		}
	})

	// The error values below describe themselves by quoting the input they were
	// given, so they are only safe to report once that quote is dropped.
	t.Run("errors that quote their input", func(t *testing.T) {
		testCases := []struct {
			name       string
			err        error
			credential string
		}{
			{
				name:       "escape sequence",
				err:        url.EscapeError("%" + sanitizeSentinelPrefix + "kilo"),
				credential: sanitizeSentinelPrefix + "kilo",
			},
			{
				name:       "host character",
				err:        url.InvalidHostError(sanitizeSentinelPrefix + "lima"),
				credential: sanitizeSentinelPrefix + "lima",
			},
			{
				name:       "escape sequence behind a url error",
				err:        &url.Error{Op: "parse", URL: "postgres://mmuser:" + sanitizeSentinelPrefix + "mike@localhost/mattermost", Err: url.EscapeError("%QX")},
				credential: sanitizeSentinelPrefix + "mike",
			},
		}

		for _, tc := range testCases {
			t.Run(tc.name, func(t *testing.T) {
				reported := dataSourceParseError(tc.err).Error()
				assert.NotContains(t, reported, tc.credential)
				assert.NotContains(t, reported, sanitizeSentinelPrefix)
			})
		}
	})
}

// TestConfigSanitizeDataSource exercises every SqlSettings field that holds a
// connection string through [Config.Sanitize]. Only a PostgreSQL connection URL
// keeps its non-credential parameters, and only when partial redaction is asked
// for; every other value is replaced with the fully redacted setting.
func TestConfigSanitizeDataSource(t *testing.T) {
	keywordValue := func(credential string) string {
		return "user=mmuser password=" + credential + " host=localhost dbname=mattermost sslmode=disable"
	}
	connectionURL := func(credential string) string {
		return "postgres://mmuser:" + credential + "@localhost:5432/mattermost?sslmode=disable"
	}
	redactedURL := "postgres://" + SanitizedPassword + ":" + SanitizedPassword + "@localhost:5432/mattermost?sslmode=disable"

	// Each connection string field gets its own credential so that an assertion
	// failure points at the field it came from.
	const (
		masterCredential        = "sentinel_pw_master"
		replicaCredential       = "sentinel_pw_replica"
		searchReplicaCredential = "sentinel_pw_searchreplica"
		replicaLagCredential    = "sentinel_pw_replicalag"
	)

	// assertMarshalsClean checks the serialized form of the sanitized config,
	// which is what ends up on disk. The config is far too large to include in a
	// failure message, so only the unmet expectation is reported.
	assertMarshalsClean := func(t *testing.T, cfg *Config) {
		t.Helper()

		b, err := json.Marshal(cfg)
		require.NoError(t, err)
		assert.False(t, strings.Contains(string(b), sanitizeSentinelPrefix),
			"marshalled config carries a credential")
	}

	testCases := []struct {
		name string
		// partiallyRedact is the [SanitizeOptions] flag under test.
		partiallyRedact bool
		// dataSource builds the value of every connection string field, and
		// expected is what each of them holds afterwards.
		dataSource func(credential string) string
		expected   string
	}{
		{
			name:            "keyword/value connection strings are replaced wholesale",
			partiallyRedact: true,
			dataSource:      keywordValue,
			expected:        FakeSetting,
		},
		{
			name:            "URL connection strings keep their non-credential parameters",
			partiallyRedact: true,
			dataSource:      connectionURL,
			expected:        redactedURL,
		},
		{
			name:       "keyword/value connection strings without partial redaction",
			dataSource: keywordValue,
			expected:   FakeSetting,
		},
		{
			name:       "URL connection strings without partial redaction",
			dataSource: connectionURL,
			expected:   FakeSetting,
		},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			cfg := &Config{}
			cfg.SetDefaults()
			cfg.SqlSettings.DriverName = NewPointer(DatabaseDriverPostgres)
			cfg.SqlSettings.DataSource = NewPointer(tc.dataSource(masterCredential))
			cfg.SqlSettings.DataSourceReplicas = []string{tc.dataSource(replicaCredential)}
			cfg.SqlSettings.DataSourceSearchReplicas = []string{tc.dataSource(searchReplicaCredential)}
			cfg.SqlSettings.ReplicaLagSettings = []*ReplicaLagSettings{
				{
					DataSource:       NewPointer(tc.dataSource(replicaLagCredential)),
					QueryAbsoluteLag: NewPointer("select 1"),
					QueryTimeLag:     NewPointer("select 1"),
				},
			}

			cfg.Sanitize(nil, &SanitizeOptions{PartiallyRedactDataSources: tc.partiallyRedact})

			assert.Equal(t, tc.expected, *cfg.SqlSettings.DataSource)
			assert.Equal(t, []string{tc.expected}, cfg.SqlSettings.DataSourceReplicas)
			assert.Equal(t, []string{tc.expected}, cfg.SqlSettings.DataSourceSearchReplicas)
			assert.Equal(t, tc.expected, *cfg.SqlSettings.ReplicaLagSettings[0].DataSource)
			assertMarshalsClean(t, cfg)
		})
	}

	// Partial redaction only describes PostgreSQL connection URLs, so any other
	// driver name leaves every field to be replaced, whatever form it holds.
	t.Run("driver name", func(t *testing.T) {
		testCases := []struct {
			name       string
			driverName *string
		}{
			{
				name:       "unset",
				driverName: nil,
			},
			{
				name:       "empty",
				driverName: NewPointer(""),
			},
			{
				name:       "not postgres",
				driverName: NewPointer("mysql"),
			},
		}

		for _, tc := range testCases {
			t.Run(tc.name, func(t *testing.T) {
				cfg := &Config{}
				cfg.SetDefaults()
				cfg.SqlSettings.DriverName = tc.driverName
				cfg.SqlSettings.DataSource = NewPointer("postgres://mmuser:sentinel_pw_master@localhost:5432/mattermost")
				cfg.SqlSettings.DataSourceReplicas = []string{"user=mmuser password=sentinel_pw_replica host=localhost"}
				cfg.SqlSettings.DataSourceSearchReplicas = []string{"postgres://mmuser:sentinel_pw_searchreplica@localhost/mattermost"}
				cfg.SqlSettings.ReplicaLagSettings = []*ReplicaLagSettings{
					{DataSource: NewPointer("postgres://mmuser:sentinel_pw_replicalag@localhost/mattermost")},
				}

				cfg.Sanitize(nil, &SanitizeOptions{PartiallyRedactDataSources: true})

				assert.Equal(t, FakeSetting, *cfg.SqlSettings.DataSource)
				assert.Equal(t, []string{FakeSetting}, cfg.SqlSettings.DataSourceReplicas)
				assert.Equal(t, []string{FakeSetting}, cfg.SqlSettings.DataSourceSearchReplicas)
				assert.Equal(t, FakeSetting, *cfg.SqlSettings.ReplicaLagSettings[0].DataSource)
				assertMarshalsClean(t, cfg)
			})
		}
	})

	// A field holding a connection URL keeps its non-credential parameters even
	// when a neighbouring field holds a form that cannot be described that way,
	// and a field without a value stays without one.
	t.Run("every field is described on its own", func(t *testing.T) {
		testCases := []struct {
			name               string
			dataSource         string
			expectedDataSource string
			replica            string
			expectedReplica    string
		}{
			{
				name:               "URL master with a keyword/value replica",
				dataSource:         connectionURL("sentinel_pw_alpha"),
				expectedDataSource: redactedURL,
				replica:            keywordValue("sentinel_pw_bravo"),
				expectedReplica:    FakeSetting,
			},
			{
				name:               "keyword/value master with a URL replica",
				dataSource:         keywordValue("sentinel_pw_charlie"),
				expectedDataSource: FakeSetting,
				replica:            connectionURL("sentinel_pw_delta"),
				expectedReplica:    redactedURL,
			},
		}

		for _, tc := range testCases {
			t.Run(tc.name, func(t *testing.T) {
				cfg := &Config{}
				cfg.SetDefaults()
				cfg.SqlSettings.DriverName = NewPointer(DatabaseDriverPostgres)
				cfg.SqlSettings.DataSource = NewPointer(tc.dataSource)
				cfg.SqlSettings.DataSourceReplicas = []string{tc.replica}
				// An empty search replica list and a replica lag entry without a
				// connection string are both valid configurations.
				cfg.SqlSettings.DataSourceSearchReplicas = []string{}
				cfg.SqlSettings.ReplicaLagSettings = []*ReplicaLagSettings{
					{DataSource: nil},
					{DataSource: NewPointer("")},
					{DataSource: NewPointer(connectionURL("sentinel_pw_echo"))},
				}

				cfg.Sanitize(nil, &SanitizeOptions{PartiallyRedactDataSources: true})

				assert.Equal(t, tc.expectedDataSource, *cfg.SqlSettings.DataSource)
				assert.Equal(t, []string{tc.expectedReplica}, cfg.SqlSettings.DataSourceReplicas)
				assert.Empty(t, cfg.SqlSettings.DataSourceSearchReplicas)
				assert.Nil(t, cfg.SqlSettings.ReplicaLagSettings[0].DataSource)
				assert.Empty(t, *cfg.SqlSettings.ReplicaLagSettings[1].DataSource)
				assert.Equal(t, redactedURL, *cfg.SqlSettings.ReplicaLagSettings[2].DataSource)
				assertMarshalsClean(t, cfg)
			})
		}
	})

	// The sanitizing callers work on a clone, which carries the described values
	// while the config it was cloned from is left as it was.
	t.Run("the clone is described and the original is not", func(t *testing.T) {
		testCases := []struct {
			name       string
			dataSource string
			expected   string
		}{
			{
				name:       "URL",
				dataSource: "postgres://mmuser:sentinel_pw_alpha@localhost:5432/mattermost?sslmode=disable",
				expected:   redactedURL,
			},
			{
				name:       "keyword/value",
				dataSource: "user=mmuser password=sentinel_pw_bravo host=localhost dbname=mattermost",
				expected:   FakeSetting,
			},
		}

		for _, tc := range testCases {
			t.Run(tc.name, func(t *testing.T) {
				cfg := &Config{}
				cfg.SetDefaults()
				cfg.SqlSettings.DriverName = NewPointer(DatabaseDriverPostgres)
				cfg.SqlSettings.DataSource = NewPointer(tc.dataSource)

				clone := cfg.Clone()
				clone.Sanitize(nil, &SanitizeOptions{PartiallyRedactDataSources: true})

				assert.Equal(t, tc.expected, *clone.SqlSettings.DataSource)
				assert.Equal(t, tc.dataSource, *cfg.SqlSettings.DataSource)
				assertMarshalsClean(t, clone)
			})
		}
	})

	// A connection string that cannot be partially redacted is replaced with the
	// fully redacted setting, and the failure is reported naming what went wrong
	// without quoting the connection string it came from — neither in the error
	// [SanitizeDataSource] returns nor in the record [Config.Sanitize] emits.
	t.Run("failures are reported without the connection string", func(t *testing.T) {
		testCases := []struct {
			name       string
			dataSource string
			credential string
		}{
			{
				name:       "invalid percent escape",
				dataSource: "postgres://mmuser:sentinel_pw_alpha%zz@localhost:5432/mattermost?sslmode=disable",
				credential: "sentinel_pw_alpha",
			},
			{
				name:       "non-numeric port",
				dataSource: "postgres://mmuser:sentinel_pw_bravo@localhost:notaport/mattermost",
				credential: "sentinel_pw_bravo",
			},
			{
				name:       "keyword/value",
				dataSource: "user=mmuser password=sentinel_pw_charlie host=localhost dbname=mattermost sslmode=disable",
				credential: "sentinel_pw_charlie",
			},
		}

		for _, tc := range testCases {
			t.Run(tc.name, func(t *testing.T) {
				_, err := SanitizeDataSource(DatabaseDriverPostgres, tc.dataSource)
				require.Error(t, err)
				assert.NotContains(t, err.Error(), tc.credential)
				assert.NotContains(t, err.Error(), sanitizeSentinelPrefix)

				// Config.Sanitize reports through the package-level logger, so
				// the global logger is pointed at a buffer for the case.
				logger, loggerErr := mlog.NewLogger()
				require.NoError(t, loggerErr)

				var buf mlog.Buffer
				require.NoError(t, mlog.AddWriterTarget(logger, &buf, true, mlog.StdAll...))

				mlog.InitGlobalLogger(logger)
				t.Cleanup(func() {
					mlog.InitGlobalLogger(nil)
					require.NoError(t, logger.Shutdown())
				})

				cfg := &Config{}
				cfg.SetDefaults()
				cfg.SqlSettings.DriverName = NewPointer(DatabaseDriverPostgres)
				cfg.SqlSettings.DataSource = NewPointer(tc.dataSource)
				cfg.SqlSettings.DataSourceReplicas = []string{tc.dataSource}
				cfg.SqlSettings.DataSourceSearchReplicas = []string{tc.dataSource}
				cfg.SqlSettings.ReplicaLagSettings = []*ReplicaLagSettings{
					{DataSource: NewPointer(tc.dataSource)},
				}

				cfg.Sanitize(nil, &SanitizeOptions{PartiallyRedactDataSources: true})

				require.NoError(t, logger.Flush())
				require.NotEmpty(t, buf.String())
				assert.NotContains(t, buf.String(), tc.credential)
				assert.NotContains(t, buf.String(), sanitizeSentinelPrefix)

				assert.Equal(t, FakeSetting, *cfg.SqlSettings.DataSource)
				assert.Equal(t, []string{FakeSetting}, cfg.SqlSettings.DataSourceReplicas)
				assert.Equal(t, []string{FakeSetting}, cfg.SqlSettings.DataSourceSearchReplicas)
				assert.Equal(t, FakeSetting, *cfg.SqlSettings.ReplicaLagSettings[0].DataSource)
			})
		}
	})
}

func TestConfigFilteredByTag(t *testing.T) {
	c := Config{}
	c.SetDefaults()

	cfgMap := configToMapFilteredByTag(c, ConfigAccessTagType, ConfigAccessTagCloudRestrictable)

	// Remove entire sections but the map is still there
	clusterSettings, ok := cfgMap["SqlSettings"].(map[string]any)
	require.True(t, ok)
	require.Empty(t, clusterSettings)

	// Some fields are removed if they have the filtering tag
	serviceSettings, ok := cfgMap["ServiceSettings"].(map[string]any)
	require.True(t, ok)
	_, ok = serviceSettings["ListenAddress"]
	require.False(t, ok)
}

func TestConfigToJSONFiltered(t *testing.T) {
	c := Config{}
	c.SetDefaults()

	jsonCfgFiltered, err := c.ToJSONFiltered(ConfigAccessTagType, ConfigAccessTagCloudRestrictable)
	require.NoError(t, err)

	unmarshaledCfg := make(map[string]json.RawMessage)
	err = json.Unmarshal(jsonCfgFiltered, &unmarshaledCfg)
	require.NoError(t, err)

	_, ok := unmarshaledCfg["SqlSettings"]
	require.False(t, ok)

	serviceSettingsRaw, ok := unmarshaledCfg["ServiceSettings"]
	require.True(t, ok)

	unmarshaledServiceSettings := make(map[string]json.RawMessage)
	err = json.Unmarshal([]byte(serviceSettingsRaw), &unmarshaledServiceSettings)
	require.NoError(t, err)

	_, ok = unmarshaledServiceSettings["ListenAddress"]
	require.False(t, ok)
	_, ok = unmarshaledServiceSettings["SiteURL"]
	require.True(t, ok)
}

func TestConfigMarketplaceDefaults(t *testing.T) {
	t.Parallel()

	t.Run("no marketplace url", func(t *testing.T) {
		c := Config{}
		c.SetDefaults()

		require.True(t, *c.PluginSettings.EnableMarketplace)
		require.Equal(t, PluginSettingsDefaultMarketplaceURL, *c.PluginSettings.MarketplaceURL)
	})

	t.Run("old marketplace url", func(t *testing.T) {
		c := Config{}
		c.SetDefaults()

		*c.PluginSettings.MarketplaceURL = PluginSettingsOldMarketplaceURL
		c.SetDefaults()

		require.True(t, *c.PluginSettings.EnableMarketplace)
		require.Equal(t, PluginSettingsDefaultMarketplaceURL, *c.PluginSettings.MarketplaceURL)
	})

	t.Run("custom marketplace url", func(t *testing.T) {
		c := Config{}
		c.SetDefaults()

		*c.PluginSettings.MarketplaceURL = "https://marketplace.example.com"
		c.SetDefaults()

		require.True(t, *c.PluginSettings.EnableMarketplace)
		require.Equal(t, "https://marketplace.example.com", *c.PluginSettings.MarketplaceURL)
	})
}

func TestSetDefaultFeatureFlagBehaviour(t *testing.T) {
	cfg := Config{}
	cfg.SetDefaults()

	require.NotNil(t, cfg.FeatureFlags)
	require.Equal(t, "off", cfg.FeatureFlags.TestFeature)

	cfg = Config{
		FeatureFlags: &FeatureFlags{
			TestFeature: "somevalue",
		},
	}
	cfg.SetDefaults()
	require.NotNil(t, cfg.FeatureFlags)
	require.Equal(t, "somevalue", cfg.FeatureFlags.TestFeature)
}

func TestConfigImportSettingsDefaults(t *testing.T) {
	cfg := Config{}
	cfg.SetDefaults()

	require.Equal(t, "./import", *cfg.ImportSettings.Directory)
	require.Equal(t, 30, *cfg.ImportSettings.RetentionDays)
}

func TestConfigImportSettingsIsValid(t *testing.T) {
	cfg := Config{}
	cfg.SetDefaults()

	appErr := cfg.ImportSettings.isValid()
	require.Nil(t, appErr)

	*cfg.ImportSettings.Directory = ""
	appErr = cfg.ImportSettings.isValid()
	require.NotNil(t, appErr)
	require.Equal(t, "model.config.is_valid.import.directory.app_error", appErr.Id)

	cfg.SetDefaults()

	*cfg.ImportSettings.RetentionDays = 0
	appErr = cfg.ImportSettings.isValid()
	require.NotNil(t, appErr)
	require.Equal(t, "model.config.is_valid.import.retention_days_too_low.app_error", appErr.Id)
}

func TestConfigExportSettingsDefaults(t *testing.T) {
	cfg := Config{}
	cfg.SetDefaults()

	require.Equal(t, "./export", *cfg.ExportSettings.Directory)
	require.Equal(t, 30, *cfg.ExportSettings.RetentionDays)
}

func TestConfigExportSettingsIsValid(t *testing.T) {
	cfg := Config{}
	cfg.SetDefaults()

	appErr := cfg.ExportSettings.isValid()
	require.Nil(t, appErr)

	*cfg.ExportSettings.Directory = ""
	appErr = cfg.ExportSettings.isValid()
	require.NotNil(t, appErr)
	require.Equal(t, "model.config.is_valid.export.directory.app_error", appErr.Id)

	cfg.SetDefaults()

	*cfg.ExportSettings.RetentionDays = 0
	appErr = cfg.ExportSettings.isValid()
	require.NotNil(t, appErr)
	require.Equal(t, "model.config.is_valid.export.retention_days_too_low.app_error", appErr.Id)
}

func TestConfigServiceSettingsIsValid(t *testing.T) {
	t.Run("local socket file should exist if local mode enabled", func(t *testing.T) {
		cfg := Config{}
		cfg.SetDefaults()

		appErr := cfg.ServiceSettings.isValid()
		require.Nil(t, appErr)

		*cfg.ServiceSettings.EnableLocalMode = false
		// we don't need to check as local mode is not enabled
		*cfg.ServiceSettings.LocalModeSocketLocation = "an_invalid_path.socket"
		appErr = cfg.ServiceSettings.isValid()
		require.Nil(t, appErr)

		// now we can check if the file exist or not
		*cfg.ServiceSettings.EnableLocalMode = true
		*cfg.ServiceSettings.LocalModeSocketLocation = "/invalid_directory/mattermost_local.socket"
		appErr = cfg.ServiceSettings.isValid()
		require.NotNil(t, appErr)
		require.Equal(t, "model.config.is_valid.local_mode_socket.app_error", appErr.Id)
	})

	t.Run("CRT settings should have consistent values", func(t *testing.T) {
		cfg := Config{}
		cfg.SetDefaults()

		appErr := cfg.ServiceSettings.isValid()
		require.Nil(t, appErr)

		*cfg.ServiceSettings.CollapsedThreads = CollapsedThreadsDisabled
		appErr = cfg.ServiceSettings.isValid()
		require.Nil(t, appErr)

		*cfg.ServiceSettings.ThreadAutoFollow = false
		appErr = cfg.ServiceSettings.isValid()
		require.Nil(t, appErr)

		*cfg.ServiceSettings.CollapsedThreads = CollapsedThreadsDefaultOff
		appErr = cfg.ServiceSettings.isValid()
		require.NotNil(t, appErr)
		require.Equal(t, "model.config.is_valid.collapsed_threads.autofollow.app_error", appErr.Id)

		*cfg.ServiceSettings.CollapsedThreads = CollapsedThreadsDefaultOn
		appErr = cfg.ServiceSettings.isValid()
		require.NotNil(t, appErr)
		require.Equal(t, "model.config.is_valid.collapsed_threads.autofollow.app_error", appErr.Id)

		*cfg.ServiceSettings.CollapsedThreads = CollapsedThreadsAlwaysOn
		appErr = cfg.ServiceSettings.isValid()
		require.NotNil(t, appErr)
		require.Equal(t, "model.config.is_valid.collapsed_threads.autofollow.app_error", appErr.Id)

		*cfg.ServiceSettings.ThreadAutoFollow = true
		*cfg.ServiceSettings.CollapsedThreads = "test_status"
		appErr = cfg.ServiceSettings.isValid()
		require.NotNil(t, appErr)
		require.Equal(t, "model.config.is_valid.collapsed_threads.app_error", appErr.Id)
	})

	t.Run("DCR redirect URI allowlist validation", func(t *testing.T) {
		cfg := Config{}
		cfg.SetDefaults()

		// Valid allowlist
		cfg.ServiceSettings.DCRRedirectURIAllowlist = []string{"https://example.com/**", "https://*.test.com/callback", "http://localhost:*"}
		appErr := cfg.ServiceSettings.isValid()
		require.Nil(t, appErr)

		// Custom URI schemes used by desktop OAuth clients are accepted
		cfg.ServiceSettings.DCRRedirectURIAllowlist = []string{"cursor://anysphere.cursor-mcp/oauth/callback", "com.example.app://callback/**"}
		appErr = cfg.ServiceSettings.isValid()
		require.Nil(t, appErr)

		// Empty/whitespace entry rejected
		cfg.ServiceSettings.DCRRedirectURIAllowlist = []string{"https://ok.com/**", "  ", "https://also.com/cb"}
		appErr = cfg.ServiceSettings.isValid()
		require.NotNil(t, appErr)
		require.Equal(t, "model.config.is_valid.dcr_redirect_uri_allowlist.app_error", appErr.Id)

		// Scheme without a host rejected
		cfg.ServiceSettings.DCRRedirectURIAllowlist = []string{"cursor://"}
		appErr = cfg.ServiceSettings.isValid()
		require.NotNil(t, appErr)
		require.Equal(t, "model.config.is_valid.dcr_redirect_uri_allowlist.app_error", appErr.Id)

		// Opaque URI without a host rejected
		cfg.ServiceSettings.DCRRedirectURIAllowlist = []string{"javascript:alert(1)"}
		appErr = cfg.ServiceSettings.isValid()
		require.NotNil(t, appErr)
		require.Equal(t, "model.config.is_valid.dcr_redirect_uri_allowlist.app_error", appErr.Id)

		// Malformed pattern (too short) rejected
		cfg.ServiceSettings.DCRRedirectURIAllowlist = []string{"https://"}
		appErr = cfg.ServiceSettings.isValid()
		require.NotNil(t, appErr)
		require.Equal(t, "model.config.is_valid.dcr_redirect_uri_allowlist.app_error", appErr.Id)

		// Malformed wildcard expression rejected
		cfg.ServiceSettings.DCRRedirectURIAllowlist = []string{"https://example.com/***"}
		appErr = cfg.ServiceSettings.isValid()
		require.NotNil(t, appErr)
		require.Equal(t, "model.config.is_valid.dcr_redirect_uri_allowlist.app_error", appErr.Id)
	})
}

func TestConfigDefaultCallsPluginState(t *testing.T) {
	t.Run("should enable Calls plugin by default on self-hosted", func(t *testing.T) {
		c1 := Config{}
		c1.SetDefaults()

		assert.True(t, c1.PluginSettings.PluginStates["com.mattermost.calls"].Enable)
	})

	t.Run("should enable Calls plugin by default on Cloud", func(t *testing.T) {
		// t.Setenv prevents t.Parallel — env var has no config equivalent
		t.Setenv("MM_CLOUD_INSTALLATION_ID", "test")
		c1 := Config{}
		c1.SetDefaults()

		assert.True(t, c1.PluginSettings.PluginStates["com.mattermost.calls"].Enable)
	})

	t.Run("should not re-enable Calls plugin after it has been disabled", func(t *testing.T) {
		c1 := Config{
			PluginSettings: PluginSettings{
				PluginStates: map[string]*PluginState{
					"com.mattermost.calls": {
						Enable: false,
					},
				},
			},
		}

		c1.SetDefaults()
		assert.False(t, c1.PluginSettings.PluginStates["com.mattermost.calls"].Enable)
	})
}

func TestConfigDefaultAIPluginState(t *testing.T) {
	t.Run("should enable AI plugin by default on self-hosted", func(t *testing.T) {
		c1 := Config{}
		c1.SetDefaults()

		assert.True(t, c1.PluginSettings.PluginStates["mattermost-ai"].Enable)
	})

	t.Run("should enable AI plugin by default on Cloud", func(t *testing.T) {
		// t.Setenv prevents t.Parallel — env var has no config equivalent
		t.Setenv("MM_CLOUD_INSTALLATION_ID", "test")
		c1 := Config{}
		c1.SetDefaults()

		assert.True(t, c1.PluginSettings.PluginStates["mattermost-ai"].Enable)
	})

	t.Run("should not re-enable AI plugin after it has been disabled", func(t *testing.T) {
		c1 := Config{
			PluginSettings: PluginSettings{
				PluginStates: map[string]*PluginState{
					"mattermost-ai": {
						Enable: false,
					},
				},
			},
		}

		c1.SetDefaults()
		assert.False(t, c1.PluginSettings.PluginStates["mattermost-ai"].Enable)
	})
}

func TestConfigGetMessageRetentionHours(t *testing.T) {
	tests := []struct {
		name   string
		config Config
		value  int
	}{
		{
			name:   "should return MessageRetentionDays config value in hours by default",
			config: Config{},
			value:  8760,
		},
		{
			name: "should return MessageRetentionHours config value",
			config: Config{
				DataRetentionSettings: DataRetentionSettings{
					MessageRetentionHours: new(48),
				},
			},
			value: 48,
		},
		{
			name: "should return MessageRetentionHours config value",
			config: Config{
				DataRetentionSettings: DataRetentionSettings{
					MessageRetentionDays:  new(50),
					MessageRetentionHours: new(48),
				},
			},
			value: 48,
		},
		{
			name: "should return MessageRetentionDays config value in hours",
			config: Config{
				DataRetentionSettings: DataRetentionSettings{
					MessageRetentionDays:  new(50),
					MessageRetentionHours: new(0),
				},
			},
			value: 1200,
		},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			test.config.SetDefaults()

			require.Equal(t, test.value, test.config.DataRetentionSettings.GetMessageRetentionHours())
		})
	}
}

func TestConfigGetFileRetentionHours(t *testing.T) {
	tests := []struct {
		name   string
		config Config
		value  int
	}{
		{
			name:   "should return FileRetentionDays config value in hours by default",
			config: Config{},
			value:  8760,
		},
		{
			name: "should return FileRetentionHours config value",
			config: Config{
				DataRetentionSettings: DataRetentionSettings{
					FileRetentionHours: new(48),
				},
			},
			value: 48,
		},
		{
			name: "should return FileRetentionHours config value",
			config: Config{
				DataRetentionSettings: DataRetentionSettings{
					FileRetentionDays:  new(50),
					FileRetentionHours: new(48),
				},
			},
			value: 48,
		},
		{
			name: "should return FileRetentionDays config value in hours",
			config: Config{
				DataRetentionSettings: DataRetentionSettings{
					FileRetentionDays:  new(50),
					FileRetentionHours: new(0),
				},
			},
			value: 1200,
		},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			test.config.SetDefaults()

			require.Equal(t, test.value, test.config.DataRetentionSettings.GetFileRetentionHours())
		})
	}
}

func TestDataRetentionSettingsIsValid(t *testing.T) {
	for _, tc := range []struct {
		name   string
		mutate func(*DataRetentionSettings)
		errID  string
	}{
		{
			name: "BatchSize zero",
			mutate: func(settings *DataRetentionSettings) {
				settings.BatchSize = NewPointer(0)
			},
			errID: "model.config.is_valid.positive_number.app_error",
		},
		{
			name: "TimeBetweenBatchesMilliseconds negative",
			mutate: func(settings *DataRetentionSettings) {
				settings.TimeBetweenBatchesMilliseconds = NewPointer(-1)
			},
			errID: "model.config.is_valid.non_negative_number.app_error",
		},
		{
			name: "RetentionIdsBatchSize zero",
			mutate: func(settings *DataRetentionSettings) {
				settings.RetentionIdsBatchSize = NewPointer(0)
			},
			errID: "model.config.is_valid.positive_number.app_error",
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			settings := &DataRetentionSettings{}
			settings.SetDefaults()
			tc.mutate(settings)

			appErr := settings.isValid()
			require.NotNil(t, appErr)
			require.Equal(t, tc.errID, appErr.Id)
		})
	}
}

func TestConfigDefaultConnectedWorkspacesSettings(t *testing.T) {
	t.Run("if the config is new, default values should be established", func(t *testing.T) {
		c := Config{}
		c.SetDefaults()
		require.False(t, *c.ConnectedWorkspacesSettings.EnableSharedChannels)
		require.False(t, *c.ConnectedWorkspacesSettings.EnableRemoteClusterService)
	})

	t.Run("if the config is being updated and server federation settings had no values, experimental settings values should be migrated", func(t *testing.T) {
		c := Config{}
		c.SetDefaults()
		c.ConnectedWorkspacesSettings = ConnectedWorkspacesSettings{}
		c.ExperimentalSettings.EnableSharedChannels = new(true)
		c.ExperimentalSettings.EnableRemoteClusterService = new(false)

		c.SetDefaults()
		require.True(t, *c.ConnectedWorkspacesSettings.EnableSharedChannels)
		require.False(t, *c.ConnectedWorkspacesSettings.EnableRemoteClusterService)
	})

	t.Run("if the config is being updated and server federation settings already have values, they should not change", func(t *testing.T) {
		c := Config{}
		c.SetDefaults()
		c.ConnectedWorkspacesSettings.EnableSharedChannels = new(false)
		c.ConnectedWorkspacesSettings.EnableRemoteClusterService = new(true)
		c.ExperimentalSettings.EnableSharedChannels = new(true)
		c.ExperimentalSettings.EnableRemoteClusterService = new(false)

		c.SetDefaults()
		require.False(t, *c.ConnectedWorkspacesSettings.EnableSharedChannels)
		require.True(t, *c.ConnectedWorkspacesSettings.EnableRemoteClusterService)
	})
}

func TestConnectedWorkspacesSettingsIsValid(t *testing.T) {
	t.Run("defaults are valid", func(t *testing.T) {
		c := Config{}
		c.SetDefaults()

		require.Nil(t, c.ConnectedWorkspacesSettings.isValid())
	})

	for _, tc := range []struct {
		name   string
		mutate func(*ConnectedWorkspacesSettings)
	}{
		{
			name: "GlobalUserSyncBatchSize zero",
			mutate: func(settings *ConnectedWorkspacesSettings) {
				settings.GlobalUserSyncBatchSize = NewPointer(0)
			},
		},
		{
			name: "MaxPostsPerSync zero",
			mutate: func(settings *ConnectedWorkspacesSettings) {
				settings.MaxPostsPerSync = NewPointer(0)
			},
		},
		{
			name: "MemberSyncBatchSize zero",
			mutate: func(settings *ConnectedWorkspacesSettings) {
				settings.MemberSyncBatchSize = NewPointer(0)
			},
		},
		{
			name: "MemberSyncBatchSize negative",
			mutate: func(settings *ConnectedWorkspacesSettings) {
				settings.MemberSyncBatchSize = NewPointer(-1)
			},
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			c := Config{}
			c.SetDefaults()
			tc.mutate(&c.ConnectedWorkspacesSettings)

			appErr := c.ConnectedWorkspacesSettings.isValid()
			require.NotNil(t, appErr)
			require.Equal(t, "model.config.is_valid.connected_workspaces.batch_size.app_error", appErr.Id)
		})
	}
}

func TestExperimentalAuditSettingsIsValid(t *testing.T) {
	t.Parallel()

	for name, test := range map[string]struct {
		ExperimentalAuditSettings ExperimentalAuditSettings
		ExpectError               bool
	}{
		"empty settings": {
			ExperimentalAuditSettings: ExperimentalAuditSettings{},
			ExpectError:               false,
		},
		"file enabled with empty filename": {
			ExperimentalAuditSettings: ExperimentalAuditSettings{
				FileEnabled: new(true),
				FileName:    new(""),
			},
			ExpectError: true,
		},
		"file enabled with valid filename": {
			ExperimentalAuditSettings: ExperimentalAuditSettings{
				FileEnabled: new(true),
				FileName:    new("audit.log"),
			},
			ExpectError: false,
		},
		"AdvancedLoggingJSON has JSON error ": {
			ExperimentalAuditSettings: ExperimentalAuditSettings{
				AdvancedLoggingJSON: json.RawMessage(`
				{
					"foo": "bar",
				`),
			},
			ExpectError: true,
		},
		"AdvancedLoggingJSON has missing target": {
			ExperimentalAuditSettings: ExperimentalAuditSettings{
				AdvancedLoggingJSON: json.RawMessage(`
				{
					"foo": "bar",
				}
				`),
			},
			ExpectError: true,
		},
		"AdvancedLoggingJSON has an unknown Type": {
			ExperimentalAuditSettings: ExperimentalAuditSettings{
				AdvancedLoggingJSON: json.RawMessage(`
				{
					"console-log": {
						"Type": "XYZ",
						"Format": "json",
						"Levels": [
							{ "id": 100, "name": "audit-api" },
							{ "id": 101, "name": "audit-content" },
							{ "id": 102, "name": "audit-permissions" },
							{ "id": 103, "name": "audit-cli" }
						],
						"Options": {
							"Out": "stdout"
						},
						"MaxQueueSize": 1000
					}
				}
				`),
			},
			ExpectError: true,
		},
		"AdvancedLoggingJSON is valid": {
			ExperimentalAuditSettings: ExperimentalAuditSettings{
				AdvancedLoggingJSON: json.RawMessage(`
				{
					"console-log": {
						"Type": "console",
						"Format": "json",
						"Levels": [
							{ "id": 100, "name": "audit-api" },
							{ "id": 101, "name": "audit-content" },
							{ "id": 102, "name": "audit-permissions" },
							{ "id": 103, "name": "audit-cli" }
						],
						"Options": {
							"Out": "stdout"
						},
						"MaxQueueSize": 1000
					}
				}
				`),
			},
			ExpectError: false,
		},

		// audit-delivery is not part of the default audit file target, but admins must be
		// able to bind an advanced logging target to it.
		"AdvancedLoggingJSON with the audit-delivery level is valid": {
			ExperimentalAuditSettings: ExperimentalAuditSettings{
				AdvancedLoggingJSON: json.RawMessage(`
				{
					"delivery-log": {
						"Type": "console",
						"Format": "json",
						"Levels": [
							{ "id": 104, "name": "audit-delivery" }
						],
						"Options": {
							"Out": "stdout"
						},
						"MaxQueueSize": 1000
					}
				}
				`),
			},
			ExpectError: false,
		},

		"AdvancedLoggingJSON with standard log levels": {
			ExperimentalAuditSettings: ExperimentalAuditSettings{
				AdvancedLoggingJSON: json.RawMessage(`
				{
					"console-log": {
						"Type": "console",
						"Format": "json",
						"Levels": [
							{"ID": 5, "Name": "debug", "Stacktrace": false},
							{"ID": 4, "Name": "info", "Stacktrace": false, "color": 36},
							{"ID": 3, "Name": "warn", "Stacktrace": false, "color": 33},
							{"ID": 2, "Name": "error", "Stacktrace": true, "color": 31}
						],
						"Options": {
							"Out": "stdout"
						},
						"MaxQueueSize": 1000
					}
				}
				`),
			},
			ExpectError: true,
		},
		"AdvancedLoggingJSON with unknown log level": {
			ExperimentalAuditSettings: ExperimentalAuditSettings{
				AdvancedLoggingJSON: json.RawMessage(`
				{
					"audit-log": {
						"Type": "console",
						"Format": "json",
						"Levels": [
							{"ID": 999, "Name": "info", "Stacktrace": false}
						],
						"Options": {
							"Out": "stdout"
						},
						"MaxQueueSize": 1000
					}
				}
				`),
			},
			ExpectError: true,
		},
	} {
		t.Run(name, func(t *testing.T) {
			test.ExperimentalAuditSettings.SetDefaults()

			appErr := test.ExperimentalAuditSettings.isValid()
			if test.ExpectError {
				require.NotNil(t, appErr)
			} else {
				require.Nil(t, appErr)
			}
		})
	}
}

func TestAdvancedLoggingJSONCertAndFileTargets(t *testing.T) {
	syslogUnavailable := runtime.GOOS == "windows" || runtime.GOOS == "plan9"

	tests := []struct {
		name  string
		audit bool
		kind  string
	}{
		{name: "log settings results match", kind: "match"},
		{name: "audit settings results match", audit: true, kind: "match"},
		{name: "log settings connection is not accepted", kind: "connection"},
		{name: "audit settings connection is not accepted", audit: true, kind: "connection"},
		{name: "log settings file target", kind: "file"},
		{name: "audit settings file target", audit: true, kind: "file"},
		{name: "log settings console target", kind: "console"},
		{name: "audit settings console target", audit: true, kind: "console"},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			if tc.kind != "file" && tc.kind != "console" && syslogUnavailable {
				t.Skip("syslog target is unavailable on this platform")
			}

			switch tc.kind {
			case "match":
				port := closedTCPPort(t)
				certPEM, _ := newTestCertPEM(t)
				dir := t.TempDir()
				missing := filepath.Join(dir, "missing.pem")
				nonPEM := filepath.Join(dir, "note.pem")
				require.NoError(t, os.WriteFile(nonPEM, []byte("not a certificate\n"), 0600))
				pemPath := filepath.Join(dir, "cert.pem")
				require.NoError(t, os.WriteFile(pemPath, certPEM, 0600))

				outcomes := make([]advancedLoggingOutcome, 0, 3)
				for _, cert := range []string{missing, nonPEM, pemPath} {
					raw := advancedLoggingTargetJSON(t, "syslog", tc.audit, map[string]any{
						"host":     "127.0.0.1",
						"port":     port,
						"tls":      true,
						"cert":     cert,
						"insecure": true,
					})
					outcomes = append(outcomes, advancedLoggingOutcomeOf(validateAdvancedLoggingJSON(tc.audit, raw)))
				}
				require.Equal(t, []advancedLoggingOutcome{outcomes[0], outcomes[0], outcomes[0]}, outcomes, "the three results match")
			case "connection":
				certPEM, _ := newTestCertPEM(t)
				pemPath := filepath.Join(t.TempDir(), "cert.pem")
				require.NoError(t, os.WriteFile(pemPath, certPEM, 0600))

				listener, err := net.Listen("tcp", "127.0.0.1:0")
				require.NoError(t, err)
				t.Cleanup(func() { _ = listener.Close() })

				accepted := make(chan struct{}, 1)
				go func() {
					conn, accErr := listener.Accept()
					if accErr != nil {
						return
					}
					accepted <- struct{}{}
					_ = conn.Close()
				}()

				raw := advancedLoggingTargetJSON(t, "syslog", tc.audit, map[string]any{
					"host":     "127.0.0.1",
					"port":     listener.Addr().(*net.TCPAddr).Port,
					"tls":      true,
					"cert":     pemPath,
					"insecure": true,
				})
				_ = validateAdvancedLoggingJSON(tc.audit, raw)

				select {
				case <-accepted:
					require.FailNow(t, "a connection is not accepted")
				case <-time.After(200 * time.Millisecond):
				}
			case "file":
				filename := filepath.Join(t.TempDir(), "app.log")
				raw := advancedLoggingTargetJSON(t, "file", tc.audit, map[string]any{
					"filename": filename,
				})
				require.Nil(t, validateAdvancedLoggingJSON(tc.audit, raw), "a file target is accepted")
			case "console":
				raw := advancedLoggingTargetJSON(t, "console", tc.audit, map[string]any{
					"out": "stdout",
				})
				require.Nil(t, validateAdvancedLoggingJSON(tc.audit, raw), "a console target is accepted")
			default:
				require.FailNow(t, "unknown case "+tc.kind)
			}
		})
	}
}

type advancedLoggingLevel struct {
	ID   int    `json:"id"`
	Name string `json:"name"`
}

type advancedLoggingOutcome struct {
	id   string
	text string
}

func advancedLoggingLevels(audit bool) []advancedLoggingLevel {
	if audit {
		return []advancedLoggingLevel{{ID: 100, Name: "audit-api"}}
	}
	return []advancedLoggingLevel{{ID: 2, Name: "error"}}
}

func advancedLoggingTargetJSON(t *testing.T, targetType string, audit bool, options map[string]any) json.RawMessage {
	t.Helper()

	raw, err := json.Marshal(map[string]any{
		"t": map[string]any{
			"type":    targetType,
			"format":  "json",
			"levels":  advancedLoggingLevels(audit),
			"options": options,
		},
	})
	require.NoError(t, err)
	return raw
}

func validateAdvancedLoggingJSON(audit bool, raw json.RawMessage) *AppError {
	if audit {
		settings := ExperimentalAuditSettings{AdvancedLoggingJSON: raw}
		settings.SetDefaults()
		return settings.isValid()
	}
	settings := LogSettings{AdvancedLoggingJSON: raw}
	settings.SetDefaults()
	return settings.isValid()
}

func advancedLoggingOutcomeOf(appErr *AppError) advancedLoggingOutcome {
	if appErr == nil {
		return advancedLoggingOutcome{}
	}
	text := ""
	if wrapped := appErr.Unwrap(); wrapped != nil {
		text = wrapped.Error()
	}
	return advancedLoggingOutcome{id: appErr.Id, text: text}
}

func closedTCPPort(t *testing.T) int {
	t.Helper()

	listener, err := net.Listen("tcp", "127.0.0.1:0")
	require.NoError(t, err)
	port := listener.Addr().(*net.TCPAddr).Port
	require.NoError(t, listener.Close())
	return port
}

func newTestCertPEM(t *testing.T) (certPEM, keyPEM []byte) {
	t.Helper()

	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	require.NoError(t, err)

	template := &x509.Certificate{
		SerialNumber: big.NewInt(1),
		NotBefore:    time.Now().Add(-time.Hour),
		NotAfter:     time.Now().Add(time.Hour),
		IPAddresses:  []net.IP{net.ParseIP("127.0.0.1")},
		KeyUsage:     x509.KeyUsageDigitalSignature,
		ExtKeyUsage:  []x509.ExtKeyUsage{x509.ExtKeyUsageServerAuth},
	}
	der, err := x509.CreateCertificate(rand.Reader, template, template, &key.PublicKey, key)
	require.NoError(t, err)

	certPEM = pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: der})
	keyBytes, err := x509.MarshalECPrivateKey(key)
	require.NoError(t, err)
	keyPEM = pem.EncodeToMemory(&pem.Block{Type: "EC PRIVATE KEY", Bytes: keyBytes})
	return certPEM, keyPEM
}

func TestFilterConfig(t *testing.T) {
	t.Run("should clear default values", func(t *testing.T) {
		cfg := &Config{}
		cfg.SetDefaults()

		m, err := FilterConfig(cfg, ConfigFilterOptions{
			GetConfigOptions: GetConfigOptions{
				RemoveDefaults: true,
			},
		})
		require.NoError(t, err)
		require.Empty(t, m)

		cfg.ServiceSettings = ServiceSettings{
			EnableLocalMode: new(true),
		}

		m, err = FilterConfig(cfg, ConfigFilterOptions{
			GetConfigOptions: GetConfigOptions{
				RemoveDefaults: true,
			},
		})
		require.NoError(t, err)
		require.NotEmpty(t, m)
		require.Equal(t, true, m["ServiceSettings"].(map[string]any)["EnableLocalMode"])
	})

	t.Run("should clear masked config values", func(t *testing.T) {
		cfg := &Config{}
		cfg.SetDefaults()

		dsn := "somedb://user:password@localhost:5432/mattermost"
		cfg.SqlSettings.DataSource = new(dsn)

		m, err := FilterConfig(cfg, ConfigFilterOptions{
			GetConfigOptions: GetConfigOptions{
				RemoveDefaults: true,
			},
		})
		require.NoError(t, err)
		require.NotEmpty(t, m)
		require.Equal(t, dsn, m["SqlSettings"].(map[string]any)["DataSource"])

		cfg.Sanitize(nil, nil)
		m, err = FilterConfig(cfg, ConfigFilterOptions{
			GetConfigOptions: GetConfigOptions{
				RemoveDefaults: true,
			},
		})
		require.NoError(t, err)
		require.NotEmpty(t, m)
		require.Equal(t, FakeSetting, m["SqlSettings"].(map[string]any)["DataSource"])

		cfg.Sanitize(nil, nil)
		m, err = FilterConfig(cfg, ConfigFilterOptions{
			GetConfigOptions: GetConfigOptions{
				RemoveDefaults: true,
				RemoveMasked:   true,
			},
		})
		require.NoError(t, err)
		require.Empty(t, m)

		cfg.SqlSettings.DriverName = new("postgresql")
		m, err = FilterConfig(cfg, ConfigFilterOptions{
			GetConfigOptions: GetConfigOptions{
				RemoveDefaults: true,
				RemoveMasked:   true,
			},
		})
		require.NoError(t, err)
		require.NotEmpty(t, m)
		require.Equal(t, "postgresql", m["SqlSettings"].(map[string]any)["DriverName"])
	})

	t.Run("should not clear non primitive types", func(t *testing.T) {
		cfg := &Config{}
		cfg.SetDefaults()

		cfg.TeamSettings.ExperimentalDefaultChannels = []string{"ch-a", "ch-b"}
		m, err := FilterConfig(cfg, ConfigFilterOptions{
			GetConfigOptions: GetConfigOptions{
				RemoveDefaults: true,
			},
		})
		require.NoError(t, err)
		require.NotEmpty(t, m)
		require.ElementsMatch(t, []string{"ch-a", "ch-b"}, m["TeamSettings"].(map[string]any)["ExperimentalDefaultChannels"])
	})

	t.Run("should be able to handle nil values", func(t *testing.T) {
		var cfg *Config

		m, err := FilterConfig(cfg, ConfigFilterOptions{
			GetConfigOptions: GetConfigOptions{
				RemoveDefaults: true,
			},
		})
		require.NoError(t, err)
		require.Empty(t, m)
	})

	t.Run("should be able to handle float64 values", func(t *testing.T) {
		cfg := &Config{}
		cfg.SetDefaults()
		cfg.PluginSettings.Plugins = map[string]map[string]any{
			"com.mattermost.plugin-a": {
				"setting": 1.0,
			},
		}

		m, err := FilterConfig(cfg, ConfigFilterOptions{
			GetConfigOptions: GetConfigOptions{
				RemoveDefaults: true,
			},
		})
		require.NoError(t, err)
		require.Equal(t, 1.0, m["PluginSettings"].(map[string]any)["Plugins"].(map[string]any)["com.mattermost.plugin-a"].(map[string]any)["setting"])
	})

	t.Run("should be able to filter specific tag", func(t *testing.T) {
		cfg := &Config{}
		cfg.SetDefaults()

		m, err := FilterConfig(cfg, ConfigFilterOptions{
			GetConfigOptions: GetConfigOptions{},
			TagFilters: []FilterTag{
				{
					TagType: ConfigAccessTagType,
					TagName: ConfigAccessTagCloudRestrictable,
				},
			},
		})
		require.NoError(t, err)
		require.NotEmpty(t, m)

		fileSettings, ok := m["FileSettings"]
		require.True(t, ok)

		enableFileAttachments, ok := fileSettings.(map[string]any)["EnableFileAttachments"]
		require.True(t, ok)
		require.Equal(t, true, enableFileAttachments)

		// All fields of SqlSettings are ConfigAccessTagCloudRestrictable
		_, ok = m["SqlSettings"]
		require.False(t, ok)
	})

	t.Run("should be able to filter multiple tags", func(t *testing.T) {
		cfg := &Config{}
		cfg.SetDefaults()

		m, err := FilterConfig(cfg, ConfigFilterOptions{
			GetConfigOptions: GetConfigOptions{},
			TagFilters: []FilterTag{
				{
					TagType: ConfigAccessTagType,
					TagName: "site_file_sharing_and_downloads",
				},
				{
					TagType: ConfigAccessTagType,
					TagName: ConfigAccessTagCloudRestrictable,
				},
			},
		})
		require.NoError(t, err)
		require.NotEmpty(t, m)

		fileSettings, ok := m["FileSettings"]
		require.True(t, ok)
		// EnableFileAttachments has "site_file_sharing_and_downloads" tag
		_, ok = fileSettings.(map[string]any)["EnableFileAttachments"]
		require.False(t, ok)

		// All fields of SqlSettings are ConfigAccessTagCloudRestrictable
		_, ok = m["SqlSettings"]
		require.False(t, ok)
	})
}

func TestAutoTranslationSettingsDefaults(t *testing.T) {
	t.Run("should set default values", func(t *testing.T) {
		c := Config{}
		c.SetDefaults()

		require.False(t, *c.AutoTranslationSettings.Enable)
		require.Equal(t, "", *c.AutoTranslationSettings.Provider)
		require.Equal(t, 5000, *c.AutoTranslationSettings.TimeoutMs)
		require.Equal(t, "", *c.AutoTranslationSettings.LibreTranslate.URL)
		require.Equal(t, "", *c.AutoTranslationSettings.LibreTranslate.APIKey)
		// TODO: Enable Agents provider in future release
		// require.Equal(t, "", *c.AutoTranslationSettings.Agents.BotUserId)
	})
}

func TestAutoTranslationSettingsIsValid(t *testing.T) {
	testCases := []struct {
		name        string
		settings    AutoTranslationSettings
		expectError bool
		errorId     string
	}{
		{
			name: "disabled settings should be valid",
			settings: AutoTranslationSettings{
				Enable: new(false),
			},
			expectError: false,
		},
		{
			name: "enabled with no provider should fail",
			settings: AutoTranslationSettings{
				Enable:   new(true),
				Provider: nil,
			},
			expectError: true,
			errorId:     "model.config.is_valid.autotranslation.provider.app_error",
		},
		{
			name: "enabled with unsupported provider should fail",
			settings: AutoTranslationSettings{
				Enable:   new(true),
				Provider: new("unsupported"),
			},
			expectError: true,
			errorId:     "model.config.is_valid.autotranslation.provider.unsupported.app_error",
		},
		{
			name: "libretranslate without URL should fail",
			settings: AutoTranslationSettings{
				Enable:   new(true),
				Provider: new("libretranslate"),
				LibreTranslate: &LibreTranslateProviderSettings{
					URL: new(""),
				},
			},
			expectError: true,
			errorId:     "model.config.is_valid.autotranslation.libretranslate.url.app_error",
		},
		// TODO: Enable Agents provider in future release
		// {
		// 	name: "agents without bot user ID should fail",
		// 	settings: AutoTranslationSettings{
		// 		Enable:   NewPointer(true),
		// 		Provider: NewPointer("agents"),
		// 		Agents: &AgentsProviderSettings{
		// 			BotUserId: NewPointer(""),
		// 		},
		// 	},
		// 	expectError: true,
		// 	errorId:     "model.config.is_valid.autotranslation.agents.bot_user_id.app_error",
		// },
		{
			name: "valid libretranslate settings",
			settings: AutoTranslationSettings{
				Enable:   new(true),
				Provider: new("libretranslate"),
				LibreTranslate: &LibreTranslateProviderSettings{
					URL:    new("https://lt.example.com"),
					APIKey: new("optional-key"),
				},
			},
			expectError: false,
		},
		{
			name: "valid workers at 48",
			settings: AutoTranslationSettings{
				Enable:   new(true),
				Provider: new("libretranslate"),
				Workers:  new(48),
				LibreTranslate: &LibreTranslateProviderSettings{
					URL:    new("https://lt.example.com"),
					APIKey: new("optional-key"),
				},
			},
			expectError: false,
		},
		{
			name:    "invalid workers above 64",
			errorId: "model.config.is_valid.autotranslation.workers.app_error",
			settings: AutoTranslationSettings{
				Enable:   new(true),
				Provider: new("libretranslate"),
				Workers:  new(65),
				LibreTranslate: &LibreTranslateProviderSettings{
					URL:    new("https://lt.example.com"),
					APIKey: new("optional-key"),
				},
			},
			expectError: true,
		},
		// TODO: Enable Agents provider in future release
		// {
		// 	name: "valid agents settings",
		// 	settings: AutoTranslationSettings{
		// 		Enable:   NewPointer(true),
		// 		Provider: NewPointer("agents"),
		// 		Agents: &AgentsProviderSettings{
		// 			BotUserId: NewPointer("bot123"),
		// 		},
		// 	},
		// 	expectError: false,
		// },
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			tc.settings.SetDefaults()
			err := tc.settings.isValid()
			if tc.expectError {
				require.NotNil(t, err)
				require.Equal(t, tc.errorId, err.Id)
			} else {
				require.Nil(t, err)
			}
		})
	}
}

func TestConfigAccessTagsMapToValidPermissions(t *testing.T) {
	permissionMap := map[string]bool{}
	for _, p := range AllPermissions {
		permissionMap[p.Id] = true
	}

	specialTags := map[string]bool{
		ConfigAccessTagWriteRestrictable: true,
		ConfigAccessTagCloudRestrictable: true,
		ConfigAccessTagManageSystemWrite: true,
		ConfigAccessTagAnySysConsoleRead: true,
	}

	// Pre-existing tag issues tracked separately; skip to avoid blocking on known problems.
	knownIssues := map[string]bool{
		"Config.SqlSettings.ReplicaLagSettings.DataSource":       true,
		"Config.SqlSettings.ReplicaLagSettings.QueryAbsoluteLag": true,
		"Config.SqlSettings.ReplicaLagSettings.QueryTimeLag":     true,
	}

	var checkStruct func(t *testing.T, st reflect.Type, path string)
	checkStruct = func(t *testing.T, st reflect.Type, path string) {
		for field := range st.Fields() {
			fieldPath := path + "." + field.Name

			elemType := field.Type
			if elemType.Kind() == reflect.Pointer || elemType.Kind() == reflect.Slice {
				elemType = elemType.Elem()
			}
			if elemType.Kind() == reflect.Pointer {
				elemType = elemType.Elem()
			}
			if elemType.Kind() == reflect.Struct {
				checkStruct(t, elemType, fieldPath)
				continue
			}

			accessTag := field.Tag.Get("access")
			if accessTag == "" {
				continue
			}

			if knownIssues[fieldPath] {
				continue
			}

			for tagValue := range strings.SplitSeq(accessTag, ",") {
				tagValue = strings.TrimSpace(tagValue)
				if tagValue == "" || specialTags[tagValue] {
					continue
				}

				readID := "sysconsole_read_" + tagValue
				writeID := "sysconsole_write_" + tagValue
				assert.True(t, permissionMap[readID] || permissionMap[writeID],
					"Config field %s has access tag %q which does not map to any known permission (tried %s and %s)",
					fieldPath, tagValue, readID, writeID)
			}
		}
	}

	checkStruct(t, reflect.TypeFor[Config](), "Config")
}

func TestPasskeySettingsDefaults(t *testing.T) {
	c := Config{}
	c.SetDefaults()

	require.NotNil(t, c.ServiceSettings.EnablePasskeyEnrollment)
	require.False(t, *c.ServiceSettings.EnablePasskeyEnrollment)
	require.NotNil(t, c.ServiceSettings.PasskeyEnrollmentPrompt)
	require.Equal(t, PasskeyEnrollmentPromptAfterLogin, *c.ServiceSettings.PasskeyEnrollmentPrompt)
	require.NotNil(t, c.ServiceSettings.EnablePasskeyLogin)
	require.False(t, *c.ServiceSettings.EnablePasskeyLogin)
}

func TestMobileEphemeralModeSettingsDefaults(t *testing.T) {
	c := Config{}
	c.SetDefaults()

	require.False(t, *c.MobileEphemeralModeSettings.Enable)
	require.Equal(t, MobileEphemeralModeDefaultDisconnectionTimeoutSeconds, *c.MobileEphemeralModeSettings.DisconnectionTimeoutSeconds)
	require.Equal(t, MobileEphemeralModeDefaultOfflinePersistenceTimerHours, *c.MobileEphemeralModeSettings.OfflinePersistenceTimerHours)
	require.Equal(t, MobileEphemeralModeDefaultAutoCacheCleanupDays, *c.MobileEphemeralModeSettings.AutoCacheCleanupDays)
}

func TestMobileEphemeralModeSettingsIsValid(t *testing.T) {
	testCases := []struct {
		name        string
		settings    MobileEphemeralModeSettings
		expectError bool
		errorId     string
	}{
		{
			name: "disabled settings should be valid",
			settings: MobileEphemeralModeSettings{
				Enable: NewPointer(false),
			},
			expectError: false,
		},
		{
			name: "enabled with valid values",
			settings: MobileEphemeralModeSettings{
				Enable:                       NewPointer(true),
				DisconnectionTimeoutSeconds:  NewPointer(120),
				OfflinePersistenceTimerHours: NewPointer(24),
				AutoCacheCleanupDays:         NewPointer(7),
			},
			expectError: false,
		},
		{
			name: "invalid disconnection timeout above max",
			settings: MobileEphemeralModeSettings{
				Enable:                       NewPointer(true),
				DisconnectionTimeoutSeconds:  NewPointer(MobileEphemeralModeMaxDisconnectionTimeoutSeconds + 1),
				OfflinePersistenceTimerHours: NewPointer(0),
				AutoCacheCleanupDays:         NewPointer(0),
			},
			expectError: true,
			errorId:     "model.config.is_valid.mobile_ephemeral_mode.disconnection_timeout.app_error",
		},
		{
			name: "invalid offline persistence above max",
			settings: MobileEphemeralModeSettings{
				Enable:                       NewPointer(true),
				DisconnectionTimeoutSeconds:  NewPointer(60),
				OfflinePersistenceTimerHours: NewPointer(MobileEphemeralModeMaxOfflinePersistenceTimerHours + 1),
				AutoCacheCleanupDays:         NewPointer(0),
			},
			expectError: true,
			errorId:     "model.config.is_valid.mobile_ephemeral_mode.offline_persistence.app_error",
		},
		{
			name: "invalid auto cache cleanup above max",
			settings: MobileEphemeralModeSettings{
				Enable:                       NewPointer(true),
				DisconnectionTimeoutSeconds:  NewPointer(60),
				OfflinePersistenceTimerHours: NewPointer(0),
				AutoCacheCleanupDays:         NewPointer(MobileEphemeralModeMaxAutoCacheCleanupDays + 1),
			},
			expectError: true,
			errorId:     "model.config.is_valid.mobile_ephemeral_mode.auto_cache_cleanup.app_error",
		},
		{
			name: "invalid negative disconnection timeout",
			settings: MobileEphemeralModeSettings{
				Enable:                       NewPointer(true),
				DisconnectionTimeoutSeconds:  NewPointer(-1),
				OfflinePersistenceTimerHours: NewPointer(0),
				AutoCacheCleanupDays:         NewPointer(0),
			},
			expectError: true,
			errorId:     "model.config.is_valid.mobile_ephemeral_mode.disconnection_timeout.app_error",
		},
		{
			name: "invalid negative offline persistence",
			settings: MobileEphemeralModeSettings{
				Enable:                       NewPointer(true),
				DisconnectionTimeoutSeconds:  NewPointer(60),
				OfflinePersistenceTimerHours: NewPointer(-1),
				AutoCacheCleanupDays:         NewPointer(0),
			},
			expectError: true,
			errorId:     "model.config.is_valid.mobile_ephemeral_mode.offline_persistence.app_error",
		},
		{
			name: "invalid negative auto cache cleanup",
			settings: MobileEphemeralModeSettings{
				Enable:                       NewPointer(true),
				DisconnectionTimeoutSeconds:  NewPointer(60),
				OfflinePersistenceTimerHours: NewPointer(0),
				AutoCacheCleanupDays:         NewPointer(-1),
			},
			expectError: true,
			errorId:     "model.config.is_valid.mobile_ephemeral_mode.auto_cache_cleanup.app_error",
		},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			err := tc.settings.isValid()
			if tc.expectError {
				require.NotNil(t, err)
				require.Equal(t, tc.errorId, err.Id)
			} else {
				require.Nil(t, err)
			}
		})
	}
}

func TestNativeAppSettingsIsValid(t *testing.T) {
	t.Run("defaults are valid", func(t *testing.T) {
		cfg := Config{}
		cfg.SetDefaults()
		require.Nil(t, cfg.NativeAppSettings.AreDownloadLinksValid())
	})

	t.Run("empty string is valid (hides the menu item)", func(t *testing.T) {
		cfg := Config{}
		cfg.SetDefaults()
		*cfg.NativeAppSettings.AppDownloadLink = ""
		*cfg.NativeAppSettings.AndroidAppDownloadLink = ""
		*cfg.NativeAppSettings.IosAppDownloadLink = ""
		require.Nil(t, cfg.NativeAppSettings.AreDownloadLinksValid())
	})

	t.Run("valid https URLs are accepted", func(t *testing.T) {
		cfg := Config{}
		cfg.SetDefaults()
		*cfg.NativeAppSettings.AppDownloadLink = "https://example.com/download"
		*cfg.NativeAppSettings.AndroidAppDownloadLink = "https://play.google.com/store/apps/details?id=com.mattermost.rn"
		*cfg.NativeAppSettings.IosAppDownloadLink = "https://apps.apple.com/us/app/mattermost/id1257222717"
		require.Nil(t, cfg.NativeAppSettings.AreDownloadLinksValid())
	})

	t.Run("custom scheme URLs are accepted for enterprise use cases", func(t *testing.T) {
		cfg := Config{}
		cfg.SetDefaults()
		*cfg.NativeAppSettings.AppDownloadLink = "myapp://install/mattermost"
		require.Nil(t, cfg.NativeAppSettings.AreDownloadLinksValid())
	})

	t.Run("malformed AppDownloadLink is rejected", func(t *testing.T) {
		cfg := Config{}
		cfg.SetDefaults()
		*cfg.NativeAppSettings.AppDownloadLink = "http://://mattermost.com"
		appErr := cfg.NativeAppSettings.AreDownloadLinksValid()
		require.NotNil(t, appErr)
		require.Equal(t, "model.config.is_valid.native_app_settings.download_link.app_error", appErr.Id)
	})

	t.Run("malformed AndroidAppDownloadLink is rejected", func(t *testing.T) {
		cfg := Config{}
		cfg.SetDefaults()
		*cfg.NativeAppSettings.AndroidAppDownloadLink = "not-a-url"
		appErr := cfg.NativeAppSettings.AreDownloadLinksValid()
		require.NotNil(t, appErr)
		require.Equal(t, "model.config.is_valid.native_app_settings.download_link.app_error", appErr.Id)
	})

	t.Run("malformed IosAppDownloadLink is rejected", func(t *testing.T) {
		cfg := Config{}
		cfg.SetDefaults()
		*cfg.NativeAppSettings.IosAppDownloadLink = "not-a-url"
		appErr := cfg.NativeAppSettings.AreDownloadLinksValid()
		require.NotNil(t, appErr)
		require.Equal(t, "model.config.is_valid.native_app_settings.download_link.app_error", appErr.Id)
	})
}

func TestExperimentalSettingsEnableWatermarkDefault(t *testing.T) {
	t.Parallel()

	t.Run("EnableWatermark defaults to false", func(t *testing.T) {
		cfg := Config{}
		cfg.SetDefaults()
		require.NotNil(t, cfg.ExperimentalSettings.EnableWatermark)
		require.False(t, *cfg.ExperimentalSettings.EnableWatermark)
	})

	t.Run("SetDefaults does not overwrite explicit true value", func(t *testing.T) {
		cfg := Config{}
		cfg.ExperimentalSettings.EnableWatermark = new(true)
		cfg.SetDefaults()
		require.NotNil(t, cfg.ExperimentalSettings.EnableWatermark)
		require.True(t, *cfg.ExperimentalSettings.EnableWatermark)
	})
}

func TestElasticsearchSettingsSetDefaults(t *testing.T) {
	t.Run("EnableSearchPublicChannelsWithoutMembership defaults to true when nil", func(t *testing.T) {
		s := ElasticsearchSettings{}
		s.SetDefaults()
		require.True(t, *s.EnableSearchPublicChannelsWithoutMembership)
	})

	t.Run("EnableSearchPublicChannelsWithoutMembership preserves explicit false", func(t *testing.T) {
		s := ElasticsearchSettings{EnableSearchPublicChannelsWithoutMembership: NewPointer(false)}
		s.SetDefaults()
		require.False(t, *s.EnableSearchPublicChannelsWithoutMembership)
	})

	t.Run("EnableFileIndexing defaults to true when nil", func(t *testing.T) {
		s := ElasticsearchSettings{}
		s.SetDefaults()
		require.True(t, *s.EnableFileIndexing)
	})

	t.Run("EnableFileIndexing preserves explicit false", func(t *testing.T) {
		s := ElasticsearchSettings{EnableFileIndexing: NewPointer(false)}
		s.SetDefaults()
		require.False(t, *s.EnableFileIndexing)
	})
}

func TestElasticsearchSettingsIsValid(t *testing.T) {
	t.Run("defaults are valid", func(t *testing.T) {
		s := ElasticsearchSettings{}
		s.SetDefaults()

		require.Nil(t, s.isValid())
	})

	for _, tc := range []struct {
		name    string
		mutate  func(*ElasticsearchSettings)
		errorID string
	}{
		{
			name: "PostIndexShards zero",
			mutate: func(settings *ElasticsearchSettings) {
				settings.PostIndexShards = NewPointer(0)
			},
			errorID: "model.config.is_valid.elastic_search.index_shards.app_error",
		},
		{
			name: "ChannelIndexShards negative",
			mutate: func(settings *ElasticsearchSettings) {
				settings.ChannelIndexShards = NewPointer(-1)
			},
			errorID: "model.config.is_valid.elastic_search.index_shards.app_error",
		},
		{
			name: "UserIndexShards zero",
			mutate: func(settings *ElasticsearchSettings) {
				settings.UserIndexShards = NewPointer(0)
			},
			errorID: "model.config.is_valid.elastic_search.index_shards.app_error",
		},
		{
			name: "PostIndexReplicas negative",
			mutate: func(settings *ElasticsearchSettings) {
				settings.PostIndexReplicas = NewPointer(-1)
			},
			errorID: "model.config.is_valid.elastic_search.index_replicas.app_error",
		},
		{
			name: "ChannelIndexReplicas negative",
			mutate: func(settings *ElasticsearchSettings) {
				settings.ChannelIndexReplicas = NewPointer(-1)
			},
			errorID: "model.config.is_valid.elastic_search.index_replicas.app_error",
		},
		{
			name: "UserIndexReplicas negative",
			mutate: func(settings *ElasticsearchSettings) {
				settings.UserIndexReplicas = NewPointer(-1)
			},
			errorID: "model.config.is_valid.elastic_search.index_replicas.app_error",
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			s := ElasticsearchSettings{}
			s.SetDefaults()
			tc.mutate(&s)

			appErr := s.isValid()
			require.NotNil(t, appErr)
			require.Equal(t, tc.errorID, appErr.Id)
		})
	}
}

func TestTracingSettingsIsValid(t *testing.T) {
	const secret = "sentinel_secret"

	for name, tc := range map[string]struct {
		update func(*TracingSettings)
		errID  string
	}{
		"defaults": {update: func(s *TracingSettings) { *s.Enable = false; *s.OTLPEndpoint = "" }},
		"ignored while off": {update: func(s *TracingSettings) {
			*s.Enable = false
			*s.OTLPEndpoint = "not an endpoint"
		}},
		"ratio above 1 while off": {update: func(s *TracingSettings) {
			*s.Enable = false
			*s.SamplingRatio = 5
		}, errID: "tracing_sampling_ratio"},
		"hostname":              {update: func(s *TracingSettings) {}},
		"IPv4":                  {update: func(s *TracingSettings) { *s.OTLPEndpoint = "10.0.0.1:4317" }},
		"IPv6":                  {update: func(s *TracingSettings) { *s.OTLPEndpoint = "[::1]:4317" }},
		"no endpoint":           {update: func(s *TracingSettings) { *s.OTLPEndpoint = "" }, errID: "tracing_otlp_endpoint"},
		"no port":               {update: func(s *TracingSettings) { *s.OTLPEndpoint = "collector" }, errID: "tracing_otlp_endpoint"},
		"no host":               {update: func(s *TracingSettings) { *s.OTLPEndpoint = ":4317" }, errID: "tracing_otlp_endpoint"},
		"port zero":             {update: func(s *TracingSettings) { *s.OTLPEndpoint = "collector:0" }, errID: "tracing_otlp_endpoint"},
		"port too large":        {update: func(s *TracingSettings) { *s.OTLPEndpoint = "collector:65536" }, errID: "tracing_otlp_endpoint"},
		"named port":            {update: func(s *TracingSettings) { *s.OTLPEndpoint = "collector:grpc" }, errID: "tracing_otlp_endpoint"},
		"scheme":                {update: func(s *TracingSettings) { *s.OTLPEndpoint = "https://collector:4317" }, errID: "tracing_otlp_endpoint"},
		"path":                  {update: func(s *TracingSettings) { *s.OTLPEndpoint = "collector/v1:4317" }, errID: "tracing_otlp_endpoint"},
		"space":                 {update: func(s *TracingSettings) { *s.OTLPEndpoint = "my collector:4317" }, errID: "tracing_otlp_endpoint"},
		"username":              {update: func(s *TracingSettings) { *s.OTLPEndpoint = secret + "@collector:4317" }, errID: "tracing_otlp_endpoint"},
		"headers":               {update: func(s *TracingSettings) { *s.OTLPHeaders = "Authorization=Bearer%20abc, x-tenant=a=b," }},
		"header without value":  {update: func(s *TracingSettings) { *s.OTLPHeaders = secret }, errID: "tracing_otlp_headers"},
		"header without key":    {update: func(s *TracingSettings) { *s.OTLPHeaders = "=" + secret }, errID: "tracing_otlp_headers"},
		"header key with space": {update: func(s *TracingSettings) { *s.OTLPHeaders = "my key=" + secret }, errID: "tracing_otlp_headers"},
		"reserved header":       {update: func(s *TracingSettings) { *s.OTLPHeaders = "grpc-timeout=" + secret }, errID: "tracing_otlp_headers"},
		"bad header encoding":   {update: func(s *TracingSettings) { *s.OTLPHeaders = "a=%zz" + secret }, errID: "tracing_otlp_headers"},
		"header with newline":   {update: func(s *TracingSettings) { *s.OTLPHeaders = "a=" + secret + "%0A" }, errID: "tracing_otlp_headers"},
		"ratio 0":               {update: func(s *TracingSettings) { *s.SamplingRatio = 0 }},
		"ratio 1":               {update: func(s *TracingSettings) { *s.SamplingRatio = 1 }},
		"negative ratio":        {update: func(s *TracingSettings) { *s.SamplingRatio = -0.1 }, errID: "tracing_sampling_ratio"},
		"ratio above 1":         {update: func(s *TracingSettings) { *s.SamplingRatio = 1.1 }, errID: "tracing_sampling_ratio"},
		"ratio not a number":    {update: func(s *TracingSettings) { *s.SamplingRatio = math.NaN() }, errID: "tracing_sampling_ratio"},
	} {
		t.Run(name, func(t *testing.T) {
			cfg := Config{}
			cfg.SetDefaults()
			*cfg.TracingSettings.Enable = true
			*cfg.TracingSettings.OTLPEndpoint = "collector.example.com:4317"
			tc.update(&cfg.TracingSettings)

			appErr := cfg.IsValid()
			if tc.errID == "" {
				require.Nil(t, appErr)
				return
			}
			require.NotNil(t, appErr)
			assert.Equal(t, "model.config.is_valid."+tc.errID+".app_error", appErr.Id)
			assert.NotContains(t, appErr.Error(), secret)
		})
	}
}

func TestTracingSettingsDefaults(t *testing.T) {
	s := TracingSettings{}
	s.SetDefaults()
	assert.False(t, *s.Enable)
	assert.True(t, *s.IncludeUserAndSessionIDs)

	s = TracingSettings{IncludeUserAndSessionIDs: new(false)}
	s.SetDefaults()
	assert.False(t, *s.IncludeUserAndSessionIDs)
}

func TestTracingSettingsParseOTLPHeaders(t *testing.T) {
	s := TracingSettings{OTLPHeaders: new("Authorization=Bearer%20a%2Cb, x-tenant=a=b,")}
	headers, err := s.ParseOTLPHeaders()
	require.NoError(t, err)
	assert.Equal(t, map[string]string{"authorization": "Bearer a,b", "x-tenant": "a=b"}, headers)
}
