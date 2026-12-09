// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

package auth_session_reevaluation

import (
	"github.com/mattermost/mattermost/server/public/model"
	"github.com/mattermost/mattermost/server/public/shared/mlog"
	"github.com/mattermost/mattermost/server/public/shared/request"
	"github.com/mattermost/mattermost/server/v8/channels/jobs"
)

const jobName = "AuthSessionReevaluation"

type AppIface interface {
	ReevaluateAuthenticationSessions(rctx request.CTX, data model.StringMap) error
}

// MakeWorker runs the re-evaluations a change to authentication policies or
// to people's roles, groups, email or attributes asks for. It has no
// scheduler: each change creates its own job.
func MakeWorker(jobServer *jobs.JobServer, enabled func() bool, app AppIface) *jobs.SimpleWorker {
	isEnabled := func(_ *model.Config) bool {
		return enabled()
	}
	execute := func(logger mlog.LoggerIFace, job *model.Job) error {
		defer jobServer.HandleJobPanic(logger, job)
		return reevaluate(app, logger, job)
	}
	return jobs.NewSimpleWorker(jobName, jobServer, execute, isEnabled)
}

func reevaluate(app AppIface, logger mlog.LoggerIFace, job *model.Job) error {
	return app.ReevaluateAuthenticationSessions(request.EmptyContext(logger), job.Data)
}
