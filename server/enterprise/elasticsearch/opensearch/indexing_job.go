// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.enterprise for license information.

package opensearch

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"sync/atomic"
	"time"

	"github.com/mattermost/mattermost/server/v8/enterprise/elasticsearch/common"

	"github.com/opensearch-project/opensearch-go/v4/opensearchapi"
	"github.com/opensearch-project/opensearch-go/v4/opensearchutil"

	"github.com/mattermost/mattermost/server/public/model"
	"github.com/mattermost/mattermost/server/public/shared/mlog"
	"github.com/mattermost/mattermost/server/v8/channels/app"
	"github.com/mattermost/mattermost/server/v8/einterfaces"
	"github.com/mattermost/mattermost/server/v8/platform/shared/filestore"
)

// createIndexerClient bounds each request attempt, since the bulk indexer
// flushes with an uncancellable context and a stalled connection would
// otherwise block its worker forever.
func createIndexerClient(logger mlog.LoggerIFace, cfg *model.Config, fileBackend filestore.FileBackend) (*opensearchapi.Client, *model.AppError) {
	osCfg, appErr := createClientConfig(logger, cfg, fileBackend, true)
	if appErr != nil {
		return nil, appErr
	}
	osCfg.Client.RequestTimeout = time.Duration(*cfg.ElasticsearchSettings.RequestTimeoutSeconds) * time.Second

	client, err := opensearchapi.NewClient(*osCfg)
	if err != nil {
		return nil, model.NewAppError("Opensearch.createIndexerClient", "ent.elasticsearch.create_client.connect_failed", map[string]any{"Backend": model.ElasticsearchSettingsOSBackend}, "", http.StatusInternalServerError).Wrap(err)
	}

	return client, nil
}

type OpensearchIndexerInterfaceImpl struct {
	Server        *app.Server
	bulkProcessor opensearchutil.BulkIndexer
}

func (esi *OpensearchIndexerInterfaceImpl) MakeWorker() model.Worker {
	const workerName = "EnterpriseOpensearchIndexer"

	// Initializing logger
	logger := esi.Server.Jobs.Logger().With(mlog.String("worker_name", workerName))

	// Creating the client
	metricsFn := func() einterfaces.MetricsInterface { return esi.Server.Platform().Metrics() }

	client, appErr := createIndexerClient(logger, esi.Server.Jobs.Config(), esi.Server.Platform().FileBackend())
	if appErr != nil {
		logger.Error("Worker: Failed to Create Client", mlog.Err(appErr))
		return nil
	}

	var realFailed atomic.Int64
	failures := common.NewBulkFailureTracker(model.ElasticsearchSettingsOSBackend, logger, metricsFn)

	return common.NewIndexerWorker(workerName, model.ElasticsearchSettingsOSBackend,
		esi.Server.Jobs,
		logger,
		esi.Server.Platform().FileBackend(),
		esi.Server.License,
		metricsFn,
		func() error {
			failures.Reset()

			// Creating the bulk indexer from the client.
			biCfg := opensearchutil.BulkIndexerConfig{
				Client: client,
				OnError: func(_ context.Context, err error) {
					logger.Error("Error from opensearch bulk indexer", mlog.String("error_class", failures.Error(err)), mlog.Err(err))
				},
				OnFlushStart: failures.FlushStart,
				OnFlushEnd:   failures.FlushEnd,
				Timeout:      time.Duration(*esi.Server.Jobs.Config().ElasticsearchSettings.RequestTimeoutSeconds) * time.Second,
				NumWorkers:   common.NumIndexWorkers(),
			}
			if *esi.Server.Jobs.Config().ElasticsearchSettings.Trace == "all" {
				biCfg.DebugLogger = common.NewBulkIndexerLogger(logger, workerName)
			}
			var err error
			esi.bulkProcessor, err = opensearchutil.NewBulkIndexer(biCfg)
			return err
		},
		// Function to add an item in the bulk processor
		func(indexName, indexOp, docID string, body io.ReadSeeker) error {
			return esi.bulkProcessor.Add(context.Background(), opensearchutil.BulkIndexerItem{
				Index:      indexName,
				Action:     indexOp,
				DocumentID: docID,
				Body:       body,
				OnSuccess: func(_ context.Context, _ opensearchutil.BulkIndexerItem, _ opensearchapi.BulkRespItem) {
					failures.Success()
				},
				OnFailure: func(_ context.Context, item opensearchutil.BulkIndexerItem, resp opensearchapi.BulkRespItem, err error) {
					if item.Action == "delete" && resp.Status == http.StatusNotFound {
						failures.Gone()
						return
					}
					realFailed.Add(1)
					var errType, errReason string
					if resp.Error != nil {
						errType, errReason = resp.Error.Type, resp.Error.Reason
					}
					failures.Failure(item.Index, item.DocumentID, item.Action, resp.Status, errType, errReason, err)
				},
			})
		},
		// Closing the bulk processor and returning the number of failed items.
		func() (int64, error) {
			err := esi.bulkProcessor.Close(context.Background())
			stats := esi.bulkProcessor.Stats()
			fields := []mlog.Field{
				mlog.Uint("num_indexed", stats.NumIndexed),
				mlog.Int("num_failed", realFailed.Load()),
				mlog.Uint("stats_num_failed", stats.NumFailed),
				mlog.Uint("num_added", stats.NumAdded),
				mlog.Uint("num_flushed", stats.NumFlushed),
				mlog.Uint("num_requests", stats.NumRequests),
			}
			fields = append(fields, failures.Close()...)
			if err != nil {
				logger.Warn("Bulk indexer closed with error", append(fields, mlog.Err(err))...)
			} else {
				logger.Info("Bulk indexer closed", fields...)
			}
			return realFailed.Load(), err
		},
		func(indexName string) (bool, error) {
			ctx, cancel := context.WithTimeout(context.Background(), time.Duration(*esi.Server.Jobs.Config().ElasticsearchSettings.RequestTimeoutSeconds)*time.Second)
			defer cancel()
			// Count only sees refreshed documents.
			refreshResp, err := client.Indices.Refresh(ctx, &opensearchapi.IndicesRefreshReq{Index: []string{indexName}})
			if isIndexNotFound(err) {
				return true, nil
			}
			if err != nil {
				return false, err
			}
			var refreshShards opensearchapi.ResponseShards
			if err = json.Unmarshal(refreshResp.Shards, &refreshShards); err != nil {
				return false, err
			}
			if refreshShards.Failed > 0 {
				return false, fmt.Errorf("incomplete refresh of index %s: %d shards failed", indexName, refreshShards.Failed)
			}
			resp, err := client.Indices.Count(ctx, &opensearchapi.IndicesCountReq{Indices: []string{indexName}})
			if err != nil {
				return false, err
			}
			if resp.Shards.Failed > 0 {
				return false, fmt.Errorf("incomplete count for index %s: %d shards failed", indexName, resp.Shards.Failed)
			}
			return resp.Count == 0, nil
		})
}
