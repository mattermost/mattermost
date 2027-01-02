// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

package jobs

import (
	"encoding/json"
	"errors"
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/mattermost/mattermost/server/public/model"
	"github.com/mattermost/mattermost/server/public/shared/mlog"
	"github.com/mattermost/mattermost/server/public/shared/request"
	"github.com/mattermost/mattermost/server/v8/channels/store"
	"github.com/mattermost/mattermost/server/v8/einterfaces"
)

// only the calls needed by these tests are implemented here
// any other store or metrics call will panic through the embedded nil interface
type completionTestStore struct {
	store.Store
	jobs *completionTestJobStore
}

func (s *completionTestStore) Job() store.JobStore { return s.jobs }

type completionTestJobStore struct {
	store.JobStore
	persisted        model.Job
	failProgress     bool
	transitions      []string
	progressAttempts int
	injectedFailures int
}

func (s *completionTestJobStore) snapshot() *model.Job {
	copy := s.persisted
	copy.Data = maps.Clone(s.persisted.Data)
	return &copy
}

func (s *completionTestJobStore) UpdateStatusOptimistically(id, currentStatus, newStatus string) (*model.Job, error) {
	if s.persisted.Id != id || s.persisted.Status != currentStatus {
		return nil, nil
	}
	s.persisted.Status = newStatus
	s.transitions = append(s.transitions, newStatus)
	return s.snapshot(), nil
}

// match the conditional sql update and save nothing if the write fails
// save the job fields only when the write succeeds and the status still matches
func (s *completionTestJobStore) UpdateOptimistically(job *model.Job, currentStatus string) (*model.Job, error) {
	if job.Status == model.JobStatusInProgress && job.Progress == 100 {
		s.progressAttempts++
		if s.failProgress {
			s.failProgress = false
			s.injectedFailures++
			return nil, errors.New("injected transient progress write failure")
		}
	}
	if s.persisted.Id != job.Id || s.persisted.Status != currentStatus {
		return nil, nil
	}
	s.persisted.Status = job.Status
	s.persisted.Progress = job.Progress
	s.persisted.Data = maps.Clone(job.Data)
	s.transitions = append(s.transitions, job.Status)
	return s.snapshot(), nil
}

// match the sql status update and only change the status
// keep progress and data as they are without checking the previous status
func (s *completionTestJobStore) UpdateStatus(id, status string) (*model.Job, error) {
	if s.persisted.Id != id {
		return nil, errors.New("job not found")
	}
	s.persisted.Status = status
	s.transitions = append(s.transitions, status)
	return s.snapshot(), nil
}

type completionTestMetrics struct {
	einterfaces.MetricsInterface
	increments int
	decrements int
}

func (m *completionTestMetrics) IncrementJobActive(string) { m.increments++ }
func (m *completionTestMetrics) DecrementJobActive(string) { m.decrements++ }

// check that a failed progress write never turns into a successful job
func TestWorkerCompletionStopsAfterProgressError(t *testing.T) {
	for _, workerType := range []string{"simple", "batch"} {
		for _, injectFailure := range []bool{false, true} {
			name := workerType + "/control"
			if injectFailure {
				name = workerType + "/progress_write_failure"
			}
			t.Run(name, func(t *testing.T) {
				jobStore := &completionTestJobStore{
					persisted:    model.Job{Id: "completion_job", Type: "completion_type", Status: model.JobStatusPending},
					failProgress: injectFailure,
					transitions:  []string{model.JobStatusPending},
				}
				metrics := &completionTestMetrics{}
				logger := mlog.CreateConsoleTestLogger(t)
				var events []model.Job
				server := NewJobServer(nil, &completionTestStore{jobs: jobStore}, metrics, logger, func(event *model.WebSocketEvent) {
					var payload model.Job
					if err := json.Unmarshal([]byte(event.GetData()["job"].(string)), &payload); err != nil {
						t.Fatalf("decode job event: %v", err)
					}
					events = append(events, payload)
				}, nil)
				executions := 0
				if workerType == "simple" {
					worker := NewSimpleWorker("completion", server, func(mlog.LoggerIFace, *model.Job) error {
						executions++
						return nil
					}, func(*model.Config) bool { return true })
					worker.DoJob(jobStore.snapshot())
				} else {
					worker := MakeBatchWorker(server, server.Store, 0, nil)
					worker.doBatch = func(_ request.CTX, job *model.Job) bool {
						executions++
						worker.setJobSuccess(logger, job)
						return true
					}
					worker.DoJob(jobStore.snapshot())
				}
				if executions != 1 {
					t.Fatalf("execute calls = %d, want 1", executions)
				}

				wantStatus, wantProgress, wantFailures := model.JobStatusSuccess, int64(100), 0
				wantTransitions := []string{model.JobStatusPending, model.JobStatusInProgress, model.JobStatusInProgress, model.JobStatusSuccess}
				if injectFailure {
					wantStatus, wantProgress, wantFailures = model.JobStatusError, -1, 1
					wantTransitions = []string{model.JobStatusPending, model.JobStatusInProgress, model.JobStatusError}
				}
				if jobStore.persisted.Status != wantStatus || jobStore.persisted.Progress != wantProgress {
					t.Errorf("persisted status/progress = %s/%d, want %s/%d", jobStore.persisted.Status, jobStore.persisted.Progress, wantStatus, wantProgress)
				}
				if metrics.increments != 1 || metrics.decrements != 1 {
					t.Errorf("metric increments/decrements = %d/%d, want 1/1", metrics.increments, metrics.decrements)
				}
				if jobStore.progressAttempts != 1 || jobStore.injectedFailures != wantFailures {
					t.Errorf("progress attempts/failures = %d/%d, want 1/%d", jobStore.progressAttempts, jobStore.injectedFailures, wantFailures)
				}
				if !slices.Equal(jobStore.transitions, wantTransitions) {
					t.Errorf("transitions = %v, want %v", jobStore.transitions, wantTransitions)
				}
				var eventStatuses []string
				for _, event := range events {
					eventStatuses = append(eventStatuses, event.Status)
				}
				if !slices.Equal(eventStatuses, wantTransitions[1:]) {
					t.Errorf("event statuses = %v, want %v", eventStatuses, wantTransitions[1:])
				}
				if len(events) > 0 {
					last := events[len(events)-1]
					if last.Progress != wantProgress || last.Data["error"] != jobStore.persisted.Data["error"] {
						t.Errorf("final event has inconsistent progress or error: progress=%d error=%q", last.Progress, last.Data["error"])
					}
				}
				if injectFailure && !strings.Contains(jobStore.persisted.Data["error"], "injected transient progress write failure") {
					t.Errorf("persisted error does not contain injected failure: %q", jobStore.persisted.Data["error"])
				}
				if !injectFailure && jobStore.persisted.Data["error"] != "" {
					t.Errorf("control has unexpected persisted error: %q", jobStore.persisted.Data["error"])
				}
				t.Logf("transitions=%v status=%s progress=%d active=%d increments=%d decrements=%d error=%q",
					jobStore.transitions, jobStore.persisted.Status, jobStore.persisted.Progress,
					metrics.increments-metrics.decrements, metrics.increments, metrics.decrements, jobStore.persisted.Data["error"])
			})
		}
	}
}
