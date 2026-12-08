// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

package cleanup_sign_in_events

import (
	"time"

	"github.com/mattermost/mattermost/server/public/model"
	"github.com/mattermost/mattermost/server/v8/channels/jobs"
)

const schedFreq = 24 * time.Hour

// MakeScheduler schedules the retention job while enabled reports the
// MultiAuthPolicy flag on. With the flag off rows are kept, as after a
// rollback to a binary without the Sign-in Log.
func MakeScheduler(jobServer *jobs.JobServer, enabled func() bool) *jobs.PeriodicScheduler {
	isEnabled := func(_ *model.Config) bool {
		return enabled()
	}
	return jobs.NewPeriodicScheduler(jobServer, model.JobTypeCleanupSignInEvents, schedFreq, isEnabled)
}
