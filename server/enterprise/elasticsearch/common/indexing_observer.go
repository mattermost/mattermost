// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.enterprise for license information.

package common

import (
	"io"
	"time"

	"github.com/mattermost/mattermost/server/public/shared/mlog"
	"github.com/mattermost/mattermost/server/v8/einterfaces"
)

// Entities of the indexing job, used as metric label values.
const (
	entityPosts    = "posts"
	entityChannels = "channels"
	entityUsers    = "users"
	entityFiles    = "files"
	// entityAll is used for phases that are not tied to an entity.
	entityAll = "all"
)

// Phases of a batch of the indexing job, used as metric label values. The
// database time of the fetch phase is also in mattermost_db_store_time, but
// that metric cannot be told apart from the retries and the waits between them.
const (
	phaseFetch        = "fetch"
	phasePrepare      = "prepare" // Build and marshal the documents, including enriching them from the database.
	phaseEnqueue      = "enqueue" // Wait to add the documents to the bulk indexer, which blocks when its workers are busy.
	phaseProgressSave = "progress_save"
	phaseFlushClose   = "flush_close"
)

// Outcomes of a document in the indexing job, used as metric label values.
const (
	docOutcomeFetched    = "fetched"
	docOutcomeEnqueued   = "enqueued"
	docOutcomeAddError   = "add_error"
	docOutcomeMarshalErr = "marshal_error"
	docOutcomeSkipped    = "skipped"
)

// Outcomes of a job, used as metric label values.
const (
	jobOutcomeSuccess  = "success"
	jobOutcomeError    = "error"
	jobOutcomeCanceled = "canceled"
	jobOutcomePending  = "pending"
)

// progressReportEvery is the minimum time between two progress logs.
const progressReportEvery = time.Minute

// indexingObserver collects the timings and counts of the batches of an
// indexing job, to expose them as metrics and as logs. Methods are safe to call
// on a nil observer. It is not safe for concurrent use: a worker runs a single
// job at a time and all the calls come from its goroutine.
type indexingObserver struct {
	backend   string
	logger    mlog.LoggerIFace
	metricsFn func() einterfaces.MetricsInterface

	// Current batch.
	fetch, enqueue time.Duration
	enqueued       int
	addErrors      int
	marshalErrors  int
	skipped        int
	dbRetries      int

	// Window since the last progress report.
	window       progressWindow
	windowEntity string
	windowCursor string // Cursor after the last batch of the window.
	lastReport   time.Time
}

type progressWindow struct {
	batches                                       int
	docs                                          int64
	fetch, prepare, enqueue                       time.Duration
	enqueued, addErrors, marshalErrors, dbRetries int
}

func newIndexingObserver(backend string, logger mlog.LoggerIFace, metricsFn func() einterfaces.MetricsInterface) *indexingObserver {
	return &indexingObserver{backend: backend, logger: logger, metricsFn: metricsFn}
}

func (o *indexingObserver) metrics() einterfaces.MetricsInterface {
	if o == nil || o.metricsFn == nil {
		return nil
	}
	return o.metricsFn()
}

// startJob resets the state at the start of a job.
func (o *indexingObserver) startJob() {
	if o == nil {
		return
	}
	o.startBatch()
	o.window = progressWindow{}
	o.windowEntity = ""
	o.lastReport = time.Now()
}

func (o *indexingObserver) startBatch() {
	if o == nil {
		return
	}
	o.fetch, o.enqueue = 0, 0
	o.enqueued, o.addErrors, o.marshalErrors, o.skipped, o.dbRetries = 0, 0, 0, 0, 0
}

// observePhase records the duration of a phase that is not part of a batch.
func (o *indexingObserver) observePhase(entity, phase string, d time.Duration) {
	if m := o.metrics(); m != nil {
		m.ObserveSearchIndexJobPhaseDuration(entity, phase, d.Seconds())
	}
}

// fetched records the time spent getting a batch from the database,
// including the retries and the waits between them.
func (o *indexingObserver) fetched(d time.Duration) {
	if o == nil {
		return
	}
	o.fetch += d
}

func (o *indexingObserver) dbRetry(entity string) {
	if o == nil {
		return
	}
	o.dbRetries++
	if m := o.metrics(); m != nil {
		m.IncrementSearchIndexJobDBRetries(entity)
	}
}

func (o *indexingObserver) marshalError() {
	if o != nil {
		o.marshalErrors++
	}
}

func (o *indexingObserver) skippedDoc() {
	if o != nil {
		o.skipped++
	}
}

// wrapAdd times the calls to add an item to the bulk indexer, which blocks
// when its workers are busy, and counts the ones that fail.
func (o *indexingObserver) wrapAdd(add func(indexName, indexOp, docID string, body io.ReadSeeker) error) func(indexName, indexOp, docID string, body io.ReadSeeker) error {
	if o == nil {
		return add
	}
	return func(indexName, indexOp, docID string, body io.ReadSeeker) error {
		start := time.Now()
		err := add(indexName, indexOp, docID, body)
		o.enqueue += time.Since(start)
		if err != nil {
			o.addErrors++
		} else {
			o.enqueued++
		}
		return err
	}
}

// switchEntity must be called before the first batch of an entity. The window
// covers a single entity, so if the previous batches were of another one it
// reports them, with their own cursor, and starts a new window at this point.
func (o *indexingObserver) switchEntity(logger mlog.LoggerIFace, entity string) {
	if o == nil || o.windowEntity == "" || o.windowEntity == entity {
		return
	}
	o.reportProgress(logger, o.windowEntity, o.windowCursor)
	o.windowEntity = ""
}

// failBatch reports the phase timings of a batch that failed, so the time
// spent on database retries is not lost.
func (o *indexingObserver) failBatch(entity string, total time.Duration) {
	if o == nil {
		return
	}
	prepare := max(total-o.fetch-o.enqueue, 0)
	if m := o.metrics(); m != nil {
		m.ObserveSearchIndexJobPhaseDuration(entity, phaseFetch, o.fetch.Seconds())
		m.ObserveSearchIndexJobPhaseDuration(entity, phasePrepare, prepare.Seconds())
		m.ObserveSearchIndexJobPhaseDuration(entity, phaseEnqueue, o.enqueue.Seconds())
	}
}

// finishBatch reports the batch that just ended: metrics for every batch, a
// debug log with its details and, at most once per progressReportEvery, an info
// log with the totals since the last one, so the progress and the time split
// between the database, the application and the bulk indexer are visible
// without debug logging.
func (o *indexingObserver) finishBatch(logger mlog.LoggerIFace, entity string, total time.Duration, fetchedDocs int64, cursor string) {
	if o == nil {
		return
	}

	prepare := max(total-o.fetch-o.enqueue, 0)

	if m := o.metrics(); m != nil {
		m.ObserveSearchIndexJobPhaseDuration(entity, phaseFetch, o.fetch.Seconds())
		m.ObserveSearchIndexJobPhaseDuration(entity, phasePrepare, prepare.Seconds())
		m.ObserveSearchIndexJobPhaseDuration(entity, phaseEnqueue, o.enqueue.Seconds())
		m.AddSearchIndexJobDocs(entity, docOutcomeFetched, int(fetchedDocs))
		m.AddSearchIndexJobDocs(entity, docOutcomeEnqueued, o.enqueued)
		m.AddSearchIndexJobDocs(entity, docOutcomeAddError, o.addErrors)
		m.AddSearchIndexJobDocs(entity, docOutcomeMarshalErr, o.marshalErrors)
		m.AddSearchIndexJobDocs(entity, docOutcomeSkipped, o.skipped)
	}

	logger.Debug("Worker: Indexing batch finished",
		mlog.String("entity", entity),
		mlog.Int("docs", fetchedDocs),
		mlog.Int("enqueued", o.enqueued),
		mlog.Int("add_errors", o.addErrors),
		mlog.Int("marshal_errors", o.marshalErrors),
		mlog.Int("skipped", o.skipped),
		mlog.Int("db_retries", o.dbRetries),
		mlog.String("fetch_duration", o.fetch.String()),
		mlog.String("prepare_duration", prepare.String()),
		mlog.String("enqueue_duration", o.enqueue.String()),
		mlog.String("cursor", cursor),
	)

	o.windowEntity = entity
	o.windowCursor = cursor

	w := &o.window
	w.batches++
	w.docs += fetchedDocs
	w.fetch += o.fetch
	w.prepare += prepare
	w.enqueue += o.enqueue
	w.enqueued += o.enqueued
	w.addErrors += o.addErrors
	w.marshalErrors += o.marshalErrors
	w.dbRetries += o.dbRetries

	if time.Since(o.lastReport) >= progressReportEvery {
		o.reportProgress(logger, entity, cursor)
	}
}

// reportProgress logs the totals of the window and starts a new one.
func (o *indexingObserver) reportProgress(logger mlog.LoggerIFace, entity, cursor string) {
	w := &o.window
	since := time.Since(o.lastReport)
	logger.Info("Worker: Indexing progress",
		mlog.String("entity", entity),
		mlog.Int("batches", w.batches),
		mlog.Int("docs", w.docs),
		mlog.Float("docs_per_second", float64(w.docs)/since.Seconds()),
		mlog.Int("enqueued", w.enqueued),
		mlog.Int("add_errors", w.addErrors),
		mlog.Int("marshal_errors", w.marshalErrors),
		mlog.Int("db_retries", w.dbRetries),
		mlog.String("fetch_duration", w.fetch.String()),
		mlog.String("prepare_duration", w.prepare.String()),
		mlog.String("enqueue_duration", w.enqueue.String()),
		mlog.String("window", since.Round(time.Second).String()),
		mlog.String("cursor", cursor),
	)
	o.window = progressWindow{}
	o.lastReport = time.Now()
}

func (o *indexingObserver) jobFinished(outcome string, d time.Duration) {
	if m := o.metrics(); m != nil {
		m.ObserveSearchIndexJobDuration(outcome, d.Seconds())
	}
}
