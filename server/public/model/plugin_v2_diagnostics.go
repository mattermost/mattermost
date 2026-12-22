// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

package model

// PluginFilterSuspendResponse reports the outcome of a local break-glass filter suspension.
type PluginFilterSuspendResponse struct {
	PluginId         string `json:"plugin_id"`
	SuspendedFilters int    `json:"suspended_filters"`

	// Warning is set if the suspension works on this server but may not reach the other servers or survive a restart.
	Warning string `json:"warning,omitempty"`
}

// PluginV2Diagnostic captures per-plugin v2 runtime, placement, database access, endpoint, and health state.
type PluginV2Diagnostic struct {
	PluginId           string   `json:"plugin_id"`
	Name               string   `json:"name"`
	Version            string   `json:"version"`
	Enabled            bool     `json:"enabled"`
	State              int      `json:"state"`
	StateName          string   `json:"state_name"`
	Mode               string   `json:"mode"`
	Runtime            string   `json:"runtime"`
	ProtocolVersion    int      `json:"protocol_version"`
	Placement          string   `json:"placement"`
	DatabaseAccess     string   `json:"database_access,omitempty"`
	IsolationLevel     string   `json:"isolation_level"`
	Privileged         bool     `json:"privileged"`
	PrivilegedApproved bool     `json:"privileged_approved"`
	ManagedBy          string   `json:"managed_by,omitempty"`
	Endpoints          []string `json:"endpoints"`

	// CertificateName is the DNS name that the certificate of a remote plugin must have.
	CertificateName  string `json:"certificate_name,omitempty"`
	Health           string `json:"health"`
	HealthError      string `json:"health_error,omitempty"`
	ActiveFilters    int    `json:"active_filters"`
	ClosedFilters    int    `json:"closed_filters"`
	SuspendedFilters int    `json:"suspended_filters"`
}

// PluginV2DBStatus describes the database access and provisioning diagnostics for a plugin.
type PluginV2DBStatus struct {
	PluginId           string `json:"plugin_id"`
	DatabaseAccess     string `json:"database_access,omitempty"`
	IsolationLevel     string `json:"isolation_level"`
	Privileged         bool   `json:"privileged"`
	PrivilegedApproved bool   `json:"privileged_approved"`
	PGSlug             string `json:"pg_slug"`
	SchemaName         string `json:"schema_name,omitempty"`
	OwnerRole          string `json:"owner_role,omitempty"`
	LoginRoleA         string `json:"login_role_a,omitempty"`
	LoginRoleB         string `json:"login_role_b,omitempty"`
	Provisioned        bool   `json:"provisioned"`
	BootstrapReady     bool   `json:"bootstrap_ready"`
	DatabaseEngine     string `json:"database_engine,omitempty"`
}

// PluginV2DBDoctorCheck records one diagnostic check in a plugin DB doctor run.
type PluginV2DBDoctorCheck struct {
	PluginId   string   `json:"plugin_id,omitempty"`
	Check      string   `json:"check"`
	Status     string   `json:"status"` // "pass" | "warn" | "fail"
	Message    string   `json:"message"`
	Violations []string `json:"violations,omitempty"`
}

// PluginV2DBDoctorReport summarizes DB provisioning and privilege isolation checks.
type PluginV2DBDoctorReport struct {
	Healthy        bool                     `json:"healthy"`
	BootstrapReady bool                     `json:"bootstrap_ready"`
	PGVersionNum   int                      `json:"pg_version_num,omitempty"`
	Checks         []*PluginV2DBDoctorCheck `json:"checks"`
}
