// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.enterprise for license information.

package opensearch

import (
	"context"
	"fmt"

	"github.com/opensearch-project/opensearch-go/v4/opensearchapi"

	"github.com/mattermost/mattermost/server/v8/enterprise/elasticsearch/common"
)

// bulkBackend lets the retrier resend documents.
type bulkBackend struct {
	client *opensearchapi.Client
}

// Apply sends the item with the single document API.
func (b *bulkBackend) Apply(ctx context.Context, item common.BulkItem) (int, error) {
	var inspect opensearchapi.Inspect
	var err error
	switch item.Action {
	case common.BulkActionDelete:
		var resp *opensearchapi.DocumentDeleteResp
		resp, err = b.client.Document.Delete(ctx, opensearchapi.DocumentDeleteReq{Index: item.Index, DocumentID: item.DocID})
		inspect = resp.Inspect()
	case common.BulkActionIndex:
		var resp *opensearchapi.IndexResp
		resp, err = b.client.Index(ctx, opensearchapi.IndexReq{Index: item.Index, DocumentID: item.DocID, Body: item.Body})
		inspect = resp.Inspect()
	default:
		return 0, fmt.Errorf("unsupported bulk action %q", item.Action)
	}

	if inspect.Response == nil {
		return 0, err
	}
	return inspect.Response.StatusCode, err
}
