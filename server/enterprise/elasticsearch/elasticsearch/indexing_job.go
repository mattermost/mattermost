// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.enterprise for license information.

package elasticsearch

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"sync/atomic"
	"time"

	"github.com/mattermost/mattermost/server/v8/enterprise/elasticsearch/common"

	"github.com/elastic/go-elasticsearch/v8/esutil"

	"github.com/mattermost/mattermost/server/public/model"
	"github.com/mattermost/mattermost/server/public/shared/mlog"
	"github.com/mattermost/mattermost/server/v8/channels/app"
	"github.com/mattermost/mattermost/server/v8/einterfaces"
)

type ElasticsearchIndexerInterfaceImpl struct {
	Server        *app.Server
	bulkProcessor esutil.BulkIndexer
}

func (esi *ElasticsearchIndexerInterfaceImpl) MakeWorker() model.Worker {
	const workerName = "EnterpriseElasticsearchIndexer"

	// Initializing logger
	logger := esi.Server.Jobs.Logger().With(mlog.String("worker_name", workerName))

	// Creating the client
	metricsFn := func() einterfaces.MetricsInterface { return esi.Server.Platform().Metrics() }

	client, appErr := createUntypedClient(logger, esi.Server.Jobs.Config(), esi.Server.Platform().FileBackend())
	if appErr != nil {
		logger.Error("Worker: Failed to Create Client", mlog.Err(appErr))
		return nil
	}

	var realFailed atomic.Int64
	failures := common.NewBulkFailureTracker(model.ElasticsearchSettingsESBackend, logger, metricsFn)

	return common.NewIndexerWorker(workerName, model.ElasticsearchSettingsESBackend,
		esi.Server.Jobs,
		logger,
		esi.Server.Platform().FileBackend(), esi.Server.License,
		metricsFn,
		func() error {
			failures.Reset()

			// Creating the bulk indexer from the client.
			biCfg := esutil.BulkIndexerConfig{
				Client: client,
				OnError: func(_ context.Context, err error) {
					logger.Error("Error from elasticsearch bulk indexer", mlog.String("error_class", failures.Error(err)), mlog.Err(err))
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
			esi.bulkProcessor, err = esutil.NewBulkIndexer(biCfg)
			return err
		},
		// Function to add an item in the bulk processor
		func(indexName, indexOp, docID string, body io.ReadSeeker) error {
			return esi.bulkProcessor.Add(context.Background(), esutil.BulkIndexerItem{
				Index:      indexName,
				Action:     indexOp,
				DocumentID: docID,
				Body:       body,
				OnSuccess: func(_ context.Context, _ esutil.BulkIndexerItem, _ esutil.BulkIndexerResponseItem) {
					failures.Success()
				},
				OnFailure: func(_ context.Context, item esutil.BulkIndexerItem, resp esutil.BulkIndexerResponseItem, err error) {
					if item.Action == "delete" && resp.Status == http.StatusNotFound {
						failures.Gone()
						return
					}
					realFailed.Add(1)
					failures.Failure(item.Index, item.DocumentID, item.Action, resp.Status, resp.Error.Type, resp.Error.Reason, err)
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
			refreshRes, err := client.Indices.Refresh(client.Indices.Refresh.WithContext(ctx), client.Indices.Refresh.WithIndex(indexName))
			if err != nil {
				return false, err
			}
			defer refreshRes.Body.Close()
			if refreshRes.StatusCode == http.StatusNotFound {
				return true, nil
			}
			if refreshRes.IsError() {
				return false, fmt.Errorf("failed to refresh index %s: %s", indexName, refreshRes.String())
			}
			var refreshBody struct {
				Shards struct {
					Failed int `json:"failed"`
				} `json:"_shards"`
			}
			if err = json.NewDecoder(refreshRes.Body).Decode(&refreshBody); err != nil {
				return false, err
			}
			if refreshBody.Shards.Failed > 0 {
				return false, fmt.Errorf("incomplete refresh of index %s: %d shards failed", indexName, refreshBody.Shards.Failed)
			}

			res, err := client.Count(client.Count.WithContext(ctx), client.Count.WithIndex(indexName))
			if err != nil {
				return false, err
			}
			defer res.Body.Close()
			if res.IsError() {
				return false, fmt.Errorf("failed to count documents in index %s: %s", indexName, res.String())
			}
			var body struct {
				Count  int64 `json:"count"`
				Shards struct {
					Failed int `json:"failed"`
				} `json:"_shards"`
			}
			if err := json.NewDecoder(res.Body).Decode(&body); err != nil {
				return false, err
			}
			if body.Shards.Failed > 0 {
				return false, fmt.Errorf("incomplete count for index %s: %d shards failed", indexName, body.Shards.Failed)
			}
			return body.Count == 0, nil
		})
}
