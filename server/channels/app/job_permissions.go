// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

package app

import (
	"github.com/mattermost/mattermost/server/public/model"
	"github.com/mattermost/mattermost/server/public/shared/request"
)

// jobTypePermissions holds the permissions required to read, manage, and create jobs of a type.
type jobTypePermissions struct {
	read *model.Permission
	// manage is nil for job types whose status can't be updated through the API.
	manage *model.Permission
	// create is nil for job types that the server runs itself. Jobs of these types can't be
	// created through the API.
	create *model.Permission
}

var (
	generalJobPermissions = jobTypePermissions{
		read:   model.PermissionReadJobs,
		manage: model.PermissionManageJobs,
		create: model.PermissionManageJobs,
	}
	systemJobPermissions = jobTypePermissions{
		read:   model.PermissionManageSystem,
		manage: model.PermissionManageSystem,
		create: model.PermissionManageSystem,
	}
	readableInternalJobPermissions = jobTypePermissions{read: model.PermissionReadJobs}
	internalJobPermissions         = jobTypePermissions{read: model.PermissionManageSystem}
)

// jobPermissions maps every job type in model.AllJobTypes to its permissions.
var jobPermissions = map[string]jobTypePermissions{
	model.JobTypeDataRetention: {
		read:   model.PermissionReadDataRetentionJob,
		manage: model.PermissionManageDataRetentionJob,
		create: model.PermissionCreateDataRetentionJob,
	},
	model.JobTypeMessageExport: {
		read:   model.PermissionReadComplianceExportJob,
		manage: model.PermissionManageComplianceExportJob,
		create: model.PermissionCreateComplianceExportJob,
	},
	model.JobTypeElasticsearchPostIndexing: {
		read:   model.PermissionReadElasticsearchPostIndexingJob,
		manage: model.PermissionManageElasticsearchPostIndexingJob,
		create: model.PermissionCreateElasticsearchPostIndexingJob,
	},
	model.JobTypeElasticsearchPostAggregation: {
		read:   model.PermissionReadElasticsearchPostAggregationJob,
		manage: model.PermissionManageElasticsearchPostAggregationJob,
		create: model.PermissionCreateElasticsearchPostAggregationJob,
	},
	model.JobTypeLdapSync: {
		read:   model.PermissionReadLdapSyncJob,
		manage: model.PermissionManageLdapSyncJob,
		create: model.PermissionCreateLdapSyncJob,
	},
	// The SessionHasPermissionTo*Job methods additionally allow channel and team admins for these job types.
	model.JobTypeAccessControlSync: systemJobPermissions,
	model.JobTypeAccessControlTeamSync: {
		read:   model.PermissionManageTeamAccessRules,
		manage: model.PermissionManageSystem,
		create: model.PermissionManageSystem,
	},

	model.JobTypeMigrations:     generalJobPermissions,
	model.JobTypePlugins:        generalJobPermissions,
	model.JobTypeProductNotices: generalJobPermissions,
	model.JobTypeExpiryNotify:   generalJobPermissions,
	model.JobTypeActiveUsers:    generalJobPermissions,
	model.JobTypeImportProcess:  generalJobPermissions,
	model.JobTypeImportDelete:   generalJobPermissions,
	model.JobTypeExportProcess:  generalJobPermissions,
	model.JobTypeExportDelete:   generalJobPermissions,
	model.JobTypeCloud:          generalJobPermissions,
	model.JobTypeExtractContent: generalJobPermissions,

	// Site health shows runs to everyone who can read Site Statistics, system admins included. No
	// manage permission: like cancelling, a status update could cancel a run whose worker doesn't
	// watch for cancellation.
	model.JobTypeHealthCheck: {
		read:   model.PermissionSysconsoleReadReportingSiteStatistics,
		create: model.PermissionManageSystem,
	},

	model.JobTypeMobileSessionMetadata:       readableInternalJobPermissions,
	model.JobTypePostPersistentNotifications: readableInternalJobPermissions,
	model.JobTypeDeleteExpiredPosts:          readableInternalJobPermissions,

	model.JobTypeCLIMessageExport:              internalJobPermissions,
	model.JobTypeResendInvitationEmail:         internalJobPermissions,
	model.JobTypeLastAccessiblePost:            internalJobPermissions,
	model.JobTypeUpgradeNotifyAdmin:            internalJobPermissions,
	model.JobTypeTrialNotifyAdmin:              internalJobPermissions,
	model.JobTypeInstallPluginNotifyAdmin:      internalJobPermissions,
	model.JobTypeS3PathMigration:               internalJobPermissions,
	model.JobTypeCleanupDesktopTokens:          internalJobPermissions,
	model.JobTypeDeleteEmptyDraftsMigration:    internalJobPermissions,
	model.JobTypeRefreshMaterializedViews:      internalJobPermissions,
	model.JobTypeDeleteOrphanDraftsMigration:   internalJobPermissions,
	model.JobTypeExportUsersToCSV:              internalJobPermissions,
	model.JobTypeExportPasskeyCoverage:         internalJobPermissions,
	model.JobTypeDeleteDmsPreferencesMigration: internalJobPermissions,
	model.JobTypePushProxyAuth:                 internalJobPermissions,
	model.JobTypeRecap:                         internalJobPermissions,
	model.JobTypeScheduledRecap:                internalJobPermissions,
	model.JobTypeAutoTranslationRecovery:       internalJobPermissions,
	model.JobTypeCleanupExpiredAccessTokens:    internalJobPermissions,
	model.JobTypeNotifyExpiringAccessTokens:    internalJobPermissions,
}

// jobReadPermission returns the permission required to read jobs of the type, or nil for unknown job types.
func jobReadPermission(jobType string) *model.Permission {
	return jobPermissions[jobType].read
}

// SessionHasPermissionToCreateJob returns whether the session may create the job and the permission
// that was checked. The permission is nil if jobs of this type can't be created through the API.
func (a *App) SessionHasPermissionToCreateJob(rctx request.CTX, session model.Session, job *model.Job) (bool, *model.Permission) {
	switch job.Type {
	case model.JobTypeAccessControlTeamSync:
		return a.sessionHasPermissionToTeamSyncJob(session, job)
	case model.JobTypeAccessControlSync:
		// Allow system admins to create access control sync jobs
		hasSystemPermission := a.SessionHasPermissionTo(session, model.PermissionManageSystem)
		if hasSystemPermission {
			return true, model.PermissionManageSystem
		}

		// For channel admins, check if they have permission for the specific channel/policy
		channelID := a.getChannelIDFromJobData(job.Data)
		if channelID != "" {
			// Check specific channel permission
			hasChannelPermission, _ := a.HasPermissionToChannel(rctx, session.UserId, channelID, model.PermissionManageChannelAccessRules)
			if hasChannelPermission {
				return true, model.PermissionManageChannelAccessRules
			}
		}

		// Check team admin permission. This is needed for jobs that are scoped to a team but don't specify a channel (i.e. team-level syncs).
		teamID, hasTeamID := job.Data["team_id"]
		if hasTeamID && teamID != "" && model.IsValidId(teamID) && job.Data["policy_id"] == "" {
			if a.SessionHasPermissionToTeam(session, teamID, model.PermissionManageTeamAccessRules) {
				return true, model.PermissionManageTeamAccessRules
			}
		}

		// Check team admin permission for policy-scoped syncs (e.g. triggered after policy creation).
		// Verify the team admin owns the policy via ValidateTeamAdminPolicyOwnership.
		policyID, hasPolicyID := job.Data["policy_id"]
		if hasPolicyID && policyID != "" && model.IsValidId(policyID) && hasTeamID && teamID != "" && model.IsValidId(teamID) {
			if a.SessionHasPermissionToTeam(session, teamID, model.PermissionManageTeamAccessRules) {
				if owned, appErr := a.ValidateTeamAdminPolicyOwnership(rctx, teamID, policyID); appErr == nil && owned {
					return true, model.PermissionManageTeamAccessRules
				}
			}
		}

		return false, model.PermissionManageSystem
	}

	return a.sessionHasJobPermission(rctx, session, jobPermissions[job.Type].create)
}

// SessionHasPermissionToManageJob returns whether the session may manage the job and the permission
// that was checked. The permission is nil for unknown job types.
func (a *App) SessionHasPermissionToManageJob(rctx request.CTX, session model.Session, job *model.Job) (bool, *model.Permission) {
	if job.Type == model.JobTypeAccessControlTeamSync {
		return a.sessionHasPermissionToTeamSyncJob(session, job)
	}

	return a.sessionHasJobPermission(rctx, session, jobPermissions[job.Type].manage)
}

// SessionHasPermissionToReadJob returns whether the session may read jobs of the type and the permission
// that was checked. The permission is nil for unknown job types.
func (a *App) SessionHasPermissionToReadJob(rctx request.CTX, session model.Session, jobType string) (bool, *model.Permission) {
	if jobType == model.JobTypeAccessControlTeamSync {
		if a.SessionHasPermissionTo(session, model.PermissionManageSystem) {
			return true, model.PermissionManageSystem
		}
		return a.SessionHasPermissionTo(session, model.PermissionManageTeamAccessRules), model.PermissionManageTeamAccessRules
	}

	return a.sessionHasJobPermission(rctx, session, jobPermissions[jobType].read)
}

// sessionHasPermissionToTeamSyncJob checks create and manage access to an access control team sync job.
// Team-type policies use the team ID as the policy ID, so a team admin may act on their own team's policy.
func (a *App) sessionHasPermissionToTeamSyncJob(session model.Session, job *model.Job) (bool, *model.Permission) {
	if a.SessionHasPermissionTo(session, model.PermissionManageSystem) {
		return true, model.PermissionManageSystem
	}
	if policyID, ok := job.Data["policy_id"]; ok && policyID != "" && model.IsValidId(policyID) {
		if a.SessionHasPermissionToTeam(session, policyID, model.PermissionManageTeamAccessRules) {
			return true, model.PermissionManageTeamAccessRules
		}
	}
	return false, model.PermissionManageSystem
}

func (a *App) sessionHasJobPermission(rctx request.CTX, session model.Session, permission *model.Permission) (bool, *model.Permission) {
	if permission == nil {
		return false, nil
	}

	if cur := rctx.Session(); cur.Id != session.Id || cur.UserId != session.UserId || cur.Roles != session.Roles || cur.Local != session.Local || cur.Props["scope"] != session.Props["scope"] {
		rctx = rctx.WithSession(&session)
	}

	decision, err := a.AccessEvaluation(rctx, model.AccessRequest{Action: permission.Id})
	return err == nil && decision.Decision, permission
}
