// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

package workload_identity_governance

import (
	"time"

	"github.com/mattermost/mattermost/server/public/model"
	"github.com/mattermost/mattermost/server/v8/channels/jobs"
)

const schedFreq = 5 * time.Minute

func MakeScheduler(jobServer *jobs.JobServer) *jobs.PeriodicScheduler {
	isEnabled := func(cfg *model.Config) bool {
		return cfg != nil && cfg.FeatureFlags != nil && cfg.FeatureFlags.IsWorkloadIdentitiesEnabled()
	}
	return jobs.NewPeriodicScheduler(jobServer, model.JobTypeWorkloadIdentityGovernance, schedFreq, isEnabled)
}
