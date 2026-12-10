// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.enterprise for license information.

package opensearch

import (
	"context"
	"errors"
	"fmt"
	"net/http"

	"github.com/opensearch-project/opensearch-go/v4"
	"github.com/opensearch-project/opensearch-go/v4/opensearchapi"
	"github.com/opensearch-project/opensearch-go/v4/opensearchutil"

	"github.com/mattermost/mattermost/server/public/shared/mlog"
	"github.com/mattermost/mattermost/server/v8/enterprise/elasticsearch/common"
)

type onFailureFunc func(context.Context, opensearchutil.BulkIndexerItem, opensearchapi.BulkRespItem, error)

// onBulkSuccess records an item acknowledged by the cluster.
func onBulkSuccess(failures *common.BulkFailureTracker) func(context.Context, opensearchutil.BulkIndexerItem, opensearchapi.BulkRespItem) {
	return func(context.Context, opensearchutil.BulkIndexerItem, opensearchapi.BulkRespItem) {
		failures.Success()
	}
}

// onBulkFailure records every failed item and gives it to the retrier.
func onBulkFailure(retrier *common.BulkRetrier, failures *common.BulkFailureTracker) onFailureFunc {
	return func(_ context.Context, item opensearchutil.BulkIndexerItem, resp opensearchapi.BulkRespItem, err error) {
		status := resp.Status
		if status == 0 {
			status = requestStatus(err)
		}
		if item.Action == common.BulkActionDelete && status == http.StatusNotFound {
			failures.Gone()
		} else {
			var errType, errReason string
			if resp.Error != nil {
				errType, errReason = resp.Error.Type, resp.Error.Reason
			}
			failures.Failure(item.Index, item.DocumentID, item.Action, status, errType, errReason, err)
		}
		if err == nil && resp.Error != nil {
			err = fmt.Errorf("%s: %s", resp.Error.Type, resp.Error.Reason)
		}
		retrier.Handle(common.BulkItem{
			Index:  item.Index,
			Action: item.Action,
			DocID:  item.DocumentID,
			Body:   item.Body,
		}, status, err)
	}
}

// requestStatus returns the HTTP status of a failed whole request.
// It is 0 for transport failures, which have none.
func requestStatus(err error) int {
	if structErr, ok := errors.AsType[*opensearch.StructError](err); ok {
		return structErr.Status
	}
	if stringErr, ok := errors.AsType[*opensearch.StringError](err); ok {
		return stringErr.Status
	}
	return 0
}

// closeBulk closes the indexer and returns the number of failed items.
func closeBulk(bi opensearchutil.BulkIndexer, retrier *common.BulkRetrier, failures *common.BulkFailureTracker, logger mlog.LoggerIFace) (int64, error) {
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
