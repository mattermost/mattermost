// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

package model

type NodeSection string

type WorkspaceSection string

const (
	SectionLicense          NodeSection = "license"
	SectionServerSoftware   NodeSection = "server_software"
	SectionServerHost       NodeSection = "server_host"
	SectionServerMemory     NodeSection = "server_memory"
	SectionServerCPU        NodeSection = "server_cpu"
	SectionServerFDs        NodeSection = "server_fds"
	SectionConfigSource     NodeSection = "config_source"
	SectionDatabaseIdentity NodeSection = "database_identity"
	SectionDatabasePool     NodeSection = "database_pool"
	SectionDatabaseStats    NodeSection = "database_stats"
	SectionWebsocket        NodeSection = "websocket"
	SectionCluster          NodeSection = "cluster"
	SectionSearchEngine     NodeSection = "search_engine"
	SectionFilestoreDisk    NodeSection = "filestore_disk"
	SectionFilestoreConn    NodeSection = "filestore_connection"
	SectionLDAPProbe        NodeSection = "ldap_probe"
	SectionSAMLProbe        NodeSection = "saml_probe"
	SectionSearchProbe      NodeSection = "search_probe"
	SectionSMTPProbe        NodeSection = "smtp_probe"
	SectionOAuthProbes      NodeSection = "oauth_probes"
	SectionPushProbe        NodeSection = "push_probe"
	// SectionNodePlugins is the node's own plugin list; SectionPlugins is the collecting node's.
	SectionNodePlugins NodeSection = "node_plugins"

	SectionStats   WorkspaceSection = "stats"
	SectionJobs    WorkspaceSection = "jobs"
	SectionPlugins WorkspaceSection = "plugins"
	SectionConfig  WorkspaceSection = "config"
	SectionVersion WorkspaceSection = "version"
	// SectionJobSummary is collected separately from SectionJobs so a failed summary does not hide the per-type job lists.
	SectionJobSummary WorkspaceSection = "job_summary"
)

func AllNodeSections() []NodeSection {
	return []NodeSection{
		SectionLicense,
		SectionServerSoftware,
		SectionServerHost,
		SectionServerMemory,
		SectionServerCPU,
		SectionServerFDs,
		SectionConfigSource,
		SectionDatabaseIdentity,
		SectionDatabasePool,
		SectionDatabaseStats,
		SectionWebsocket,
		SectionCluster,
		SectionSearchEngine,
		SectionFilestoreDisk,
		SectionFilestoreConn,
		SectionLDAPProbe,
		SectionSAMLProbe,
		SectionSearchProbe,
		SectionSMTPProbe,
		SectionOAuthProbes,
		SectionPushProbe,
		SectionNodePlugins,
	}
}

func AllWorkspaceSections() []WorkspaceSection {
	return []WorkspaceSection{
		SectionStats,
		SectionJobs,
		SectionJobSummary,
		SectionPlugins,
		SectionConfig,
		SectionVersion,
	}
}
