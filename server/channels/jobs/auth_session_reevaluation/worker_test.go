// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

package auth_session_reevaluation

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/mattermost/mattermost/server/public/model"
	"github.com/mattermost/mattermost/server/public/shared/mlog"
	"github.com/mattermost/mattermost/server/public/shared/request"
	"github.com/mattermost/mattermost/server/v8/channels/jobs"
	"github.com/mattermost/mattermost/server/v8/channels/utils/testutils"
)

type fakeApp struct {
	data model.StringMap
	err  error
}

func (f *fakeApp) ReevaluateAuthenticationSessions(_ request.CTX, data model.StringMap) error {
	f.data = data
	return f.err
}

func TestWorker(t *testing.T) {
	logger := mlog.CreateConsoleTestLogger(t)
	job := &model.Job{Id: model.NewId(), Type: model.JobTypeAuthSessionReevaluation, Data: model.StringMap{"user_ids": "a,b"}}

	t.Run("re-evaluates the sessions the job names", func(t *testing.T) {
		app := &fakeApp{}
		require.NoError(t, reevaluate(app, logger, job))
		assert.Equal(t, job.Data, app.data)
	})

	t.Run("a re-evaluation that fails fails the job", func(t *testing.T) {
		app := &fakeApp{err: assert.AnError}
		require.ErrorIs(t, reevaluate(app, logger, job), assert.AnError)
	})

	t.Run("runs only while re-evaluation is enabled", func(t *testing.T) {
		enabled := false
		jobServer := jobs.NewJobServer(&testutils.StaticConfigService{Cfg: &model.Config{}}, nil, nil, logger, nil, nil)
		worker := MakeWorker(jobServer, func() bool { return enabled }, &fakeApp{})
		assert.False(t, worker.IsEnabled(&model.Config{}))
		enabled = true
		assert.True(t, worker.IsEnabled(&model.Config{}))
	})
}
