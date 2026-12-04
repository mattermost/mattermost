// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.enterprise for license information.

package opensearch

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"time"

	"github.com/mattermost/mattermost/server/v8/enterprise/elasticsearch/common"

	"github.com/opensearch-project/opensearch-go/v4"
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
func createIndexerClient(logger mlog.LoggerIFace, cfg *model.Config, fileBackend filestore.FileBackend, timeout time.Duration) (*opensearchapi.Client, *model.AppError) {
	osCfg, appErr := createClientConfig(logger, cfg, fileBackend, true)
	if appErr != nil {
		return nil, appErr
	}
	osCfg.Client.RequestTimeout = timeout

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

	client, appErr := createIndexerClient(logger, esi.Server.Jobs.Config(), esi.Server.Platform().FileBackend(),
		common.BulkRequestTimeout(*esi.Server.Jobs.Config().ElasticsearchSettings.RequestTimeoutSeconds))
	if appErr != nil {
		logger.Error("Worker: Failed to Create Client", mlog.Err(appErr))
		return nil
	}

	// Set per job, so the counts start from zero.
	var retrier *common.BulkRetrier
	failures := common.NewBulkFailureTracker(model.ElasticsearchSettingsOSBackend, logger, metricsFn)

	return common.NewIndexerWorker(workerName, model.ElasticsearchSettingsOSBackend,
		esi.Server.Jobs,
		logger,
		esi.Server.Platform().FileBackend(),
		esi.Server.License,
		metricsFn,
		func(retryCtx context.Context) error {
			failures.Reset()
			retrier = common.NewBulkRetrier(retryCtx, &bulkBackend{client: client}, logger)

			// Creating the bulk indexer from the client.
			biCfg := opensearchutil.BulkIndexerConfig{
				Client: client,
				OnError: func(_ context.Context, err error) {
					logger.Error("Error from opensearch bulk indexer", mlog.String("error_class", failures.Error(err)), mlog.Err(err))
				},
				OnFlushStart: failures.FlushStart,
				OnFlushEnd:   failures.FlushEnd,
				Timeout:      common.BulkRequestTimeout(*esi.Server.Jobs.Config().ElasticsearchSettings.RequestTimeoutSeconds),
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
				OnSuccess:  onBulkSuccess(failures),
				OnFailure:  onBulkFailure(retrier, failures),
			})
		},
		// Closing the bulk processor and returning the number of failed items.
		func() (int64, error) {
			return closeBulk(esi.bulkProcessor, retrier, failures, logger)
		},
		func(indexName string) (bool, error) {
			ctx, cancel := context.WithTimeout(context.Background(), time.Duration(*esi.Server.Jobs.Config().ElasticsearchSettings.RequestTimeoutSeconds)*time.Second)
			defer cancel()
			// Count only sees refreshed documents.
			refreshResp, err := client.Indices.Refresh(ctx, &opensearchapi.IndicesRefreshReq{Index: []string{indexName}})
			if isMissingIndexError(err) {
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

// isMissingIndexError reports whether OpenSearch rejected a request because the index does not exist.
func isMissingIndexError(err error) bool {
	structErr, ok := errors.AsType[*opensearch.StructError](err)
	return ok && structErr.Status == http.StatusNotFound && structErr.Err.Type == "index_not_found_exception"
}
