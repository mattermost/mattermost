// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

package export_passkey_coverage

import (
	"time"

	"github.com/pkg/errors"

	"github.com/mattermost/mattermost/server/public/model"
	"github.com/mattermost/mattermost/server/v8/channels/jobs"
	"github.com/mattermost/mattermost/server/v8/channels/store"
)

const (
	timeBetweenBatches = 1 * time.Second
	pageSize           = 1000
)

type AppIface interface {
	jobs.BatchReportWorkerAppIFace
	GetPasskeyCoveragePage(afterUsername string, limit int) ([]*model.PasskeyCoverageRow, *model.AppError)
}

// MakeWorker creates a batch report worker that writes every user who could add a passkey to a CSV
// and sends it to the admin who asked for it.
func MakeWorker(jobServer *jobs.JobServer, store store.Store, app AppIface) model.Worker {
	return jobs.MakeBatchReportWorker(
		jobServer,
		store,
		app,
		timeBetweenBatches,
		"csv",
		model.PasskeyCoverageColumns,
		getData(app.GetPasskeyCoveragePage),
	)
}

func getData(getPage func(afterUsername string, limit int) ([]*model.PasskeyCoverageRow, *model.AppError)) func(jobData model.StringMap) ([]model.ReportableObject, model.StringMap, bool, error) {
	return func(jobData model.StringMap) ([]model.ReportableObject, model.StringMap, bool, error) {
		after := jobData["last_username"]
		rows, appErr := getPage(after, pageSize)
		if appErr != nil {
			return nil, nil, false, errors.Wrapf(appErr, "failed to get the next batch (last_username=%v)", after)
		}
		if len(rows) == 0 {
			return nil, nil, true, nil
		}

		reportableObjects := make([]model.ReportableObject, len(rows))
		for i := range rows {
			reportableObjects[i] = rows[i]
		}
		jobData["last_username"] = rows[len(rows)-1].Username
		return reportableObjects, jobData, false, nil
	}
}
