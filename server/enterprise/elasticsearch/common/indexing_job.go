// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.enterprise for license information.

package common

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"net/http"
	"strconv"
	"sync"
	"time"

	"github.com/mattermost/mattermost/server/public/shared/request"
	"github.com/mattermost/mattermost/server/v8/channels/store"

	"github.com/mattermost/mattermost/server/public/model"
	"github.com/mattermost/mattermost/server/public/shared/mlog"
	"github.com/mattermost/mattermost/server/v8/channels/jobs"
	"github.com/mattermost/mattermost/server/v8/einterfaces"
	"github.com/mattermost/mattermost/server/v8/platform/shared/filestore"
)

const (
	timeBetweenBatches = 100 * time.Millisecond

	estimatedPostCount    = 10000000
	estimatedChannelCount = 100000
	estimatedFilesCount   = 100000
	estimatedUserCount    = 10000
)

const (
	indexOp  = "index"
	deleteOp = "delete"
)

func NewIndexerWorker(name string,
	backend string,
	jobServer *jobs.JobServer,
	logger mlog.LoggerIFace,
	fileBackend filestore.FileBackend,
	licenseFn func() *model.License,
	metricsFn func() einterfaces.MetricsInterface,
	createBulkProcessorFn func(retryCtx context.Context) error,
	addItemToBulkProcessorFn func(indexName string, indexOp string, docID string, body io.ReadSeeker) error,
	closeBulkProcessorFn func() (int64, error),
	isIndexEmptyFn func(indexName string) (bool, error),
) *IndexerWorker {
	obs := newIndexingObserver(backend, logger, metricsFn)
	return &IndexerWorker{
		name:                   name,
		backend:                backend,
		stoppedCh:              make(chan bool, 1),
		jobs:                   make(chan model.Job),
		jobServer:              jobServer,
		logger:                 logger,
		fileBackend:            fileBackend,
		license:                licenseFn,
		stopped:                true,
		createBulkProcessor:    createBulkProcessorFn,
		addItemToBulkProcessor: obs.wrapAdd(addItemToBulkProcessorFn),
		closeBulkProcessor:     closeBulkProcessorFn,
		obs:                    obs,
		isIndexEmpty:           isIndexEmptyFn,
		emptyIndexes:           make(map[string]bool),
	}
}

type IndexerWorker struct {
	name    string
	backend string
	// stateMut protects stopCh and stopped and helps enforce
	// ordering in case subsequent Run or Stop calls are made.
	stateMut    sync.Mutex
	stopCh      chan struct{}
	stopped     bool
	stoppedCh   chan bool
	jobs        chan model.Job
	jobServer   *jobs.JobServer
	logger      mlog.LoggerIFace
	fileBackend filestore.FileBackend

	license func() *model.License

	createBulkProcessor    func(retryCtx context.Context) error
	closeBulkProcessor     func() (int64, error)
	addItemToBulkProcessor func(indexName, indexOp, docID string, body io.ReadSeeker) error

	// obs reports the timings and counts of the batches of the running job.
	obs          *indexingObserver
	isIndexEmpty func(indexName string) (bool, error)

	// emptyIndexes records, per index, whether it was empty when the current
	// job first touched it. Deletes sent to such an index can only return 404.
	emptyIndexes   map[string]bool
	skippedDeletes int64
}

type IndexingProgress struct {
	Now            time.Time
	StartAtTime    int64
	EndAtTime      int64
	LastEntityTime int64

	TotalPostsCount int64
	DonePostsCount  int64
	DonePosts       bool
	LastPostID      string

	TotalFilesCount int64
	DoneFilesCount  int64
	DoneFiles       bool
	LastFileID      string

	TotalChannelsCount int64
	DoneChannelsCount  int64
	DoneChannels       bool
	LastChannelID      string

	TotalUsersCount int64
	DoneUsersCount  int64
	DoneUsers       bool
	LastUserID      string
}

func (ip *IndexingProgress) CurrentProgress() int64 {
	current := ip.DonePostsCount + ip.DoneChannelsCount + ip.DoneUsersCount + ip.DoneFilesCount
	total := ip.TotalPostsCount + ip.TotalChannelsCount + ip.TotalFilesCount + ip.TotalUsersCount
	if total == 0 {
		return 100
	}
	progress := current * 100 / total
	if progress > 100 {
		return 100
	}
	return progress
}

func (ip *IndexingProgress) IsDone(job *model.Job) bool {
	// an entity's progress is completed if it was specified not to be indexed, or if it's completed indexing.

	donePosts := job.Data["index_posts"] == "false" || ip.DonePosts
	doneChannels := job.Data["index_channels"] == "false" || ip.DoneChannels
	doneUsers := job.Data["index_users"] == "false" || ip.DoneUsers
	doneFiles := job.Data["index_files"] == "false" || ip.DoneFiles

	return donePosts && doneChannels && doneUsers && doneFiles
}

func (worker *IndexerWorker) Run() {
	worker.stateMut.Lock()
	// We have to re-assign the stop channel again, because
	// it might happen that the job was restarted due to a config change.
	if worker.stopped {
		worker.stopped = false
		worker.stopCh = make(chan struct{})
	} else {
		worker.stateMut.Unlock()
		return
	}
	// Run is called from a separate goroutine and doesn't return.
	// So we cannot Unlock in a defer clause.
	worker.stateMut.Unlock()

	worker.logger.Debug("Worker Started")

	defer func() {
		worker.logger.Debug("Worker: Finished")
		worker.stoppedCh <- true
	}()

	for {
		select {
		case <-worker.stopCh:
			worker.logger.Debug("Worker: Received stop signal")
			return
		case job := <-worker.jobs:
			worker.DoJob(&job)
		}
	}
}

func (worker *IndexerWorker) Stop() {
	worker.stateMut.Lock()
	defer worker.stateMut.Unlock()

	// Set to close, and if already closed before, then return.
	if worker.stopped {
		return
	}
	worker.stopped = true

	worker.logger.Debug("Worker Stopping")
	close(worker.stopCh)
	<-worker.stoppedCh
}

func (worker *IndexerWorker) JobChannel() chan<- model.Job {
	return worker.jobs
}

func (worker *IndexerWorker) IsEnabled(cfg *model.Config) bool {
	if license := worker.license(); license == nil || !*license.Features.Elasticsearch {
		return false
	}

	if *cfg.ElasticsearchSettings.EnableIndexing {
		return true
	}

	return false
}

func (worker *IndexerWorker) initEntitiesToIndex(job *model.Job) {
	// Specifying entities to index is optional, and even when specified, all entities need not be specified.
	// This function parses the provided job data and sets enabled or disabled value for each entity,
	// so that rest of the code can use job.Data as the source of truth to decide if an entity was
	// to be indexed or not.

	if job.Data == nil {
		job.Data = model.StringMap{}
	}

	indexPostsRaw, ok := job.Data["index_posts"]
	job.Data["index_posts"] = strconv.FormatBool(!ok || indexPostsRaw == "true")

	indexChannelsRaw, ok := job.Data["index_channels"]
	job.Data["index_channels"] = strconv.FormatBool(!ok || indexChannelsRaw == "true")

	indexUsersRaw, ok := job.Data["index_users"]
	job.Data["index_users"] = strconv.FormatBool(!ok || indexUsersRaw == "true")

	indexFilesRaw, ok := job.Data["index_files"]
	job.Data["index_files"] = strconv.FormatBool(!ok || indexFilesRaw == "true")
}

func (worker *IndexerWorker) DoJob(job *model.Job) {
	logger := worker.logger.With(jobs.JobLoggerFields(job)...)
	logger.Debug("Worker: Received a new candidate job.")
	defer worker.jobServer.HandleJobPanic(logger, job)

	var appErr *model.AppError
	job, appErr = worker.jobServer.ClaimJob(job)
	if appErr != nil {
		logger.Warn("Worker: Error occurred while trying to claim job", mlog.Err(appErr))
		return
	} else if job == nil {
		return
	}

	logger.Info("Worker: Indexing job claimed by worker")

	jobStart := time.Now()
	jobOutcome := jobOutcomeError
	defer func() {
		worker.obs.jobFinished(jobOutcome, time.Since(jobStart))
	}()
	worker.obs.startJob()

	// retryCtx ends the retries of unconfirmed items, so a canceled or stopped
	// job does not wait for them when closing the bulk processor.
	retryCtx, cancelRetries := context.WithCancel(context.Background())
	defer cancelRetries()

	worker.emptyIndexes = make(map[string]bool)
	worker.skippedDeletes = 0

	err := worker.createBulkProcessor(retryCtx)
	if err != nil {
		logger.Error("Worker: Failed to setup bulk processor", mlog.Err(err))
		appErr := model.NewAppError("IndexerWorker", "ent.elasticsearch.indexer.do_job.create_bulk_processor.error", nil, "", http.StatusInternalServerError).Wrap(err)
		if err2 := worker.jobServer.SetJobError(job, appErr); err2 != nil {
			logger.Error("Worker: Failed to set job error", mlog.Err(err2), mlog.NamedErr("set_error", appErr))
		}
		return
	}

	// closeOnce ensures the bulk processor is flushed and closed exactly once
	// regardless of which exit path is taken. numFailed is set by the first call
	// and read by the success path; logging is handled by closeBulkProcessor itself.
	var (
		closeOnce sync.Once
		numFailed int64
	)
	doClose := func() {
		closeOnce.Do(func() {
			closeStart := time.Now()
			numFailed, _ = worker.closeBulkProcessor()
			closeDuration := time.Since(closeStart)
			worker.obs.observePhase(entityAll, phaseFlushClose, closeDuration)
			logger.Info("Worker: Bulk processor closed", mlog.String("close_duration", closeDuration.String()))
		})
	}
	defer doClose()

	worker.initEntitiesToIndex(job)
	progress, err := initProgress(logger, worker.jobServer, job, worker.backend)
	if err != nil {
		return
	}

	cfg := worker.jobServer.Config().ElasticsearchSettings
	logger.Info("Worker: Indexing job started",
		mlog.String("backend", worker.backend),
		mlog.Int("batch_size", *cfg.BatchSize),
		mlog.Int("bulk_workers", NumIndexWorkers()),
		mlog.Int("request_timeout_seconds", *cfg.RequestTimeoutSeconds),
		mlog.Int("aggregate_posts_after_days", *cfg.AggregatePostsAfterDays),
		mlog.String("index_posts", job.Data["index_posts"]),
		mlog.String("index_channels", job.Data["index_channels"]),
		mlog.String("index_users", job.Data["index_users"]),
		mlog.String("index_files", job.Data["index_files"]),
		mlog.Int("start_time", progress.StartAtTime),
		mlog.Int("end_time", progress.EndAtTime),
		mlog.Int("resume_time", progress.LastEntityTime),
		mlog.Int("done_posts_count", progress.DonePostsCount),
		mlog.Int("total_posts_count", progress.TotalPostsCount),
		mlog.Int("total_channels_count", progress.TotalChannelsCount),
		mlog.Int("total_users_count", progress.TotalUsersCount),
		mlog.Int("total_files_count", progress.TotalFilesCount),
	)

	var cancelContext request.CTX = request.EmptyContext(worker.logger)
	cancelCtx, cancelCancelWatcher := context.WithCancel(context.Background())
	cancelWatcherChan := make(chan struct{}, 1)
	cancelContext = cancelContext.WithContext(cancelCtx)
	go worker.jobServer.CancellationWatcher(cancelContext, job.Id, cancelWatcherChan)
	defer cancelCancelWatcher()

	for {
		select {
		case <-cancelWatcherChan:
			logger.Info("Worker: Indexing job has been canceled via CancellationWatcher")
			jobOutcome = jobOutcomeCanceled
			cancelRetries()
			if err := worker.jobServer.SetJobCanceled(job); err != nil {
				logger.Error("Worker: Failed to mark job as cancelled", mlog.Err(err))
			}
			return

		case <-worker.stopCh:
			logger.Info("Worker: Indexing has been canceled via Worker Stop. Setting the job back to pending.")
			jobOutcome = jobOutcomePending
			cancelRetries()
			if err := worker.jobServer.SetJobPending(job); err != nil {
				logger.Error("Worker: Failed to mark job as canceled", mlog.Err(err))
			}
			return

		case <-time.After(timeBetweenBatches):
			var err *model.AppError
			if progress, err = worker.IndexBatch(logger, progress, job); err != nil {
				logger.Error("Worker: Failed to index batch for job", mlog.Err(err))
				if err2 := worker.jobServer.SetJobError(job, err); err2 != nil {
					logger.Error("Worker: Failed to set job error", mlog.Err(err2), mlog.NamedErr("set_error", err))
				}
				return
			}

			// Storing the batch progress in metadata.
			if job.Data == nil {
				job.Data = make(model.StringMap)
			}

			job.Data["done_posts_count"] = strconv.FormatInt(progress.DonePostsCount, 10)
			job.Data["done_channels_count"] = strconv.FormatInt(progress.DoneChannelsCount, 10)
			job.Data["done_users_count"] = strconv.FormatInt(progress.DoneUsersCount, 10)
			job.Data["done_files_count"] = strconv.FormatInt(progress.DoneFilesCount, 10)

			job.Data["total_posts_count"] = strconv.FormatInt(progress.TotalPostsCount, 10)
			job.Data["total_channels_count"] = strconv.FormatInt(progress.TotalChannelsCount, 10)
			job.Data["total_users_count"] = strconv.FormatInt(progress.TotalUsersCount, 10)
			job.Data["total_files_count"] = strconv.FormatInt(progress.TotalFilesCount, 10)

			job.Data["start_time"] = strconv.FormatInt(progress.LastEntityTime, 10)
			job.Data["start_post_id"] = progress.LastPostID
			job.Data["start_channel_id"] = progress.LastChannelID
			job.Data["start_user_id"] = progress.LastUserID
			job.Data["start_file_id"] = progress.LastFileID
			job.Data["original_start_time"] = strconv.FormatInt(progress.StartAtTime, 10)
			job.Data["end_time"] = strconv.FormatInt(progress.EndAtTime, 10)

			progressSaveStart := time.Now()
			err = worker.jobServer.SetJobProgress(job, progress.CurrentProgress())
			worker.obs.observePhase(entityAll, phaseProgressSave, time.Since(progressSaveStart))
			if err != nil {
				logger.Error("Worker: Failed to set progress for job", mlog.Err(err))
				if err2 := worker.jobServer.SetJobError(job, err); err2 != nil {
					logger.Error("Worker: Failed to set error for job", mlog.Err(err2), mlog.NamedErr("set_error", err))
				}
				return
			}

			if progress.IsDone(job) {
				doClose()
				if numFailed > 0 {
					logger.Error("Worker: Indexing job finished with bulk write failures; some documents were not indexed",
						mlog.Int("num_failed", numFailed),
						mlog.Int("done_posts_count", progress.DonePostsCount),
						mlog.Int("done_channels_count", progress.DoneChannelsCount),
						mlog.Int("done_users_count", progress.DoneUsersCount),
						mlog.Int("done_files_count", progress.DoneFilesCount),
						mlog.String("duration", time.Since(jobStart).String()),
					)
					appErr := model.NewAppError("IndexerWorker", "ent.elasticsearch.indexer.do_job.bulk_failures.error",
						map[string]any{"NumFailed": numFailed}, "", http.StatusInternalServerError)
					if err2 := worker.jobServer.SetJobError(job, appErr); err2 != nil {
						logger.Error("Worker: Failed to set job error", mlog.Err(err2), mlog.NamedErr("set_error", appErr))
					}
					return
				}
				if err := worker.jobServer.SetJobSuccess(job); err != nil {
					logger.Error("Worker: Failed to set success for job", mlog.Err(err))
					if err2 := worker.jobServer.SetJobError(job, err); err2 != nil {
						logger.Error("Worker: Failed to set error for job", mlog.Err(err2), mlog.NamedErr("set_error", err))
					}
					return
				}
				jobOutcome = jobOutcomeSuccess
				logger.Info("Worker: Indexing job finished successfully", mlog.String("duration", time.Since(jobStart).String()), mlog.Int("num_skipped_deletes", worker.skippedDeletes))
				return
			}
		}
	}
}

func (worker *IndexerWorker) IndexBatch(logger mlog.LoggerIFace, progress IndexingProgress, job *model.Job) (IndexingProgress, *model.AppError) {
	// an entity's batch is processed if it wasn't specified to be skipped, or if its completed indexing.

	var (
		entity string
		index  func() (IndexingProgress, *model.AppError)
	)
	switch {
	case job.Data["index_posts"] != "false" && !progress.DonePosts:
		worker.logger.Debug("Worker: indexing post batch...")
		entity, index = entityPosts, func() (IndexingProgress, *model.AppError) {
			return worker.IndexPostsBatch(logger, progress)
		}
	case job.Data["index_channels"] != "false" && !progress.DoneChannels:
		worker.logger.Debug("Worker: indexing channels batch...")
		entity, index = entityChannels, func() (IndexingProgress, *model.AppError) {
			return IndexChannelsBatch(logger, worker.jobServer.Config(), worker.jobServer.Store, worker.addItemToBulkProcessor, worker.obs, progress)
		}
	case job.Data["index_users"] != "false" && !progress.DoneUsers:
		worker.logger.Debug("Worker: indexing users batch...")
		entity, index = entityUsers, func() (IndexingProgress, *model.AppError) {
			return worker.IndexUsersBatch(logger, progress)
		}
	case job.Data["index_files"] != "false" && !progress.DoneFiles:
		worker.logger.Debug("Worker: indexing files batch...")
		entity, index = entityFiles, func() (IndexingProgress, *model.AppError) {
			return worker.IndexFilesBatch(logger, progress)
		}
	default:
		return progress, model.NewAppError("IndexerWorker", "ent.elasticsearch.indexer.index_batch.nothing_left_to_index.error", nil, "", http.StatusInternalServerError)
	}

	worker.obs.switchEntity(entity)
	worker.obs.startBatch()
	start := time.Now()
	newProgress, appErr := index()
	if appErr != nil {
		worker.obs.failBatch(entity, time.Since(start))
		return newProgress, appErr
	}

	worker.obs.finishBatch(logger, entity, time.Since(start), doneCount(entity, newProgress)-doneCount(entity, progress), cursorID(entity, newProgress))
	return newProgress, nil
}

func doneCount(entity string, progress IndexingProgress) int64 {
	switch entity {
	case entityPosts:
		return progress.DonePostsCount
	case entityChannels:
		return progress.DoneChannelsCount
	case entityUsers:
		return progress.DoneUsersCount
	default:
		return progress.DoneFilesCount
	}
}

// cursorID returns the position of the keyset pagination of the entity, to
// locate slow or failing batches.
func cursorID(entity string, progress IndexingProgress) string {
	var id string
	switch entity {
	case entityPosts:
		id = progress.LastPostID
	case entityChannels:
		id = progress.LastChannelID
	case entityUsers:
		id = progress.LastUserID
	default:
		id = progress.LastFileID
	}
	return strconv.FormatInt(progress.LastEntityTime, 10) + "/" + id
}

func (worker *IndexerWorker) IndexPostsBatch(logger mlog.LoggerIFace, progress IndexingProgress) (IndexingProgress, *model.AppError) {
	var posts []*model.PostForIndexing

	fetchStart := time.Now()
	tries := 0
	for posts == nil {
		var err error
		posts, err = worker.jobServer.Store.Post().GetPostsBatchForIndexing(progress.LastEntityTime, progress.LastPostID, *worker.jobServer.Config().ElasticsearchSettings.BatchSize)
		if err != nil {
			if tries >= 10 {
				worker.obs.fetched(time.Since(fetchStart))
				return progress, model.NewAppError("IndexPostsBatch", "ent.elasticsearch.post.get_posts_batch_for_indexing.error", nil, "", http.StatusInternalServerError).Wrap(err)
			}
			worker.obs.dbRetry(entityPosts)
			logger.Warn("Failed to get posts batch for indexing. Retrying.", mlog.Err(err), mlog.Int("attempt", tries+1), mlog.Int("batch_size", *worker.jobServer.Config().ElasticsearchSettings.BatchSize), mlog.String("cursor", cursorID(entityPosts, progress)), mlog.String("elapsed", time.Since(fetchStart).String()))

			// Wait a bit before trying again.
			time.Sleep(15 * time.Second)
		}

		tries++
	}
	worker.obs.fetched(time.Since(fetchStart))

	// Handle zero messages.
	if len(posts) == 0 {
		progress.DonePosts = true
		progress.LastEntityTime = progress.StartAtTime
		return progress, nil
	}

	lastPost, err := worker.BulkIndexPosts(posts, progress)
	if err != nil {
		return progress, err
	}

	// Our exit condition is when the last post's createAt reaches the initial endAtTime
	// set during job creation.
	if progress.EndAtTime <= lastPost.CreateAt {
		progress.DonePosts = true
		// We reset the last entity time to the beginning to begin
		// indexing of the next set of entities (users, channels etc.)
		progress.LastEntityTime = progress.StartAtTime
	} else {
		progress.LastEntityTime = lastPost.CreateAt
	}

	progress.LastPostID = lastPost.Id
	progress.DonePostsCount += int64(len(posts))

	return progress, nil
}

// indexWasEmpty reports whether indexName had no documents when the current job
// first touched it, which is the case when rebuilding from scratch (e.g. after
// a purge). It must be called before adding any operation for indexName: any
// document added afterwards comes from this job or from live indexing, which
// sends its own deletes, so the job's deletes for that index can be skipped.
func (worker *IndexerWorker) indexWasEmpty(indexName string) bool {
	if empty, ok := worker.emptyIndexes[indexName]; ok {
		return empty
	}

	empty, err := worker.isIndexEmpty(indexName)
	if err != nil {
		worker.logger.Warn("Failed to check whether index is empty, delete operations will be sent to it", mlog.String("index_name", indexName), mlog.Err(err))
		empty = false
	}
	if empty {
		worker.logger.Debug("Index is empty, skipping delete operations for it", mlog.String("index_name", indexName))
	}

	worker.emptyIndexes[indexName] = empty
	return empty
}

func (worker *IndexerWorker) BulkIndexPosts(posts []*model.PostForIndexing, progress IndexingProgress) (*model.Post, *model.AppError) {
	for _, post := range posts {
		indexName := BuildPostIndexName(*worker.jobServer.Config().ElasticsearchSettings.AggregatePostsAfterDays,
			*worker.jobServer.Config().ElasticsearchSettings.IndexPrefix+IndexBasePosts,
			*worker.jobServer.Config().ElasticsearchSettings.IndexPrefix+IndexBasePosts_MONTH, progress.Now, post.CreateAt)

		if post.Type == model.PostTypeBurnOnRead {
			worker.obs.skippedDoc()
			continue
		}

		indexWasEmpty := worker.indexWasEmpty(indexName)

		if post.DeleteAt == 0 {
			searchPost := ESPostFromPostForIndexing(post, worker.jobServer.Config().FeatureFlags.MmBlocksEnabled)

			data, err := json.Marshal(searchPost)
			if err != nil {
				worker.obs.marshalError()
				worker.logger.Warn("Failed to marshal JSON, skipping this post.", mlog.String("post_id", post.Id), mlog.Err(err))
				continue
			}

			err = worker.addItemToBulkProcessor(indexName, indexOp, searchPost.Id, bytes.NewReader(data))
			if err != nil {
				worker.logger.Warn("Failed to add item to bulk processor", mlog.String("index_name", indexName), mlog.String("doc_id", searchPost.Id), mlog.String("action", indexOp), mlog.Err(err))
			}
		} else if indexWasEmpty {
			worker.skippedDeletes++
			worker.obs.skippedDoc()
		} else {
			err := worker.addItemToBulkProcessor(indexName, deleteOp, post.Id, nil)
			if err != nil {
				worker.logger.Warn("Failed to add item to bulk processor", mlog.String("index_name", indexName), mlog.String("doc_id", post.Id), mlog.String("action", deleteOp), mlog.Err(err))
			}
		}
	}

	return &posts[len(posts)-1].Post, nil
}

func (worker *IndexerWorker) IndexFilesBatch(logger mlog.LoggerIFace, progress IndexingProgress) (IndexingProgress, *model.AppError) {
	var files []*model.FileForIndexing

	fetchStart := time.Now()
	tries := 0
	for files == nil {
		var err error
		files, err = worker.jobServer.Store.FileInfo().GetFilesBatchForIndexing(progress.LastEntityTime, progress.LastFileID, true, *worker.jobServer.Config().ElasticsearchSettings.BatchSize)
		if err != nil {
			if tries >= 10 {
				worker.obs.fetched(time.Since(fetchStart))
				return progress, model.NewAppError("IndexFilesBatch", "ent.elasticsearch.post.get_files_batch_for_indexing.error", nil, "", http.StatusInternalServerError).Wrap(err)
			}
			worker.obs.dbRetry(entityFiles)
			logger.Warn("Failed to get files batch for indexing. Retrying.", mlog.Err(err), mlog.Int("attempt", tries+1), mlog.Int("batch_size", *worker.jobServer.Config().ElasticsearchSettings.BatchSize), mlog.String("cursor", cursorID(entityFiles, progress)), mlog.String("elapsed", time.Since(fetchStart).String()))

			// Wait a bit before trying again.
			time.Sleep(15 * time.Second)
		}

		tries++
	}
	worker.obs.fetched(time.Since(fetchStart))

	if len(files) == 0 {
		progress.DoneFiles = true
		progress.LastEntityTime = progress.StartAtTime
		return progress, nil
	}

	lastFile, err := worker.BulkIndexFiles(files, progress)
	if err != nil {
		return progress, err
	}

	// Our exit condition is when the last file's createAt reaches the initial endAtTime
	// set during job creation.
	if progress.EndAtTime <= lastFile.CreateAt {
		progress.DoneFiles = true
		// We reset the last entity time to the beginning to begin
		// indexing of the next set of entities (users, channels etc.)
		progress.LastEntityTime = progress.StartAtTime
	} else {
		progress.LastEntityTime = lastFile.CreateAt
	}

	progress.LastFileID = lastFile.Id
	progress.DoneFilesCount += int64(len(files))

	return progress, nil
}

func (worker *IndexerWorker) BulkIndexFiles(files []*model.FileForIndexing, progress IndexingProgress) (*model.FileInfo, *model.AppError) {
	for _, file := range files {
		indexName := *worker.jobServer.Config().ElasticsearchSettings.IndexPrefix + IndexBaseFiles
		indexWasEmpty := worker.indexWasEmpty(indexName)

		if file.ShouldIndex() {
			searchFile := ESFileFromFileForIndexing(file)

			data, err := json.Marshal(searchFile)
			if err != nil {
				worker.obs.marshalError()
				worker.logger.Warn("Failed to marshal JSON", mlog.String("file_id", file.Id), mlog.Err(err))
				continue
			}

			err = worker.addItemToBulkProcessor(indexName, indexOp, searchFile.Id, bytes.NewReader(data))
			if err != nil {
				worker.logger.Warn("Failed to add item to bulk processor", mlog.String("index_name", indexName), mlog.String("doc_id", searchFile.Id), mlog.String("action", indexOp), mlog.Err(err))
			}
		} else if indexWasEmpty {
			worker.skippedDeletes++
			worker.obs.skippedDoc()
		} else {
			err := worker.addItemToBulkProcessor(indexName, deleteOp, file.Id, nil)
			if err != nil {
				worker.logger.Warn("Failed to add item to bulk processor", mlog.String("index_name", indexName), mlog.String("doc_id", file.Id), mlog.String("action", deleteOp), mlog.Err(err))
			}
		}
	}

	return &files[len(files)-1].FileInfo, nil
}

func IndexChannelsBatch(logger mlog.LoggerIFace, config *model.Config, store store.Store, addItemToBulkProcessorFn func(indexName string, indexOp string, docID string, body io.ReadSeeker) error, obs *indexingObserver, progress IndexingProgress) (IndexingProgress, *model.AppError) {
	var channels []*model.Channel

	fetchStart := time.Now()
	tries := 0
	for channels == nil {
		var err error
		channels, err = store.Channel().GetChannelsBatchForIndexing(progress.LastEntityTime, progress.LastChannelID, *config.ElasticsearchSettings.BatchSize)
		if err != nil {
			if tries >= 10 {
				obs.fetched(time.Since(fetchStart))
				return progress, model.NewAppError("IndexerWorker.IndexChannelsBatch", "ent.elasticsearch.index_channels_batch.error", nil, "", http.StatusInternalServerError).Wrap(err)
			}

			obs.dbRetry(entityChannels)
			logger.Warn("Failed to get channels batch for indexing. Retrying.", mlog.Err(err), mlog.Int("attempt", tries+1), mlog.Int("batch_size", *config.ElasticsearchSettings.BatchSize), mlog.String("cursor", cursorID(entityChannels, progress)), mlog.String("elapsed", time.Since(fetchStart).String()))

			// Wait a bit before trying again.
			time.Sleep(15 * time.Second)
		}
		tries++
	}
	obs.fetched(time.Since(fetchStart))

	if len(channels) == 0 {
		progress.DoneChannels = true
		progress.LastEntityTime = progress.StartAtTime
		return progress, nil
	}

	lastChannel, err := BulkIndexChannels(config, store, logger, addItemToBulkProcessorFn, channels, progress)
	if err != nil {
		return progress, err
	}

	// Our exit condition is when the last channel's createAt reaches the initial endAtTime
	// set during job creation.
	if progress.EndAtTime <= lastChannel.CreateAt {
		progress.DoneChannels = true
		// We reset the last entity time to the beginning to begin
		// indexing of the next set of entities (users etc.)
		progress.LastEntityTime = progress.StartAtTime
	} else {
		progress.LastEntityTime = lastChannel.CreateAt
	}

	progress.LastChannelID = lastChannel.Id
	progress.DoneChannelsCount += int64(len(channels))

	return progress, nil
}

func BulkIndexChannels(config *model.Config,
	store store.Store,
	logger mlog.LoggerIFace,
	addItemToBulkProcessorFn func(indexName string, indexOp string, docID string, body io.ReadSeeker) error,
	channels []*model.Channel,
	_ IndexingProgress) (*model.Channel, *model.AppError) {
	var privateChannelIDs, teamIDs []string
	seenTeamIDs := make(map[string]bool)
	for _, channel := range channels {
		if channel.Type == model.ChannelTypePrivate {
			privateChannelIDs = append(privateChannelIDs, channel.Id)
		}
		if channel.TeamId != "" && !seenTeamIDs[channel.TeamId] {
			seenTeamIDs[channel.TeamId] = true
			teamIDs = append(teamIDs, channel.TeamId)
		}
	}

	userIDsByChannel, err := store.Channel().GetAllChannelMemberIdsByChannelIds(privateChannelIDs)
	if err != nil {
		return nil, model.NewAppError("IndexerWorker.BulkIndexChannels", "ent.elasticsearch.getAllChannelMembers.error", nil, "", http.StatusInternalServerError).Wrap(err)
	}

	teamMemberIDsByTeam, err := store.Channel().GetTeamMembersForTeams(request.EmptyContext(logger), teamIDs)
	if err != nil {
		return nil, model.NewAppError("IndexerWorker.BulkIndexChannels", "ent.elasticsearch.getAllTeamMembers.error", nil, "", http.StatusInternalServerError).Wrap(err)
	}

	for _, channel := range channels {
		indexName := *config.ElasticsearchSettings.IndexPrefix + IndexBaseChannels

		var userIDs []string
		if channel.Type == model.ChannelTypePrivate {
			userIDs = userIDsByChannel[channel.Id]
			if userIDs == nil {
				userIDs = []string{}
			}
		}

		teamMemberIDs := teamMemberIDsByTeam[channel.TeamId]
		if teamMemberIDs == nil {
			teamMemberIDs = []string{}
		}

		searchChannel := ESChannelFromChannel(channel, userIDs, teamMemberIDs)

		data, err := json.Marshal(searchChannel)
		if err != nil {
			logger.Warn("Failed to marshal JSON", mlog.String("channel_id", channel.Id), mlog.Err(err))
			continue
		}

		err = addItemToBulkProcessorFn(indexName, indexOp, searchChannel.Id, bytes.NewReader(data))
		if err != nil {
			logger.Warn("Failed to add item to bulk processor", mlog.String("index_name", indexName), mlog.String("doc_id", searchChannel.Id), mlog.String("action", indexOp), mlog.Err(err))
		}
	}

	return channels[len(channels)-1], nil
}

func (worker *IndexerWorker) IndexUsersBatch(logger mlog.LoggerIFace, progress IndexingProgress) (IndexingProgress, *model.AppError) {
	var users []*model.UserForIndexing

	fetchStart := time.Now()
	tries := 0
	for users == nil {
		if usersBatch, err := worker.jobServer.Store.User().GetUsersBatchForIndexing(progress.LastEntityTime, progress.LastUserID, *worker.jobServer.Config().ElasticsearchSettings.BatchSize); err != nil {
			if tries >= 10 {
				worker.obs.fetched(time.Since(fetchStart))
				return progress, model.NewAppError("IndexerWorker.IndexUsersBatch", "app.user.get_users_batch_for_indexing.get_users.app_error", nil, "", http.StatusInternalServerError).Wrap(err)
			}
			worker.obs.dbRetry(entityUsers)
			logger.Warn("Failed to get users batch for indexing. Retrying.", mlog.Err(err), mlog.Int("attempt", tries+1), mlog.Int("batch_size", *worker.jobServer.Config().ElasticsearchSettings.BatchSize), mlog.String("cursor", cursorID(entityUsers, progress)), mlog.String("elapsed", time.Since(fetchStart).String()))

			// Wait a bit before trying again.
			time.Sleep(15 * time.Second)
		} else {
			users = usersBatch
		}

		tries++
	}
	worker.obs.fetched(time.Since(fetchStart))

	if len(users) == 0 {
		progress.DoneUsers = true
		progress.LastEntityTime = progress.StartAtTime
		return progress, nil
	}

	lastUser, err := worker.BulkIndexUsers(users, progress)
	if err != nil {
		return progress, err
	}

	// Our exit condition is when the last user's createAt reaches the initial endAtTime
	// set during job creation.
	if progress.EndAtTime <= lastUser.CreateAt {
		progress.DoneUsers = true
		// We reset the last entity time to the beginning to begin
		// indexing of the next set of entities in case they get added in the future.
		progress.LastEntityTime = progress.StartAtTime
	} else {
		progress.LastEntityTime = lastUser.CreateAt
	}
	progress.LastUserID = lastUser.Id
	progress.DoneUsersCount += int64(len(users))

	return progress, nil
}

func (worker *IndexerWorker) BulkIndexUsers(users []*model.UserForIndexing, progress IndexingProgress) (*model.UserForIndexing, *model.AppError) {
	for _, user := range users {
		indexName := *worker.jobServer.Config().ElasticsearchSettings.IndexPrefix + IndexBaseUsers

		searchUser := ESUserFromUserForIndexing(user)

		data, err := json.Marshal(searchUser)
		if err != nil {
			worker.obs.marshalError()
			worker.logger.Warn("Failed to marshal JSON", mlog.String("user_id", user.Id), mlog.Err(err))
			continue
		}

		err = worker.addItemToBulkProcessor(indexName, indexOp, searchUser.Id, bytes.NewReader(data))
		if err != nil {
			worker.logger.Warn("Failed to add item to bulk processor", mlog.String("index_name", indexName), mlog.String("doc_id", searchUser.Id), mlog.String("action", indexOp), mlog.Err(err))
		}
	}

	return users[len(users)-1], nil
}

func initProgress(logger mlog.LoggerIFace, jobServer *jobs.JobServer, job *model.Job, backend string) (IndexingProgress, error) {
	progress := IndexingProgress{
		Now:          time.Now(),
		DonePosts:    false,
		DoneChannels: false,
		DoneUsers:    false,
		DoneFiles:    false,
		StartAtTime:  0,
		EndAtTime:    model.GetMillis(),
	}

	progress, err := parseStartTime(logger, jobServer, progress, job, backend)
	if err != nil {
		return progress, err
	}

	progress, err = parseEndTime(logger, jobServer, progress, job, backend)
	if err != nil {
		return progress, err
	}

	progress = parseDoneCount(logger, progress, job)
	progress = setStartEntityIDs(progress, job)
	progress = setEntityCount(logger, jobServer, progress, job)

	return progress, nil
}

func parseStartTime(logger mlog.LoggerIFace, jobServer *jobs.JobServer, progress IndexingProgress, job *model.Job, backend string) (IndexingProgress, error) {
	// Extract the start time, if it is set.
	if startString, ok := job.Data["start_time"]; ok {
		startInt, err := strconv.ParseInt(startString, 10, 64)
		if err != nil {
			logger.Error("Worker: Failed to parse start_time for job", mlog.String("start_time", startString), mlog.Err(err))
			appError := model.NewAppError("IndexerWorker", "ent.elasticsearch.indexer.do_job.parse_start_time.error", map[string]any{"Backend": backend}, "", http.StatusInternalServerError).Wrap(err)
			if err := jobServer.SetJobError(job, appError); err != nil {
				logger.Error("Worker: Failed to set job error", mlog.Err(err), mlog.NamedErr("set_error", appError))
			}
			return progress, err
		}
		progress.StartAtTime = startInt
	} else {
		// Set start time to oldest entity (user, channel or post) in the database.
		oldestEntityTime, err := jobServer.Store.Post().GetOldestEntityCreationTime()
		if err != nil {
			logger.Error("Worker: Failed to fetch oldest post for job.", mlog.String("start_time", startString), mlog.Err(err))
			appError := model.NewAppError("IndexerWorker", "ent.elasticsearch.indexer.do_job.get_oldest_entity.error", nil, "", http.StatusInternalServerError).Wrap(err)
			if err := jobServer.SetJobError(job, appError); err != nil {
				logger.Error("Worker: Failed to set job error", mlog.Err(err), mlog.NamedErr("set_error", appError))
			}
			return progress, err
		}
		progress.StartAtTime = oldestEntityTime
	}

	progress.LastEntityTime = progress.StartAtTime
	return progress, nil
}

func parseEndTime(logger mlog.LoggerIFace, jobServer *jobs.JobServer, progress IndexingProgress, job *model.Job, backend string) (IndexingProgress, error) {
	if endString, ok := job.Data["end_time"]; ok {
		endInt, err := strconv.ParseInt(endString, 10, 64)
		if err != nil {
			logger.Error("Worker: Failed to parse end_time for job", mlog.String("end_time", endString), mlog.Err(err))
			appError := model.NewAppError("IndexerWorker", "ent.elasticsearch.indexer.do_job.parse_end_time.error", map[string]any{"Backend": backend}, "", http.StatusInternalServerError).Wrap(err)
			if err := jobServer.SetJobError(job, appError); err != nil {
				logger.Error("Worker: Failed to set job errorv", mlog.Err(err), mlog.NamedErr("set_error", appError))
			}
			return progress, err
		}
		progress.EndAtTime = endInt
	}

	return progress, nil
}

func parseDoneCount(logger mlog.LoggerIFace, progress IndexingProgress, job *model.Job) IndexingProgress {
	if count, ok := job.Data["done_posts_count"]; ok {
		countInt, err := strconv.ParseInt(count, 10, 64)
		if err != nil {
			logger.Error("Worker: Failed to parse done_posts_count for job", mlog.String("done_posts_count", count), mlog.Err(err))
		}
		progress.DonePostsCount = countInt
	}

	if count, ok := job.Data["done_channels_count"]; ok {
		countInt, err := strconv.ParseInt(count, 10, 64)
		if err != nil {
			logger.Error("Worker: Failed to parse done_channels_count for job", mlog.String("done_channels_count", count), mlog.Err(err))
		}
		progress.DoneChannelsCount = countInt
	}

	if count, ok := job.Data["done_users_count"]; ok {
		countInt, err := strconv.ParseInt(count, 10, 64)
		if err != nil {
			logger.Error("Worker: Failed to parse done_users_count for job", mlog.String("done_users_count", count), mlog.Err(err))
		}
		progress.DoneUsersCount = countInt
	}

	if count, ok := job.Data["done_files_count"]; ok {
		countInt, err := strconv.ParseInt(count, 10, 64)
		if err != nil {
			logger.Error("Worker: Failed to parse done_files_count for job", mlog.String("done_files_count", count), mlog.Err(err))
		}
		progress.DoneFilesCount = countInt
	}

	return progress
}

func setStartEntityIDs(progress IndexingProgress, job *model.Job) IndexingProgress {
	if id, ok := job.Data["start_post_id"]; ok {
		progress.LastPostID = id
	}
	if id, ok := job.Data["start_channel_id"]; ok {
		progress.LastChannelID = id
	}
	if id, ok := job.Data["start_user_id"]; ok {
		progress.LastUserID = id
	}
	if id, ok := job.Data["start_file_id"]; ok {
		progress.LastFileID = id
	}

	return progress
}

// entityCountFallback returns the best available fallback for a total entity count when the
// analytics query fails. It prefers a previously stored value from job.Data, then the hardcoded
// estimate, and finally ensures the result is never less than what has already been processed.
func entityCountFallback(job *model.Job, dataKey string, estimate, doneCount int64) int64 {
	fallback := estimate
	if stored, ok := job.Data[dataKey]; ok {
		if v, err := strconv.ParseInt(stored, 10, 64); err == nil && v > 0 {
			fallback = v
		}
	}
	if doneCount > fallback {
		fallback = doneCount
	}
	return fallback
}

func setEntityCount(logger mlog.LoggerIFace, jobServer *jobs.JobServer, progress IndexingProgress, job *model.Job) IndexingProgress {
	if job.Data["index_posts"] == "true" {
		// The post count only drives the progress %, so an estimate from the table statistics is enough. If there is
		// none, carry on with a fallback value; the only issue is that the progress % reporting will be inaccurate.
		if count, known, err := jobServer.Store.Post().AnalyticsPostCountEstimate(); err != nil || !known {
			fallback := entityCountFallback(job, "total_posts_count", estimatedPostCount, progress.DonePostsCount)
			if err != nil {
				logger.Warn("Worker: Failed to fetch total post count for job. A fallback value will be used for progress reporting.", mlog.Int("fallback_post_count", fallback), mlog.Err(err))
			} else {
				logger.Info("Worker: No post count estimate is available yet. A fallback value will be used for progress reporting.", mlog.Int("fallback_post_count", fallback))
			}
			progress.TotalPostsCount = fallback
		} else {
			progress.TotalPostsCount = count
			job.Data["total_posts_count"] = strconv.FormatInt(count, 10)
		}
	}

	if job.Data["index_channels"] == "true" {
		// Same possible fail as above can happen when counting channels
		if count, err := jobServer.Store.Channel().AnalyticsTypeCount("", ""); err != nil {
			fallback := entityCountFallback(job, "total_channels_count", estimatedChannelCount, progress.DoneChannelsCount)
			logger.Warn("Worker: Failed to fetch total channel count for job. A fallback value will be used for progress reporting.", mlog.Int("fallback_channel_count", fallback), mlog.Err(err))
			progress.TotalChannelsCount = fallback
		} else {
			progress.TotalChannelsCount = count
			job.Data["total_channels_count"] = strconv.FormatInt(count, 10)
		}
	}

	if job.Data["index_users"] == "true" {
		// Same possible fail as above can happen when counting users
		if count, err := jobServer.Store.User().Count(model.UserCountOptions{
			IncludeBotAccounts: true, // This actually doesn't join with the bots table
			// since ExcludeRegularUsers is set to false
		}); err != nil {
			fallback := entityCountFallback(job, "total_users_count", estimatedUserCount, progress.DoneUsersCount)
			logger.Warn("Worker: Failed to fetch total user count for job. A fallback value will be used for progress reporting.", mlog.Int("fallback_user_count", fallback), mlog.Err(err))
			progress.TotalUsersCount = fallback
		} else {
			progress.TotalUsersCount = count
			job.Data["total_users_count"] = strconv.FormatInt(count, 10)
		}
	}

	if job.Data["index_files"] == "true" {
		// Same possible fail as above can happen when counting files
		if count, err := jobServer.Store.FileInfo().CountAll(); err != nil {
			fallback := entityCountFallback(job, "total_files_count", estimatedFilesCount, progress.DoneFilesCount)
			logger.Warn("Worker: Failed to fetch total files count for job. A fallback value will be used for progress reporting.", mlog.Int("fallback_files_count", fallback), mlog.Err(err))
			progress.TotalFilesCount = fallback
		} else {
			progress.TotalFilesCount = count
			job.Data["total_files_count"] = strconv.FormatInt(count, 10)
		}
	}

	return progress
}
