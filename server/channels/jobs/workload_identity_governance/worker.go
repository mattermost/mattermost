// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

package workload_identity_governance

import (
	"github.com/mattermost/mattermost/server/public/model"
	"github.com/mattermost/mattermost/server/public/shared/mlog"
	"github.com/mattermost/mattermost/server/v8/channels/jobs"
)

func MakeWorker(jobServer *jobs.JobServer, runGovernance func() error) *jobs.SimpleWorker {
	const workerName = "WorkloadIdentityGovernance"

	isEnabled := func(cfg *model.Config) bool {
		return cfg != nil && cfg.FeatureFlags != nil && cfg.FeatureFlags.IsWorkloadIdentitiesEnabled()
	}
	execute := func(logger mlog.LoggerIFace, job *model.Job) error {
		defer jobServer.HandleJobPanic(logger, job)

		return runGovernance()
	}
	return jobs.NewSimpleWorker(workerName, jobServer, execute, isEnabled)
}
