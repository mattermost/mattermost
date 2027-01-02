// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

package model

import (
	"bytes"
	"cmp"
	"crypto/x509"
	"encoding/json"
	"io"
	"time"

	"github.com/mattermost/mattermost/server/public/utils/timeutils"
)

const (
	CurrentSupportPacketVersion = 2
	SupportPacketErrorFile      = "warning.txt"

	SupportPacketDiagnosticsFileName = "diagnostics.yaml"
	SupportPacketConfigFileName      = "sanitized_config.json"
	SupportPacketStatsFileName       = "stats.yaml"
	SupportPacketJobsFileName        = "jobs.yaml"
	SupportPacketPluginsFileName     = "plugins.json"
	// SupportPacketConfigHistoryFileName is only included when the configuration is stored in the database.
	SupportPacketConfigHistoryFileName = "config_history.json"
)

type SupportPacketLicense struct {
	Company             string            `yaml:"company"`
	Users               int               `yaml:"users"`
	SkuShortName        string            `yaml:"sku_short_name"`
	IsTrial             bool              `yaml:"is_trial,omitempty"`
	IsGovSKU            bool              `yaml:"is_gov_sku,omitempty"`
	IsNonProduction     bool              `yaml:"is_non_production,omitempty"`
	IsCloud             bool              `yaml:"is_cloud,omitempty"`
	ExpiresAt           SupportPacketTime `yaml:"expires_at,omitempty"`
	IsSeatCountEnforced bool              `yaml:"is_seat_count_enforced,omitempty"`
	ExtraUsers          *int              `yaml:"extra_users,omitempty"`
	// Features is nil in packets from servers that predate it.
	Features *Features `yaml:"features,omitempty"`
}

func (l *SupportPacketLicense) IsMattermostEntry() bool {
	return l != nil && l.SkuShortName == LicenseShortSkuMattermostEntry
}

// MinimumEnterprise reports whether the license is at least Enterprise, as MinimumEnterpriseLicense does for a License.
func (l *SupportPacketLicense) MinimumEnterprise() bool {
	return l != nil && MinimumEnterpriseLicense(&License{SkuShortName: l.SkuShortName})
}

// MinimumEnterpriseAdvanced reports whether the license is at least Enterprise Advanced, as MinimumEnterpriseAdvancedLicense does for a License.
func (l *SupportPacketLicense) MinimumEnterpriseAdvanced() bool {
	return l != nil && MinimumEnterpriseAdvancedLicense(&License{SkuShortName: l.SkuShortName})
}

// SupportPacketDiagnostics reports one node's diagnostics. A nil pointer field was not collected, which is not the same as zero.
type SupportPacketDiagnostics struct {
	Version int `yaml:"version"`

	License SupportPacketLicense `yaml:"license"`

	Server struct {
		// Machine
		OS                 string                  `yaml:"os"`
		Architecture       string                  `yaml:"architecture"`
		OSRelease          *SupportPacketOSRelease `yaml:"os_release,omitempty"`
		KernelRelease      *string                 `yaml:"kernel_release,omitempty"`
		RunningInContainer *bool                   `yaml:"running_in_container,omitempty"`
		Hostname           *string                 `yaml:"hostname,omitempty"`
		InstallationType   string                  `yaml:"installation_type"`

		// Capacity
		CPUCores                     int      `yaml:"cpu_cores"`
		TotalMemoryMB                *uint64  `yaml:"total_memory_mb,omitempty"`
		AvailableMemoryMB            *uint64  `yaml:"available_memory_mb,omitempty"`
		SwapTotalMB                  *uint64  `yaml:"swap_total_mb,omitempty"`
		SwapUsedMB                   *uint64  `yaml:"swap_used_mb,omitempty"`
		ContainerCPULimit            float64  `yaml:"container_cpu_limit,omitempty"`
		ContainerMemoryLimitMB       uint64   `yaml:"container_memory_limit_mb,omitempty"`
		ContainerMemoryUsageMB       *uint64  `yaml:"container_memory_usage_mb,omitempty"`
		ContainerMemoryWorkingSetMB  *uint64  `yaml:"container_memory_working_set_mb,omitempty"`
		ContainerOOMKills            *uint64  `yaml:"container_oom_kills,omitempty"`
		LoadAverage1m                *float64 `yaml:"load_average_1m,omitempty"`
		LoadAverage5m                *float64 `yaml:"load_average_5m,omitempty"`
		LoadAverage15m               *float64 `yaml:"load_average_15m,omitempty"`
		ContainerCPUPeriods          *uint64  `yaml:"container_cpu_periods,omitempty"`
		ContainerCPUThrottledPeriods *uint64  `yaml:"container_cpu_throttled_periods,omitempty"`
		ContainerCPUThrottledSeconds *float64 `yaml:"container_cpu_throttled_seconds,omitempty"`
		GoMaxProcs                   *int     `yaml:"go_max_procs,omitempty"`

		// Process lifecycle
		ProcessID           int       `yaml:"process_id"`
		StartedAt           time.Time `yaml:"started_at"`
		HostStartedAt       time.Time `yaml:"host_started_at,omitempty"`
		ProcessRSSMB        *uint64   `yaml:"process_rss_mb,omitempty"`
		GoMemoryLimitMB     *uint64   `yaml:"go_memory_limit_mb,omitempty"`
		OpenFileDescriptors *int64    `yaml:"open_file_descriptors,omitempty"`
		MaxFileDescriptors  *int64    `yaml:"max_file_descriptors,omitempty"`
		RunningAsRoot       *bool     `yaml:"running_as_root,omitempty"`

		// Software
		Version   string `yaml:"version"`
		BuildHash string `yaml:"build_hash"`
		GoVersion string `yaml:"go_version"`
	} `yaml:"server"`

	Config struct {
		Source string `yaml:"store_type"`
		// AuditLoggingConfigured is the server's own audit check of its config, license, environment and
		// platform at packet time. The audit logger applies its targets only at startup, so after a runtime
		// config or license change this can differ from what the server is writing.
		AuditLoggingConfigured *bool `yaml:"audit_logging_configured,omitempty"`
	} `yaml:"config"`

	Database struct {
		Type                                *string    `yaml:"type,omitempty"`
		Version                             *string    `yaml:"version,omitempty"`
		SchemaVersion                       *string    `yaml:"schema_version,omitempty"`
		MasterConnections                   int        `yaml:"master_connections"`
		ReplicaConnections                  int        `yaml:"replica_connections"`
		SearchConnections                   int        `yaml:"search_connections"`
		MasterConnectionsInUse              *int       `yaml:"master_connections_in_use,omitempty"`
		MasterConnectionsIdle               *int       `yaml:"master_connections_idle,omitempty"`
		MasterPoolWaitCount                 *int64     `yaml:"master_pool_wait_count,omitempty"`
		MasterPoolWaitDurationMs            *int64     `yaml:"master_pool_wait_duration_ms,omitempty"`
		MasterConnectionsClosedMaxIdle      *int64     `yaml:"master_connections_closed_max_idle,omitempty"`
		MasterConnectionsClosedMaxLifetime  *int64     `yaml:"master_connections_closed_max_lifetime,omitempty"`
		ReplicaConnectionsInUse             *int       `yaml:"replica_connections_in_use,omitempty"`
		ReplicaConnectionsIdle              *int       `yaml:"replica_connections_idle,omitempty"`
		ReplicaPoolWaitCount                *int64     `yaml:"replica_pool_wait_count,omitempty"`
		ReplicaPoolWaitDurationMs           *int64     `yaml:"replica_pool_wait_duration_ms,omitempty"`
		ReplicaConnectionsClosedMaxIdle     *int64     `yaml:"replica_connections_closed_max_idle,omitempty"`
		ReplicaConnectionsClosedMaxLifetime *int64     `yaml:"replica_connections_closed_max_lifetime,omitempty"`
		ReplicasOnline                      *int       `yaml:"replicas_online,omitempty"`
		CacheHitRatio                       *float64   `yaml:"cache_hit_ratio,omitempty"`
		Deadlocks                           *int64     `yaml:"deadlocks,omitempty"`
		TempFiles                           *int64     `yaml:"temp_files,omitempty"`
		TempBytesMB                         *float64   `yaml:"temp_bytes_mb,omitempty"`
		Rollbacks                           *int64     `yaml:"rollbacks,omitempty"`
		IdleInTransactionCount              *int64     `yaml:"idle_in_transaction_count,omitempty"`
		LongestQueryDurationSeconds         *float64   `yaml:"longest_query_duration_seconds,omitempty"`
		WaitingForLockCount                 *int64     `yaml:"waiting_for_lock_count,omitempty"`
		PostsDeadTuples                     *int64     `yaml:"posts_dead_tuples,omitempty"`
		PostsEstimatedRows                  *int64     `yaml:"posts_estimated_rows,omitempty"`
		PostsVacuumInProgress               *bool      `yaml:"posts_vacuum_in_progress,omitempty"`
		PostsLastVacuum                     *time.Time `yaml:"posts_last_vacuum,omitempty"`
		PostsLastAutovacuum                 *time.Time `yaml:"posts_last_autovacuum,omitempty"`
	} `yaml:"database"`

	FileStore struct {
		Status         string  `yaml:"file_status"`
		Error          string  `yaml:"error,omitempty"`
		Driver         string  `yaml:"file_driver"`
		FilesystemType *string `yaml:"filesystem_type,omitempty"`
		TotalMB        *uint64 `yaml:"total_mb,omitempty"`
		AvailableMB    *uint64 `yaml:"available_mb,omitempty"`
	} `yaml:"file_store"`

	Websocket struct {
		Connections int `yaml:"connections"`
	} `yaml:"websocket"`

	Cluster struct {
		ID            string `yaml:"id"`
		NumberOfNodes *int   `yaml:"number_of_nodes,omitempty"`
		// NumberOfConnectedNodes leaves out nodes that are registered in the database but not in the gossip cluster.
		NumberOfConnectedNodes *int `yaml:"number_of_connected_nodes,omitempty"`
		IsLeader               bool `yaml:"is_leader,omitempty"`
	} `yaml:"cluster"`

	Notifications struct {
		Email struct {
			Status string `yaml:"status"`
			Error  string `yaml:"error,omitempty"`
		} `yaml:"email,omitempty"`
		Push struct {
			Status string `yaml:"status"`
			Error  string `yaml:"error,omitempty"`
		} `yaml:"push,omitempty"`
	} `yaml:"notifications,omitempty"`

	LDAP struct {
		Status        string `yaml:"status,omitempty"`
		Error         string `yaml:"error,omitempty"`
		ServerName    string `yaml:"server_name,omitempty"`
		ServerVersion string `yaml:"server_version,omitempty"`
		// ClientCertificate is collected when both PublicCertificateFile and PrivateKeyFile are set. It is
		// valid even when the ldap_probe section has an error, which the vendor lookup sets after a
		// passing test, so read it through Diag rather than SectionDiag.
		ClientCertificate *SupportPacketCertificate `yaml:"client_certificate,omitempty"`
	} `yaml:"ldap"`

	SAML struct {
		ProviderType   string                    `yaml:"provider_type,omitempty"`
		Status         string                    `yaml:"status,omitempty"`
		Error          string                    `yaml:"error,omitempty"`
		IdpCertificate *SupportPacketCertificate `yaml:"idp_certificate,omitempty"`
		// SPCertificate is collected when Encrypt or SignRequest is on.
		SPCertificate *SupportPacketCertificate `yaml:"sp_certificate,omitempty"`
	} `yaml:"saml"`

	TLS struct {
		// Certificate is the one the HTTPS listener loaded from TLSCertFile at startup, which is what it
		// serves until a restart, even if the file has been renewed since. It is nil with Let's Encrypt or
		// without an HTTPS listener.
		Certificate *SupportPacketCertificate `yaml:"certificate,omitempty"`
	} `yaml:"tls,omitempty"`

	ElasticSearch struct {
		Status        string   `yaml:"status,omitempty"`
		Backend       string   `yaml:"backend,omitempty"`
		ServerVersion string   `yaml:"server_version,omitempty"`
		ServerPlugins []string `yaml:"server_plugins,omitempty"`
		Error         string   `yaml:"error,omitempty"`
	} `yaml:"elastic"`

	OAuthProviders OAuthProviders `yaml:"oauth_providers,omitempty"`
}

// SupportPacketOSRelease holds the identifying fields of os-release(5). Fields other than ID are empty
// when the file doesn't set them.
type SupportPacketOSRelease struct {
	ID         string `yaml:"id"`
	VersionID  string `yaml:"version_id,omitempty"`
	PlatformID string `yaml:"platform_id,omitempty"`
	PrettyName string `yaml:"pretty_name,omitempty"`
}

// OAuthProviderStatus reports the connectivity status of a single OAuth2/OpenID Connect provider.
type OAuthProviderStatus struct {
	Status string `yaml:"status,omitempty"` // ok / fail / disabled
	Error  string `yaml:"error,omitempty"`
}

// OAuthProviders aggregates the connectivity status for the configured OAuth2/OpenID Connect providers.
type OAuthProviders struct {
	GitLab    OAuthProviderStatus `yaml:"gitlab,omitempty"`
	Google    OAuthProviderStatus `yaml:"google,omitempty"`
	Office365 OAuthProviderStatus `yaml:"office365,omitempty"`
	OpenID    OAuthProviderStatus `yaml:"openid,omitempty"`
}

// SupportPacketTime is a time written to a Support Packet as a timestamp. Reading also accepts the
// epoch milliseconds that older packets wrote. In JSON, which cluster nodes exchange, it stays in epoch
// milliseconds, so nodes of older versions can still read it.
type SupportPacketTime struct {
	time.Time
}

// SupportPacketTimeFromMillis returns the time at millis, or the zero time for 0.
func SupportPacketTimeFromMillis(millis int64) SupportPacketTime {
	if millis == 0 {
		return SupportPacketTime{}
	}
	return SupportPacketTime{Time: time.UnixMilli(millis)}
}

func (t SupportPacketTime) MarshalJSON() ([]byte, error) {
	if t.IsZero() {
		return []byte("0"), nil
	}
	return json.Marshal(t.UnixMilli())
}

func (t *SupportPacketTime) UnmarshalJSON(data []byte) error {
	var millis int64
	if err := json.Unmarshal(data, &millis); err != nil {
		return err
	}
	*t = SupportPacketTimeFromMillis(millis)
	return nil
}

func (t SupportPacketTime) MarshalYAML() (any, error) {
	return t.Time, nil
}

func (t *SupportPacketTime) UnmarshalYAML(unmarshal func(any) error) error {
	var millis int64
	if err := unmarshal(&millis); err == nil {
		*t = SupportPacketTimeFromMillis(millis)
		return nil
	}

	return unmarshal(&t.Time)
}

// SupportPacketCertificate identifies a certificate and its expiry, for a chain its leaf, without
// the certificate itself. Error is set instead when the certificate couldn't be read or parsed.
type SupportPacketCertificate struct {
	CommonName string    `yaml:"common_name,omitempty"`
	Issuer     string    `yaml:"issuer,omitempty"`
	NotAfter   time.Time `yaml:"not_after,omitempty"`
	Error      string    `yaml:"error,omitempty"`
}

// NewSupportPacketCertificate describes cert, or err if it is set. A missing certificate with no
// error returns nil.
func NewSupportPacketCertificate(cert *x509.Certificate, err error) *SupportPacketCertificate {
	switch {
	case err != nil:
		return &SupportPacketCertificate{Error: err.Error()}
	case cert == nil:
		return nil
	}

	return &SupportPacketCertificate{
		CommonName: cmp.Or(cert.Subject.CommonName, cert.Subject.String()),
		Issuer:     cmp.Or(cert.Issuer.CommonName, cert.Issuer.String()),
		NotAfter:   cert.NotAfter.UTC(),
	}
}

// SupportPacketStats reports workspace-scale analytics. Every field is a pointer: a nil value means the underlying query failed, which is not the same as zero.
//
// Posts is an estimate from the database's table statistics, not necessarily an exact count. It is
// also nil when the statistics of a large Posts table are missing or out of date. Packets from older
// servers hold an exact count.
type SupportPacketStats struct {
	RegisteredUsers     *int64 `yaml:"registered_users,omitempty"`
	ActiveUsers         *int64 `yaml:"active_users,omitempty"`
	DailyActiveUsers    *int64 `yaml:"daily_active_users,omitempty"`
	MonthlyActiveUsers  *int64 `yaml:"monthly_active_users,omitempty"`
	DeactivatedUsers    *int64 `yaml:"deactivated_users,omitempty"`
	Guests              *int64 `yaml:"guests,omitempty"`
	SingleChannelGuests *int64 `yaml:"single_channel_guests,omitempty"`
	BotAccounts         *int64 `yaml:"bot_accounts,omitempty"`
	Posts               *int64 `yaml:"posts,omitempty"`
	Channels            *int64 `yaml:"channels,omitempty"`
	Teams               *int64 `yaml:"teams,omitempty"`
	SlashCommands       *int64 `yaml:"slash_commands,omitempty"`
	IncomingWebhooks    *int64 `yaml:"incoming_webhooks,omitempty"`
	OutgoingWebhooks    *int64 `yaml:"outgoing_webhooks,omitempty"`
}

// SupportPacketJobList contains the list of latest run enterprise job runs.
// It is included in the Support Packet.
type SupportPacketJobList struct {
	LDAPSyncJobs               []*Job `yaml:"ldap_sync_jobs"`
	DataRetentionJobs          []*Job `yaml:"data_retention_jobs"`
	MessageExportJobs          []*Job `yaml:"message_export_jobs"`
	ElasticPostIndexingJobs    []*Job `yaml:"elastic_post_indexing_jobs"`
	ElasticPostAggregationJobs []*Job `yaml:"elastic_post_aggregation_jobs"`
	MigrationJobs              []*Job `yaml:"migration_jobs"`

	// JobSummary maps each job type with runs in the Jobs table to a summary of them.
	// Types removed by job cleanup (CleanupJobsThresholdDays) are not listed.
	// Absent when not collected; empty when collected from an empty Jobs table.
	JobSummary SupportPacketJobSummary `yaml:"job_summary,omitempty"`
}

// SupportPacketJobSummary maps a job type to a summary of its runs.
type SupportPacketJobSummary map[string]*SupportPacketJobTypeSummary

// IsZero makes omitempty drop only a nil summary, so an empty one is still written as collected.
func (s SupportPacketJobSummary) IsZero() bool {
	return s == nil
}

// SupportPacketJobTypeSummary summarizes the runs of one job type. All timestamps are the runs' CreateAt in
// epoch milliseconds; in YAML they are formatted like the jobs' own timestamps.
type SupportPacketJobTypeSummary struct {
	LastRunID       string // job_id in the server logs
	LastRunStatus   string
	LastRunCreateAt int64
	// LastRunError may be truncated; the full error may be in the server logs under LastRunID.
	LastRunError  string
	LastSuccessAt int64 // CreateAt of the newest success or warning; 0 = never
	// RunsCreated counts runs of this type created within the summary window before the packet was
	// generated, whatever their status (pending, in_progress and canceled included).
	RunsCreated int64
	// RunsFailed counts those of RunsCreated that ended with status error.
	RunsFailed int64
}

// supportPacketJobTypeSummaryYAML is how SupportPacketJobTypeSummary is written to jobs.yaml.
type supportPacketJobTypeSummaryYAML struct {
	LastRunID       string `yaml:"last_run_id"`
	LastRunStatus   string `yaml:"last_run_status"`
	LastRunCreateAt string `yaml:"last_run_create_at"`
	LastRunError    string `yaml:"last_run_error,omitempty"`
	LastSuccessAt   string `yaml:"last_success_at,omitempty"`
	RunsCreated     int64  `yaml:"runs_created"`
	RunsFailed      int64  `yaml:"runs_failed"`
}

func (s *SupportPacketJobTypeSummary) MarshalYAML() (any, error) {
	out := supportPacketJobTypeSummaryYAML{
		LastRunID:       s.LastRunID,
		LastRunStatus:   s.LastRunStatus,
		LastRunCreateAt: timeutils.FormatMillis(s.LastRunCreateAt),
		LastRunError:    s.LastRunError,
		RunsCreated:     s.RunsCreated,
		RunsFailed:      s.RunsFailed,
	}
	if s.LastSuccessAt != 0 {
		out.LastSuccessAt = timeutils.FormatMillis(s.LastSuccessAt)
	}
	return out, nil
}

func (s *SupportPacketJobTypeSummary) UnmarshalYAML(unmarshal func(any) error) error {
	var in supportPacketJobTypeSummaryYAML
	if err := unmarshal(&in); err != nil {
		return err
	}

	lastRunCreateAt, err := timeutils.ParseFormatedMillis(in.LastRunCreateAt)
	if err != nil {
		return err
	}
	lastSuccessAt, err := timeutils.ParseFormatedMillis(in.LastSuccessAt)
	if err != nil {
		return err
	}

	*s = SupportPacketJobTypeSummary{
		LastRunID:       in.LastRunID,
		LastRunStatus:   in.LastRunStatus,
		LastRunCreateAt: lastRunCreateAt,
		LastRunError:    in.LastRunError,
		LastSuccessAt:   lastSuccessAt,
		RunsCreated:     in.RunsCreated,
		RunsFailed:      in.RunsFailed,
	}
	return nil
}

// SupportPacketPermissionInfo contains the list of schemes and the list of roles.
// It is included in the Support Packet.
type SupportPacketPermissionInfo struct {
	Roles   []*Role   `yaml:"roles"`
	Schemes []*Scheme `yaml:"schemes"`
}

// SupportPacketConfig contains the Mattermost configuration. In contrast to [Config], it also contains the list of Feature Flags.
// It is included in the Support Packet.
type SupportPacketConfig struct {
	*Config
	FeatureFlags FeatureFlags `json:"FeatureFlags"`
}

// SupportPacketPluginList contains the list of enabled and disabled plugins.
// It is included in the Support Packet.
type SupportPacketPluginList struct {
	Enabled  []Manifest `json:"enabled"`
	Disabled []Manifest `json:"disabled"`
}

// SupportPacketConfigHistory lists the recently saved configurations, newest first, as
// GET /api/v4/config/history does. It is included in the Support Packet.
type SupportPacketConfigHistory []*SupportPacketConfigHistoryEntry

// SupportPacketConfigHistoryEntry is a saved configuration with the time it was saved, in the
// server's time zone, as the Support Packet formats times.
type SupportPacketConfigHistoryEntry struct {
	SavedAt string `json:"saved_at"`
	*ConfigHistoryEntry
}

// SupportPacketDatabaseSchema contains the database schema information.
// It is included in the Support Packet.
type SupportPacketDatabaseSchema struct {
	DatabaseCollation string          `yaml:"database_collation,omitempty"`
	DatabaseEncoding  string          `yaml:"database_encoding,omitempty"`
	Tables            []DatabaseTable `yaml:"tables"`
}

// DatabaseTable represents a table in the database schema.
type DatabaseTable struct {
	Name      string            `yaml:"name"`
	Collation string            `yaml:"collation,omitempty"`
	Options   map[string]string `yaml:"options,omitempty"`
	Columns   []DatabaseColumn  `yaml:"columns"`
	Indexes   []DatabaseIndex   `yaml:"indexes,omitempty"`
}

// DatabaseColumn represents a column in a database table.
type DatabaseColumn struct {
	Name       string `yaml:"name"`
	DataType   string `yaml:"data_type"`
	MaxLength  int64  `yaml:"max_length,omitempty"`
	IsNullable bool   `yaml:"is_nullable"`
}

// DatabaseIndex represents an index in a database table.
type DatabaseIndex struct {
	Name       string `yaml:"name"`
	Definition string `yaml:"definition"`
}

type FileData struct {
	Filename string
	Body     []byte

	// Open, when set, opens the file's contents so they can be streamed, and is used in place of
	// Body. The server sets it for files too large to hold in memory, such as logs. Such a file may
	// only be readable once. It is not sent over plugin RPC, so a plugin must set Body.
	Open func() (io.ReadCloser, error) `json:"-"`
}

// Reader returns the file's contents: what Open opens if it is set, otherwise Body. The caller
// must close it.
func (f *FileData) Reader() (io.ReadCloser, error) {
	if f.Open != nil {
		return f.Open()
	}
	return io.NopCloser(bytes.NewReader(f.Body)), nil
}

type SupportPacketOptions struct {
	IncludeLogs   bool     // IncludeLogs is the option to include server logs
	PluginPackets []string // PluginPackets is a list of pluginids to call hooks
	// CPUProfileDuration lets programmatic callers (e.g. tests) override how long to sample
	// the CPU profile for. It is not exposed via the HTTP API.
	// nil leaves the server default in place; 0 skips CPU profile generation entirely.
	CPUProfileDuration *time.Duration
}
