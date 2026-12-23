// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

package jobs

import (
	"context"
	"errors"
	"fmt"
	"testing"
	"time"

	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"

	"github.com/mattermost/mattermost/server/public/model"
	"github.com/mattermost/mattermost/server/public/shared/mlog"
	"github.com/mattermost/mattermost/server/public/shared/request"
	"github.com/mattermost/mattermost/server/v8/channels/store/storetest"
	"github.com/mattermost/mattermost/server/v8/platform/services/tracing"
)

const jobMarker = "PRIVATE-JOB-DATA"

func makeTracedJobServer(t *testing.T) (*JobServer, *storetest.Store, *tracing.Recorder) {
	t.Helper()
	jobServer, mockStore := makeTeamEditionJobServer(t)
	// Every job is traced, whatever the ratio.
	service, recorder, err := tracing.NewForTest(model.TracingSettings{
		Enable: model.NewPointer(true), OTLPEndpoint: model.NewPointer("localhost:4317"), SamplingRatio: model.NewPointer(0.0),
	}, mlog.CreateConsoleTestLogger(t))
	require.NoError(t, err)
	t.Cleanup(func() { require.NoError(t, service.Shutdown(context.Background())) })
	jobServer.SetTracing(service)
	return jobServer, mockStore, recorder
}

func claimTestJob(t *testing.T, jobServer *JobServer, mockStore *storetest.Store, id string) *model.Job {
	t.Helper()
	claimed := &model.Job{
		Id: id, Type: model.JobTypeMigrations, Status: model.JobStatusInProgress, Progress: 50, Data: model.StringMap{"key": jobMarker},
	}
	mockStore.JobStore.On("UpdateStatusOptimistically", id, model.JobStatusPending, model.JobStatusInProgress).Return(claimed, nil).Once()
	job, appErr := jobServer.ClaimJob(&model.Job{Id: id})
	require.Nil(t, appErr)
	return job
}

func TestJobTracing(t *testing.T) {
	setError := func(srv *JobServer, job *model.Job) *model.AppError {
		return srv.SetJobError(job, model.NewAppError("where", "id", nil, jobMarker, 500).Wrap(errors.New(jobMarker)))
	}
	for name, tc := range map[string]struct {
		finish      func(*JobServer, *model.Job) *model.AppError
		status      string
		optimistic  bool
		failed      bool
		interrupted bool
	}{
		"success":               {finish: (*JobServer).SetJobSuccess, status: model.JobStatusSuccess},
		"warning":               {finish: (*JobServer).SetJobWarning, status: model.JobStatusWarning},
		"canceled":              {finish: (*JobServer).SetJobCanceled, status: model.JobStatusCanceled},
		"error":                 {finish: setError, status: model.JobStatusError, optimistic: true, failed: true},
		"error without details": {finish: func(srv *JobServer, job *model.Job) *model.AppError { return srv.SetJobError(job, nil) }, status: model.JobStatusError, failed: true},
		"pending":               {finish: (*JobServer).SetJobPending, status: model.JobStatusPending, interrupted: true},
		"reset":                 {finish: (*JobServer).ResetJob, status: model.JobStatusPending, optimistic: true, interrupted: true},
	} {
		for _, saveFails := range []bool{false, true} {
			t.Run(fmt.Sprintf("%s, save fails: %t", name, saveFails), func(t *testing.T) {
				jobServer, mockStore, recorder := makeTracedJobServer(t)
				job := claimTestJob(t, jobServer, mockStore, "job1")
				require.Empty(t, recorder.Spans())

				var saveErr error
				if saveFails {
					saveErr = errors.New(jobMarker)
				}
				if tc.optimistic {
					mockStore.JobStore.On("UpdateOptimistically", mock.Anything, model.JobStatusInProgress).Return(job, saveErr)
				} else {
					mockStore.JobStore.On("UpdateStatus", "job1", tc.status).Return(job, saveErr)
				}
				require.Equal(t, saveFails, tc.finish(jobServer, job) != nil)
				_ = tc.finish(jobServer, job)

				spans := recorder.Spans()
				require.Len(t, spans, 1)
				attributes := map[string]any{"mattermost.job.type": model.JobTypeMigrations, "mattermost.job.id": "job1"}
				if !saveFails {
					attributes["mattermost.job.status"] = tc.status
				}
				if tc.interrupted {
					attributes["mattermost.job.interrupted"] = true
				}
				require.Equal(t, attributes, spans[0].Attributes)
				require.Equal(t, "job migrations", spans[0].Name)
				require.Equal(t, "job", spans[0].Site)
				require.Empty(t, spans[0].ParentID)
				require.Equal(t, saveFails || tc.failed, spans[0].Error)
				require.NotContains(t, fmt.Sprint(spans), jobMarker)
			})
		}
	}

	t.Run("job claimed by another node", func(t *testing.T) {
		jobServer, mockStore, recorder := makeTracedJobServer(t)
		mockStore.JobStore.On("UpdateStatusOptimistically", "job1", model.JobStatusPending, model.JobStatusInProgress).Return(nil, nil)
		job, appErr := jobServer.ClaimJob(&model.Job{Id: "job1"})
		require.Nil(t, appErr)
		require.Nil(t, job)

		other := &model.Job{Id: "job1", Type: model.JobTypeMigrations}
		mockStore.JobStore.On("UpdateStatus", "job1", model.JobStatusCanceled).Return(other, nil)
		require.Nil(t, jobServer.SetJobCanceled(other))
		require.Empty(t, recorder.Spans())
	})

	t.Run("job claimed again", func(t *testing.T) {
		jobServer, mockStore, recorder := makeTracedJobServer(t)
		claimTestJob(t, jobServer, mockStore, "job1")
		job := claimTestJob(t, jobServer, mockStore, "job1")
		mockStore.JobStore.On("UpdateStatus", "job1", model.JobStatusSuccess).Return(job, nil)
		require.Nil(t, jobServer.SetJobSuccess(job))

		spans := recorder.Spans()
		require.Len(t, spans, 2)
		require.Equal(t, true, spans[0].Attributes["mattermost.job.interrupted"])
		require.Equal(t, model.JobStatusSuccess, spans[1].Attributes["mattermost.job.status"])
		require.NotEqual(t, spans[0].TraceID, spans[1].TraceID)
	})

	t.Run("limit", func(t *testing.T) {
		jobServer, _, recorder := makeTracedJobServer(t)
		for i := range maxJobSpans + 1 {
			jobServer.spans.start(&model.Job{Id: fmt.Sprint("job", i), Type: model.JobTypeMigrations})
		}
		jobServer.spans.interruptAll()
		require.Len(t, recorder.Spans(), maxJobSpans)
	})
}

func TestResetJobErasesProgress(t *testing.T) {
	jobServer, mockStore := makeTeamEditionJobServer(t)
	mockStore.JobStore.On("UpdateOptimistically", &model.Job{Id: "job1", Status: model.JobStatusPending}, model.JobStatusInProgress).Return(nil, nil).Once()
	require.Nil(t, jobServer.ResetJob(&model.Job{Id: "job1", Status: model.JobStatusInProgress, Progress: 50, Data: model.StringMap{"key": "value"}}))
}

func TestStopWorkersEndsJobSpans(t *testing.T) {
	jobServer, mockStore, recorder := makeTracedJobServer(t)
	mockStore.JobStore.On("GetAllByStatus", mock.Anything, model.JobStatusPending).Return([]*model.Job{}, nil).Maybe()

	started := make(chan struct{})
	worker := MakeBatchWorker(jobServer, mockStore, time.Millisecond, func(request.CTX, *model.Job) bool {
		select {
		case <-started:
		default:
			close(started)
		}
		return false
	})
	jobServer.RegisterJobType(model.JobTypeMigrations, worker, nil)
	require.NoError(t, jobServer.StartWorkers())

	job := &model.Job{Id: "batch", Type: model.JobTypeMigrations}
	mockStore.JobStore.On("UpdateStatusOptimistically", "batch", model.JobStatusPending, model.JobStatusInProgress).Return(job, nil).Once()
	mockStore.JobStore.On("UpdateStatus", "batch", model.JobStatusPending).Return(job, nil).Once()
	worker.JobChannel() <- *job
	<-started
	claimTestJob(t, jobServer, mockStore, "leftover")

	stopped := make(chan error, 1)
	go func() { stopped <- jobServer.StopWorkers() }()
	select {
	case err := <-stopped:
		require.NoError(t, err)
	case <-time.After(30 * time.Second):
		require.Fail(t, "StopWorkers hangs")
	}

	spans := recorder.Spans()
	require.Len(t, spans, 2)
	require.Equal(t, model.JobStatusPending, spans[0].Attributes["mattermost.job.status"])
	require.Equal(t, true, spans[0].Attributes["mattermost.job.interrupted"])
	require.Equal(t, "leftover", spans[1].Attributes["mattermost.job.id"])
	require.Equal(t, true, spans[1].Attributes["mattermost.job.interrupted"])
	require.NotContains(t, spans[1].Attributes, "mattermost.job.status")
}

func TestStopWorkersEndsJobSpansWhileWorkersAreOff(t *testing.T) {
	jobServer, mockStore, recorder := makeTracedJobServer(t)
	claimTestJob(t, jobServer, mockStore, "leftover")

	require.ErrorIs(t, jobServer.StopWorkers(), ErrWorkersNotRunning)
	spans := recorder.Spans()
	require.Len(t, spans, 1)
	require.Equal(t, true, spans[0].Attributes["mattermost.job.interrupted"])
}
