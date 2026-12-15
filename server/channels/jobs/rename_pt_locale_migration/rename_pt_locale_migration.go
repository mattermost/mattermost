// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

package rename_pt_locale_migration

import (
	"time"

	"github.com/pkg/errors"

	"github.com/mattermost/mattermost/server/public/model"
	"github.com/mattermost/mattermost/server/v8/channels/jobs"
	"github.com/mattermost/mattermost/server/v8/channels/store"
)

const (
	timeBetweenBatches = 1 * time.Second
	batchSize          = 1000
)

// MakeWorker creates a batch migration worker that moves users from the
// retired pt locale to pt-PT.
func MakeWorker(jobServer *jobs.JobServer, store store.Store, app jobs.BatchMigrationWorkerAppIFace) model.Worker {
	return jobs.MakeBatchMigrationWorker(
		jobServer,
		store,
		app,
		model.MigrationKeyRenamePtLocale,
		timeBetweenBatches,
		doRenamePtLocaleMigrationBatch,
	)
}

func doRenamePtLocaleMigrationBatch(data model.StringMap, store store.Store) (model.StringMap, bool, error) {
	moved, err := store.User().RenameLocale("pt", "pt-PT", batchSize)
	if err != nil {
		return nil, false, errors.Wrap(err, "failed to rename the pt locale")
	}

	if moved == 0 {
		store.User().ClearCaches()
		return nil, true, nil
	}

	return nil, false, nil
}
