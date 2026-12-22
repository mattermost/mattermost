// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

package jobs

import (
	"context"
	"sync"

	"github.com/mattermost/mattermost/server/public/model"
	"github.com/mattermost/mattermost/server/v8/platform/services/tracing"
)

// maxJobSpans is far above the number of jobs that a server can run at once. It limits the spans of
// jobs whose workers never report an end.
const maxJobSpans = 1000

// jobSpan is the span of a job. All methods do nothing on a nil jobSpan.
type jobSpan struct {
	span *tracing.Span
}

// end finishes the span with the status that the job now has. If saving the status failed, the job's
// real status is unknown, and the span is marked as failed instead.
func (s *jobSpan) end(status string, saveErr *model.AppError) {
	if s == nil {
		return
	}
	if status == model.JobStatusPending {
		s.span.SetAttributes(tracing.JobInterrupted())
	}
	if saveErr == nil {
		s.span.SetAttributes(tracing.JobStatus(status))
	}
	if saveErr != nil || status == model.JobStatusError {
		s.span.SetError()
	}
	s.span.End()
}

// interrupt finishes the span of a job that stopped without reporting a status.
func (s *jobSpan) interrupt() {
	s.span.SetAttributes(tracing.JobInterrupted())
	s.span.End()
}

// jobSpans holds the spans of the jobs that this server has claimed. It has a mutex of its own,
// because workers use it while StopWorkers holds JobServer.mut and waits for them.
type jobSpans struct {
	mut     sync.Mutex
	service *tracing.Service
	spans   map[string]*jobSpan
}

func (s *jobSpans) start(job *model.Job) {
	s.mut.Lock()
	defer s.mut.Unlock()

	// The worker that claimed the job before never reported an end.
	if old := s.spans[job.Id]; old != nil {
		delete(s.spans, job.Id)
		old.interrupt()
	}
	if s.service == nil || len(s.spans) >= maxJobSpans {
		return
	}
	_, span := s.service.StartSampledTrace(context.Background(), tracing.SiteJob, "job "+job.Type, tracing.JobType(job.Type), tracing.JobID(job.Id))
	if span == nil {
		return
	}
	if s.spans == nil {
		s.spans = map[string]*jobSpan{}
	}
	s.spans[job.Id] = &jobSpan{span}
}

// take removes and returns the span of a job, or nil if this server hasn't claimed the job. Call it
// before saving the job's new status, because the job can be claimed again right after that.
func (s *jobSpans) take(jobID string) *jobSpan {
	s.mut.Lock()
	defer s.mut.Unlock()
	span := s.spans[jobID]
	delete(s.spans, jobID)
	return span
}

// interruptAll ends the spans of jobs that are still running after all workers have stopped.
func (s *jobSpans) interruptAll() {
	s.mut.Lock()
	defer s.mut.Unlock()
	for _, span := range s.spans {
		span.interrupt()
	}
	clear(s.spans)
}

// SetTracing makes the job server create a trace of each job it runs.
func (srv *JobServer) SetTracing(service *tracing.Service) {
	srv.spans.mut.Lock()
	defer srv.spans.mut.Unlock()
	srv.spans.service = service
}
