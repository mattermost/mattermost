// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

package healthcheck

import (
	"errors"
	"testing"
	"time"

	"github.com/mattermost/mattermost/server/public/model"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestConfigStringAndDataSourceFakeSettingGuard(t *testing.T) {
	t.Parallel()

	t.Run("mysql sanitization yields unavailable config string", func(t *testing.T) {
		cfg := &model.Config{}
		cfg.SqlSettings.DriverName = new("mysql")
		cfg.SqlSettings.DataSource = new("mysql://mmuser:secret@tcp(db.example.com:3306)/mattermost")
		cfg.Sanitize(nil, &model.SanitizeOptions{PartiallyRedactDataSources: true})

		snapshot := &Snapshot{
			Config:   &model.SupportPacketConfig{Config: cfg},
			Sections: map[model.WorkspaceSection]error{model.SectionConfig: nil},
		}

		_, ok := snapshot.ConfigString(func(config *model.Config) *string { return config.SqlSettings.DataSource })
		require.False(t, ok)

		_, ok = snapshot.DataSource()
		require.False(t, ok)
	})

	t.Run("postgres partial redact keeps host and remains readable", func(t *testing.T) {
		cfg := &model.Config{}
		cfg.SqlSettings.DriverName = new(model.DatabaseDriverPostgres)
		cfg.SqlSettings.DataSource = new("postgres://mmuser:secret@db.example.com:5432/mattermost?sslmode=disable&connect_timeout=10")
		cfg.Sanitize(nil, &model.SanitizeOptions{PartiallyRedactDataSources: true})

		snapshot := &Snapshot{
			Config:   &model.SupportPacketConfig{Config: cfg},
			Sections: map[model.WorkspaceSection]error{model.SectionConfig: nil},
		}

		dsn, ok := snapshot.DataSource()
		require.True(t, ok)
		require.Contains(t, dsn, "****:****")
		require.Contains(t, dsn, "db.example.com:5432")
	})
}

func TestJobsForOutsideCollectedSetReturnsUnavailable(t *testing.T) {
	t.Parallel()

	snapshot := &Snapshot{
		Jobs:     &model.SupportPacketJobList{},
		Sections: map[model.WorkspaceSection]error{model.SectionJobs: nil},
	}

	jobs, ok := snapshot.JobsFor(model.JobTypeExpiryNotify)
	require.False(t, ok)
	require.Nil(t, jobs)
}

func TestJobSummaryFor(t *testing.T) {
	t.Parallel()

	refresh := &model.SupportPacketJobTypeSummary{LastRunStatus: model.JobStatusError, RunsFailed: 3}
	newSnapshot := func() *Snapshot {
		return &Snapshot{
			Jobs: &model.SupportPacketJobList{
				JobSummary: map[string]*model.SupportPacketJobTypeSummary{model.JobTypeRefreshMaterializedViews: refresh},
			},
			Sections: map[model.WorkspaceSection]error{model.SectionJobs: nil, model.SectionJobSummary: nil},
		}
	}

	t.Run("a type with runs", func(t *testing.T) {
		summary, ok := newSnapshot().JobSummaryFor(model.JobTypeRefreshMaterializedViews)
		require.True(t, ok)
		assert.Equal(t, refresh, summary)
	})

	t.Run("a type that never ran", func(t *testing.T) {
		summary, ok := newSnapshot().JobSummaryFor(model.JobTypeLdapSync)
		require.True(t, ok)
		assert.Nil(t, summary)
	})

	t.Run("a failed summary leaves the job lists readable", func(t *testing.T) {
		s := newSnapshot()
		s.Sections[model.SectionJobSummary] = assert.AnError

		_, ok := s.JobSummaryFor(model.JobTypeRefreshMaterializedViews)
		assert.False(t, ok)
		_, ok = s.JobsFor(model.JobTypeLdapSync)
		assert.True(t, ok)
	})

	t.Run("a failed job list leaves the summary readable", func(t *testing.T) {
		s := newSnapshot()
		s.Sections[model.SectionJobs] = assert.AnError

		_, ok := s.JobsFor(model.JobTypeLdapSync)
		assert.False(t, ok)
		summary, ok := s.JobSummaryFor(model.JobTypeRefreshMaterializedViews)
		assert.True(t, ok)
		assert.Equal(t, refresh, summary)
	})

	t.Run("summary not collected", func(t *testing.T) {
		s := newSnapshot()
		delete(s.Sections, model.SectionJobSummary)

		_, ok := s.JobSummaryFor(model.JobTypeRefreshMaterializedViews)
		assert.False(t, ok)
	})
}

func TestAccessorsReturnFalseWhenSectionAbsent(t *testing.T) {
	t.Parallel()

	cfg := &model.Config{}
	cfg.SqlSettings.Trace = new(true)
	cfg.SqlSettings.MaxOpenConns = new(25)

	snapshot := &Snapshot{
		Config:   &model.SupportPacketConfig{Config: cfg},
		Jobs:     &model.SupportPacketJobList{},
		Sections: map[model.WorkspaceSection]error{},
	}

	_, ok := snapshot.ConfigString(func(config *model.Config) *string { return config.SqlSettings.DriverName })
	require.False(t, ok)
	_, ok = snapshot.ConfigBool(func(config *model.Config) *bool { return config.SqlSettings.Trace })
	require.False(t, ok)
	_, ok = snapshot.ConfigInt(func(config *model.Config) *int { return config.SqlSettings.MaxOpenConns })
	require.False(t, ok)
	_, ok = snapshot.DataSource()
	require.False(t, ok)
	_, ok = snapshot.JobsFor(model.JobTypeLdapSync)
	require.False(t, ok)
	require.Nil(t, snapshot.EnabledPluginIDs())
}

func TestConfigInt64(t *testing.T) {
	t.Parallel()

	maxNotifications := func(cfg *model.Config) *int64 { return cfg.TeamSettings.MaxNotificationsPerChannel }
	newSnapshot := func(value *int64) *Snapshot {
		cfg := &model.Config{}
		cfg.TeamSettings.MaxNotificationsPerChannel = value
		return &Snapshot{
			Config:   &model.SupportPacketConfig{Config: cfg},
			Sections: map[model.WorkspaceSection]error{model.SectionConfig: nil},
		}
	}

	t.Run("config absent", func(t *testing.T) {
		_, ok := (&Snapshot{}).ConfigInt64(maxNotifications)
		require.False(t, ok)
	})

	t.Run("config section failed", func(t *testing.T) {
		s := newSnapshot(new(int64(1000)))
		s.Sections[model.SectionConfig] = assert.AnError
		_, ok := s.ConfigInt64(maxNotifications)
		require.False(t, ok)
	})

	t.Run("nil field", func(t *testing.T) {
		_, ok := newSnapshot(nil).ConfigInt64(maxNotifications)
		require.False(t, ok)
	})

	t.Run("nil getter", func(t *testing.T) {
		_, ok := newSnapshot(new(int64(1000))).ConfigInt64(nil)
		require.False(t, ok)
	})

	t.Run("set", func(t *testing.T) {
		value, ok := newSnapshot(new(int64(1000))).ConfigInt64(maxNotifications)
		require.True(t, ok)
		assert.Equal(t, int64(1000), value)
	})
}

func licensedSnapshot(license model.SupportPacketLicense) *Snapshot {
	diag := &model.SupportPacketDiagnostics{License: license}
	return NewSnapshot([]*NodeSnapshot{{
		Hostname:    "app-1",
		IsLeader:    true,
		Diagnostics: &model.NodeDiagnostics{Diagnostics: diag},
	}})
}

func TestLicense(t *testing.T) {
	t.Parallel()

	t.Run("nil snapshot", func(t *testing.T) {
		var s *Snapshot
		_, ok := s.License()
		require.False(t, ok)
		assert.False(t, s.IsCloud())
	})

	t.Run("no leader", func(t *testing.T) {
		s := NewSnapshot([]*NodeSnapshot{{Hostname: "app-2"}})
		_, ok := s.License()
		require.False(t, ok)
	})

	t.Run("leader without diagnostics", func(t *testing.T) {
		s := NewSnapshot([]*NodeSnapshot{{Hostname: "app-1", IsLeader: true}})
		_, ok := s.License()
		require.False(t, ok)
	})

	t.Run("license section failed", func(t *testing.T) {
		s := licensedSnapshot(model.SupportPacketLicense{SkuShortName: model.LicenseShortSkuEnterprise, IsCloud: true})
		s.nodes[0].Diagnostics.Errors = model.SectionErrors{model.SectionLicense: assert.AnError}
		_, ok := s.License()
		require.False(t, ok)
		assert.False(t, s.IsCloud())
	})

	t.Run("leader license", func(t *testing.T) {
		s := licensedSnapshot(model.SupportPacketLicense{SkuShortName: model.LicenseShortSkuEnterprise, IsCloud: true})
		license, ok := s.License()
		require.True(t, ok)
		assert.Equal(t, model.LicenseShortSkuEnterprise, license.SkuShortName)
		assert.True(t, s.IsCloud())
	})
}

func TestLicenseSeats(t *testing.T) {
	t.Parallel()

	testCases := []struct {
		name     string
		snapshot *Snapshot
		wantOK   bool
	}{
		{name: "nil snapshot", snapshot: nil},
		{name: "no license", snapshot: &Snapshot{}},
		{name: "zero users", snapshot: licensedSnapshot(model.SupportPacketLicense{})},
		{name: "500 users", snapshot: licensedSnapshot(model.SupportPacketLicense{Users: 500}), wantOK: true},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			seats, ok := tc.snapshot.LicenseSeats()
			require.Equal(t, tc.wantOK, ok)
			if tc.wantOK {
				assert.Equal(t, 500, seats)
			} else {
				assert.Zero(t, seats)
			}
		})
	}
}

func TestLicenseExpiresAt(t *testing.T) {
	t.Parallel()

	t.Run("no license", func(t *testing.T) {
		_, ok := (&Snapshot{}).LicenseExpiresAt()
		require.False(t, ok)
	})

	t.Run("expiry not recorded", func(t *testing.T) {
		_, ok := licensedSnapshot(model.SupportPacketLicense{}).LicenseExpiresAt()
		require.False(t, ok)
	})

	t.Run("millisecond expiry", func(t *testing.T) {
		want := time.Date(2026, time.October, 15, 10, 30, 0, 123_000_000, time.UTC)
		expiresAt, ok := licensedSnapshot(model.SupportPacketLicense{ExpiresAt: model.SupportPacketTime{Time: want}}).LicenseExpiresAt()
		require.True(t, ok)
		assert.Equal(t, want, expiresAt)
	})
}

func TestLicenseFeature(t *testing.T) {
	t.Parallel()

	t.Run("no license", func(t *testing.T) {
		_, ok := (&Snapshot{}).LicenseFeature(FeatureLDAP)
		require.False(t, ok)
	})

	t.Run("unlicensed", func(t *testing.T) {
		value, ok := licensedSnapshot(model.SupportPacketLicense{}).LicenseFeature(FeatureLDAP)
		require.True(t, ok)
		require.False(t, value)
	})

	t.Run("features not in packet", func(t *testing.T) {
		_, ok := licensedSnapshot(model.SupportPacketLicense{SkuShortName: model.LicenseShortSkuEnterprise}).LicenseFeature(FeatureLDAP)
		require.False(t, ok)
	})

	t.Run("nil getter", func(t *testing.T) {
		s := licensedSnapshot(model.SupportPacketLicense{Features: &model.Features{}})
		_, ok := s.LicenseFeature(nil)
		require.False(t, ok)
	})

	t.Run("unset feature value", func(t *testing.T) {
		s := licensedSnapshot(model.SupportPacketLicense{Features: &model.Features{}})
		_, ok := s.LicenseFeature(FeatureLDAP)
		require.False(t, ok)
	})

	t.Run("feature enabled", func(t *testing.T) {
		s := licensedSnapshot(model.SupportPacketLicense{Features: &model.Features{LDAP: new(true)}})
		value, ok := s.LicenseFeature(FeatureLDAP)
		require.True(t, ok)
		require.True(t, value)
	})

	t.Run("feature disabled", func(t *testing.T) {
		s := licensedSnapshot(model.SupportPacketLicense{Features: &model.Features{LDAP: new(false)}})
		value, ok := s.LicenseFeature(FeatureLDAP)
		require.True(t, ok)
		require.False(t, value)
	})
}

func TestLicenseAllows(t *testing.T) {
	t.Parallel()

	enterprise := func(features *model.Features) *Snapshot {
		return licensedSnapshot(model.SupportPacketLicense{SkuShortName: model.LicenseShortSkuEnterprise, Features: features})
	}

	testCases := []struct {
		name     string
		snapshot *Snapshot
		allowed  bool
		ok       bool
	}{
		{name: "license not collected", snapshot: &Snapshot{}},
		{name: "unlicensed", snapshot: licensedSnapshot(model.SupportPacketLicense{}), ok: true},
		{name: "packet predates features", snapshot: enterprise(nil), allowed: true, ok: true},
		{name: "feature not recorded", snapshot: enterprise(&model.Features{}), allowed: true, ok: true},
		{name: "feature off", snapshot: enterprise(&model.Features{LDAP: new(false)}), ok: true},
		{name: "feature on", snapshot: enterprise(&model.Features{LDAP: new(true)}), allowed: true, ok: true},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			allowed, ok := tc.snapshot.LicenseAllows(FeatureLDAP)
			require.Equal(t, tc.ok, ok)
			assert.Equal(t, tc.allowed, allowed)
		})
	}
}

func TestPluginAccessors(t *testing.T) {
	t.Parallel()

	cfg := &model.Config{}
	cfg.SetDefaults()
	cfg.PluginSettings.PluginStates = map[string]*model.PluginState{
		"com.b": {Enable: true},
		"com.a": {Enable: true},
		"com.c": {Enable: false},
		"com.d": nil,
	}
	reporting := &NodeSnapshot{
		Hostname: "node-1",
		Diagnostics: &model.NodeDiagnostics{
			Errors:  model.SectionErrors{model.SectionPlugins: nil},
			Plugins: []model.NodePlugin{{ID: "com.a", Version: "1.0.0", State: model.PluginStateRunning}},
		},
	}
	silent := &NodeSnapshot{Hostname: "node-2", Diagnostics: &model.NodeDiagnostics{Errors: model.SectionErrors{}}}
	snapshot := &Snapshot{
		Config:   &model.SupportPacketConfig{Config: cfg},
		Sections: map[model.WorkspaceSection]error{model.SectionConfig: nil},
		nodes:    []*NodeSnapshot{reporting, silent},
	}

	t.Run("enabled plugin IDs are sorted and skip disabled or nil states", func(t *testing.T) {
		assert.Equal(t, []string{"com.a", "com.b"}, snapshot.EnabledPluginIDs())
	})

	t.Run("plugins enabled", func(t *testing.T) {
		enabled, ok := snapshot.PluginsEnabled()
		require.True(t, ok)
		assert.True(t, enabled)
	})

	t.Run("only nodes that reported their plugins", func(t *testing.T) {
		assert.Equal(t, []*NodeSnapshot{reporting}, snapshot.NodesWithPlugins())
	})

	t.Run("a plugin on a node", func(t *testing.T) {
		plugin, ok := reporting.Plugin("com.a")
		require.True(t, ok)
		assert.Equal(t, "1.0.0", plugin.Version)

		_, ok = reporting.Plugin("com.b")
		assert.False(t, ok)
		_, ok = silent.Plugin("com.a")
		assert.False(t, ok)
	})
}

func TestStat(t *testing.T) {
	t.Parallel()

	t.Run("nil stats", func(t *testing.T) {
		s := &Snapshot{}
		_, ok := s.Stat(func(stats *model.SupportPacketStats) *int64 {
			return stats.Teams
		})
		require.False(t, ok)
	})

	t.Run("nil field", func(t *testing.T) {
		s := &Snapshot{Stats: &model.SupportPacketStats{}}
		_, ok := s.Stat(func(stats *model.SupportPacketStats) *int64 {
			return stats.Teams
		})
		require.False(t, ok)
	})

	t.Run("pointer to zero", func(t *testing.T) {
		s := &Snapshot{
			Stats: &model.SupportPacketStats{Teams: new(int64)},
		}

		value, ok := s.Stat(func(stats *model.SupportPacketStats) *int64 {
			return stats.Teams
		})
		require.True(t, ok)
		require.Equal(t, int64(0), value)
	})

	t.Run("section error still returns populated field", func(t *testing.T) {
		s := &Snapshot{
			Stats: &model.SupportPacketStats{Teams: new(int64(9))},
			Sections: map[model.WorkspaceSection]error{
				model.SectionStats: assert.AnError,
			},
		}

		value, ok := s.Stat(func(stats *model.SupportPacketStats) *int64 {
			return stats.Teams
		})
		require.True(t, ok)
		require.Equal(t, int64(9), value)
	})
}

func TestConfigRoot(t *testing.T) {
	t.Parallel()

	t.Run("section absent", func(t *testing.T) {
		s := &Snapshot{Config: &model.SupportPacketConfig{Config: &model.Config{}}}
		_, ok := s.ConfigRoot()
		require.False(t, ok)
	})

	t.Run("redacted values are kept", func(t *testing.T) {
		cfg := &model.Config{}
		cfg.SqlSettings.DataSourceReplicas = []string{model.FakeSetting}
		s := &Snapshot{
			Config:   &model.SupportPacketConfig{Config: cfg},
			Sections: map[model.WorkspaceSection]error{model.SectionConfig: nil},
		}

		got, ok := s.ConfigRoot()
		require.True(t, ok)
		assert.Equal(t, []string{model.FakeSetting}, got.SqlSettings.DataSourceReplicas)
	})
}

func TestLeaderDiag(t *testing.T) {
	t.Parallel()

	t.Run("nil snapshot", func(t *testing.T) {
		var s *Snapshot
		_, ok := s.LeaderDiag(model.SectionLicense)
		require.False(t, ok)
	})

	t.Run("section absent counts as clean", func(t *testing.T) {
		s := licensedSnapshot(model.SupportPacketLicense{})
		_, ok := s.LeaderDiag(model.SectionSMTPProbe)
		require.True(t, ok)
	})

	t.Run("section errored", func(t *testing.T) {
		s := licensedSnapshot(model.SupportPacketLicense{})
		s.nodes[0].Diagnostics.Errors = model.SectionErrors{model.SectionSMTPProbe: assert.AnError}
		_, ok := s.LeaderDiag(model.SectionSMTPProbe)
		require.False(t, ok)
	})
}

func TestLeaderUnavailable(t *testing.T) {
	t.Parallel()

	t.Run("carries the leader's section error", func(t *testing.T) {
		s := licensedSnapshot(model.SupportPacketLicense{})
		s.nodes[0].Diagnostics.Errors = model.SectionErrors{model.SectionDatabaseStats: errors.New("pg_stat_user_tables: permission denied")}
		follower := &NodeSnapshot{Hostname: "app-2", Diagnostics: &model.NodeDiagnostics{
			Diagnostics: &model.SupportPacketDiagnostics{},
			Errors:      model.SectionErrors{model.SectionCluster: errors.New("not the leader's error")},
		}}
		s.nodes = append(s.nodes, follower)

		assert.Equal(t, Unknown(ReasonDiagnosticsFailed).WithDetail("error", "pg_stat_user_tables: permission denied"), s.LeaderUnavailable(model.SectionDatabaseStats))
		assert.Equal(t, Unknown(ReasonDiagnosticsUnavailable), s.LeaderUnavailable(model.SectionCluster), "another node's error is not the leader's")
	})

	t.Run("no leader", func(t *testing.T) {
		assert.Equal(t, Unknown(ReasonDiagnosticsUnavailable), NewSnapshot(nil).LeaderUnavailable(model.SectionCluster))
		var s *Snapshot
		assert.Equal(t, Unknown(ReasonDiagnosticsUnavailable), s.LeaderUnavailable(model.SectionCluster))
	})
}

func TestSince(t *testing.T) {
	t.Parallel()

	_, ok := (&Snapshot{}).Since(time.Now())
	require.False(t, ok)

	collectedAt := time.Date(2026, 1, 2, 0, 0, 0, 0, time.UTC)
	elapsed, ok := (&Snapshot{CollectedAt: collectedAt}).Since(collectedAt.Add(-time.Hour))
	require.True(t, ok)
	assert.Equal(t, time.Hour, elapsed)
}
