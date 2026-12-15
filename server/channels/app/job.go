// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

package app

import (
	"errors"
	"net/http"
	"strconv"
	"strings"

	"github.com/mattermost/mattermost/server/public/model"
	"github.com/mattermost/mattermost/server/public/shared/mlog"
	"github.com/mattermost/mattermost/server/public/shared/request"
	"github.com/mattermost/mattermost/server/v8/channels/store"
)

// getChannelIDFromJobData extracts channel ID from access control sync job data.
// Returns channel ID if the job is for a specific channel, empty string if it's a system-wide job.
func (a *App) getChannelIDFromJobData(jobData model.StringMap) string {
	policyID, ok := jobData["policy_id"]
	if !ok || policyID == "" {
		return ""
	}

	// In the access control system:
	// - Channel policies have ID == channelID
	// - Parent policies have their own system-wide ID
	//
	// For channel admin jobs: policy_id is channelID (since channel policy ID equals channel ID)
	// For system admin jobs: policy_id could be either channel policy ID or parent policy ID
	//
	// We return the parent_id as channelID because:
	// 1. If it's a channel policy ID, it equals the channel ID
	// 2. If it's a parent policy ID, the permission check will fail safely
	// 3. This maintains security: only users with permission to that specific ID can create the job
	return policyID
}

func (a *App) GetJob(rctx request.CTX, id string) (*model.Job, *model.AppError) {
	job, err := a.Srv().Store().Job().Get(rctx, id)
	if err != nil {
		if _, ok := errors.AsType[*store.ErrNotFound](err); ok {
			return nil, model.NewAppError("GetJob", "app.job.get.app_error", nil, "", http.StatusNotFound).Wrap(err)
		}
		return nil, model.NewAppError("GetJob", "app.job.get.app_error", nil, "", http.StatusInternalServerError).Wrap(err)
	}

	return job, nil
}

func (a *App) GetJobsByTypePage(rctx request.CTX, jobType string, page int, perPage int) ([]*model.Job, *model.AppError) {
	jobs, err := a.Srv().Store().Job().GetAllByTypePage(rctx, jobType, page, perPage)
	if err != nil {
		return nil, model.NewAppError("GetJobsByType", "app.job.get_all.app_error", nil, "", http.StatusInternalServerError).Wrap(err)
	}
	return jobs, nil
}

func (a *App) GetJobsByTypesPage(rctx request.CTX, jobType []string, page int, perPage int) ([]*model.Job, *model.AppError) {
	jobs, err := a.Srv().Store().Job().GetAllByTypesPage(rctx, jobType, page, perPage)
	if err != nil {
		return nil, model.NewAppError("GetJobsByType", "app.job.get_all.app_error", nil, "", http.StatusInternalServerError).Wrap(err)
	}
	return jobs, nil
}

func (a *App) GetJobsByTypeAndData(rctx request.CTX, jobType string, data map[string]string) ([]*model.Job, *model.AppError) {
	jobs, err := a.Srv().Store().Job().GetByTypeAndData(rctx, jobType, data, false)
	if err != nil {
		return nil, model.NewAppError("GetJobsByTypeAndData", "app.job.get_all.app_error", nil, "", http.StatusInternalServerError).Wrap(err)
	}
	return jobs, nil
}

func (a *App) GetJobsByTypesAndStatuses(rctx request.CTX, jobTypes []string, status []string, page int, perPage int) ([]*model.Job, *model.AppError) {
	jobs, err := a.Srv().Store().Job().GetAllByTypesAndStatusesPage(rctx, jobTypes, status, page*perPage, perPage)
	if err != nil {
		return nil, model.NewAppError("GetAllByTypesAndStatusesPage", "app.job.get_all.app_error", nil, "", http.StatusInternalServerError).Wrap(err)
	}
	return jobs, nil
}

func (a *App) CreateJob(rctx request.CTX, job *model.Job) (*model.Job, *model.AppError) {
	switch job.Type {
	case model.JobTypeAccessControlSync:
		// Route ABAC jobs to specialized deduplication handler
		return a.CreateAccessControlSyncJob(rctx, job.Data)
	case model.JobTypeAccessControlTeamSync:
		// Route team ABAC jobs to specialized deduplication handler
		return a.CreateAccessControlTeamSyncJob(rctx, job.Data)
	case model.JobTypeHealthCheck:
		// One run at a time: an active run is returned instead of a new one.
		run, err := a.StartHealthCheckRun(rctx)
		return run, model.AsAppError(err)
	case model.JobTypeElasticsearchPostIndexing:
		if _, ok := job.Data["index_files"]; !ok {
			if job.Data == nil {
				job.Data = model.StringMap{}
			}
			job.Data["index_files"] = strconv.FormatBool(*a.Config().ElasticsearchSettings.EnableFileIndexing)
		}
		return a.Srv().Jobs.CreateJob(rctx, job.Type, job.Data)
	default:
		return a.Srv().Jobs.CreateJob(rctx, job.Type, job.Data)
	}
}

func (a *App) CreateAccessControlSyncJob(rctx request.CTX, jobData map[string]string) (*model.Job, *model.AppError) {
	policyID := jobData["policy_id"]
	teamID := jobData["team_id"]
	requesterID := jobData["requester_id"]
	isAdmin := jobData["requester_is_admin"] == "true"

	// Remove transient fields before persisting.
	delete(jobData, "requester_id")
	delete(jobData, "requester_is_admin")

	if policyID != "" {
		a.cancelExistingAccessControlSyncJobs(rctx, model.JobTypeAccessControlSync, map[string]string{"policy_id": policyID}, "policy_id", policyID)
	}

	if teamID != "" && policyID == "" {
		a.cancelExistingAccessControlSyncJobs(rctx, model.JobTypeAccessControlSync, map[string]string{"team_id": teamID}, "team_id", teamID)
	}

	// For team-scoped syncs by non-admins, resolve which channels the
	// requester can sync based on self-inclusion (attribute match).
	if teamID != "" && policyID == "" && requesterID != "" && !isAdmin {
		channelIDs, appErr := a.resolveTeamSyncChannelIDs(rctx, teamID, requesterID)
		if appErr != nil {
			return nil, appErr
		}
		if len(channelIDs) > 0 {
			jobData["channel_ids"] = strings.Join(channelIDs, ",")
		}
	}

	job, appErr := a.Srv().Jobs.CreateJob(rctx, model.JobTypeAccessControlSync, jobData)
	if appErr != nil {
		return nil, appErr
	}

	// Assigning policies to teams and creating team syncs are system-level, so
	// only system admin (or server-internal) requests chain a team sync.
	if policyID != "" && (requesterID == "" || isAdmin) {
		if appErr := a.createTeamSyncJobsForParentPolicy(rctx, policyID); appErr != nil {
			return nil, appErr
		}
	}

	return job, nil
}

// createTeamSyncJobsForParentPolicy enqueues a team sync for each team that
// imports a parent policy. The channel sync worker skips team children, so
// without this those teams would wait for the next periodic team sync.
func (a *App) createTeamSyncJobsForParentPolicy(rctx request.CTX, policyID string) *model.AppError {
	if !a.TeamMembershipAccessControlEnabled() {
		return nil
	}

	policy, err := a.Srv().Store().AccessControlPolicy().Get(rctx, policyID)
	if err != nil {
		if _, ok := errors.AsType[*store.ErrNotFound](err); ok {
			return nil
		}
		return model.NewAppError("createTeamSyncJobsForParentPolicy", "app.pap.get_policy.app_error", nil, "", http.StatusInternalServerError).Wrap(err)
	}
	if policy.Type != model.AccessControlPolicyTypeParent {
		return nil
	}

	search := model.AccessControlPolicySearch{
		ParentID: policyID,
		Type:     model.AccessControlPolicyTypeTeam,
		Limit:    teamPoliciesMaxFetch,
	}
	for {
		teamChildren, _, err := a.Srv().Store().AccessControlPolicy().SearchPolicies(rctx, search)
		if err != nil {
			return model.NewAppError("createTeamSyncJobsForParentPolicy", "app.pap.search_access_control_policies.app_error", nil, "", http.StatusInternalServerError).Wrap(err)
		}

		// A team policy's ID is its team ID, so each job matches the one
		// "Sync now" creates for that team and shares its deduplication.
		for _, child := range teamChildren {
			if _, appErr := a.CreateAccessControlTeamSyncJob(rctx, map[string]string{"policy_id": child.ID}); appErr != nil {
				return appErr
			}
		}

		if len(teamChildren) < search.Limit {
			return nil
		}
		search.Cursor.ID = teamChildren[len(teamChildren)-1].ID
	}
}

// CreateAccessControlTeamSyncJob creates a team membership sync job, first
// canceling any pending/in-progress sync for the same policy so two never run
// concurrently. A team-type policy's ID equals its team ID, so deduplicating on
// policy_id deduplicates per team. Without this, overlapping syncs on separate
// HA nodes emit duplicate removal/addition DMs and audit records for one change.
func (a *App) CreateAccessControlTeamSyncJob(rctx request.CTX, jobData map[string]string) (*model.Job, *model.AppError) {
	policyID := jobData["policy_id"]

	// Strip transient fields before persisting. Only channel syncs inject these,
	// so this is defensive against a hand-crafted request body.
	delete(jobData, "requester_id")
	delete(jobData, "requester_is_admin")

	if policyID != "" {
		a.cancelExistingAccessControlSyncJobs(rctx, model.JobTypeAccessControlTeamSync, map[string]string{"policy_id": policyID}, "policy_id", policyID)
	}

	return a.Srv().Jobs.CreateJob(rctx, model.JobTypeAccessControlTeamSync, jobData)
}

// cancelExistingAccessControlSyncJobs cancels pending/in-progress sync jobs of
// the given type matching the data filter, for deduplication.
func (a *App) cancelExistingAccessControlSyncJobs(rctx request.CTX, jobType string, dataFilter map[string]string, logKey, logValue string) {
	existingJobs, err := a.Srv().Store().Job().GetByTypeAndData(rctx, jobType, dataFilter, true, model.JobStatusPending, model.JobStatusInProgress)
	if err != nil {
		rctx.Logger().Warn("Failed to query existing sync jobs for deduplication", mlog.Err(err))
		return
	}

	for _, job := range existingJobs {
		rctx.Logger().Info("Canceling existing access control sync job before creating new one",
			mlog.String("job_id", job.Id),
			mlog.String(logKey, logValue),
			mlog.String("status", job.Status))
		if err := a.Srv().Jobs.SetJobCanceled(job); err != nil {
			rctx.Logger().Warn("Failed to cancel existing access control sync job",
				mlog.String("job_id", job.Id),
				mlog.String(logKey, logValue),
				mlog.Err(err))
		}
	}
}

// resolveTeamSyncChannelIDs returns channel IDs the requester can sync,
// filtered by self-inclusion (same logic as SearchTeamAccessPolicies).
func (a *App) resolveTeamSyncChannelIDs(rctx request.CTX, teamID, requesterID string) ([]string, *model.AppError) {
	policies, _, appErr := a.SearchTeamAccessPolicies(rctx, teamID, requesterID, model.AccessControlPolicySearch{
		Limit: teamPoliciesMaxFetch,
	})
	if appErr != nil {
		return nil, appErr
	}

	var channelIDs []string
	for _, policy := range policies {
		if policy.Props == nil {
			continue
		}
		childIDs, ok := policy.Props["child_ids"].([]string)
		if !ok {
			// Handle []any from JSON unmarshaling
			if rawIDs, ok2 := policy.Props["child_ids"].([]any); ok2 {
				for _, raw := range rawIDs {
					if id, ok3 := raw.(string); ok3 {
						channelIDs = append(channelIDs, id)
					}
				}
				continue
			}
			continue
		}
		channelIDs = append(channelIDs, childIDs...)
	}

	return channelIDs, nil
}

func (a *App) CancelJob(rctx request.CTX, jobId string) *model.AppError {
	return a.Srv().Jobs.RequestCancellation(rctx, jobId)
}

func (a *App) UpdateJobStatus(rctx request.CTX, job *model.Job, newStatus string) *model.AppError {
	switch newStatus {
	case model.JobStatusPending:
		return a.Srv().Jobs.SetJobPending(job)
	case model.JobStatusCancelRequested:
		return a.Srv().Jobs.RequestCancellation(rctx, job.Id)
	case model.JobStatusCanceled:
		return a.Srv().Jobs.SetJobCanceled(job)
	default:
		return model.NewAppError("UpdateJobStatus", "app.job.update_status.app_error", nil, "", http.StatusInternalServerError)
	}
}
