// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

package cleanup_sign_in_events

import (
	"time"

	"github.com/mattermost/mattermost/server/public/model"
	"github.com/mattermost/mattermost/server/public/shared/mlog"
	"github.com/mattermost/mattermost/server/v8/channels/jobs"
	"github.com/mattermost/mattermost/server/v8/channels/store"
)

const (
	jobName   = "CleanupSignInEvents"
	batchSize = 1000
)

func MakeWorker(jobServer *jobs.JobServer, enabled func() bool, now func() time.Time) *jobs.SimpleWorker {
	isEnabled := func(_ *model.Config) bool {
		return enabled()
	}
	execute := func(logger mlog.LoggerIFace, job *model.Job) error {
		defer jobServer.HandleJobPanic(logger, job)

		deleted, err := deleteExpired(jobServer.Store.SignInEvent(), now(), batchSize)
		if err != nil {
			return err
		}
		logger.Debug("Removed old Sign-in Log rows", mlog.Int("count", deleted))
		return nil
	}
	return jobs.NewSimpleWorker(jobName, jobServer, execute, isEnabled)
}

// deleteExpired removes the rows past the retention period, in batches.
func deleteExpired(st store.SignInEventStore, now time.Time, limit int) (int64, error) {
	cutoff := now.AddDate(0, 0, -model.SignInEventRetentionDays).UnixMilli()
	var total int64
	for {
		deleted, err := st.DeleteOlderThan(cutoff, limit)
		if err != nil {
			return total, err
		}
		total += deleted
		if deleted < int64(limit) {
			return total, nil
		}
	}
}
