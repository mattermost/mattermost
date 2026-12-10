// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.enterprise for license information.

package elasticsearch

import (
	"context"
	"fmt"
	"net/http"

	"github.com/elastic/go-elasticsearch/v8/esutil"

	"github.com/mattermost/mattermost/server/public/shared/mlog"
	"github.com/mattermost/mattermost/server/v8/enterprise/elasticsearch/common"
)

type onFailureFunc func(context.Context, esutil.BulkIndexerItem, esutil.BulkIndexerResponseItem, error)

// onBulkSuccess records an item acknowledged by the cluster.
func onBulkSuccess(failures *common.BulkFailureTracker) func(context.Context, esutil.BulkIndexerItem, esutil.BulkIndexerResponseItem) {
	return func(context.Context, esutil.BulkIndexerItem, esutil.BulkIndexerResponseItem) {
		failures.Success()
	}
}

// onBulkFailure records every failed item and gives it to the retrier.
func onBulkFailure(retrier *common.BulkRetrier, failures *common.BulkFailureTracker) onFailureFunc {
	return func(_ context.Context, item esutil.BulkIndexerItem, resp esutil.BulkIndexerResponseItem, err error) {
		if item.Action == common.BulkActionDelete && resp.Status == http.StatusNotFound {
			failures.Gone()
		} else {
			failures.Failure(item.Index, item.DocumentID, item.Action, resp.Status, resp.Error.Type, resp.Error.Reason, err)
		}
		if err == nil && resp.Error.Type != "" {
			err = fmt.Errorf("%s: %s", resp.Error.Type, resp.Error.Reason)
		}
		retrier.Handle(common.BulkItem{
			Index:  item.Index,
			Action: item.Action,
			DocID:  item.DocumentID,
			Body:   item.Body,
		}, resp.Status, err)
	}
}

// closeBulk closes the indexer and returns the number of failed items.
func closeBulk(bi esutil.BulkIndexer, retrier *common.BulkRetrier, failures *common.BulkFailureTracker, logger mlog.LoggerIFace) (int64, error) {
	err := bi.Close(context.Background())

	stats := bi.Stats()
	fields := []mlog.Field{
		mlog.Uint("num_indexed", stats.NumIndexed),
		mlog.Int("num_failed", retrier.Failed()),
		mlog.Int("num_retried", retrier.Retried()),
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
	return retrier.Failed(), err
}
