// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

package app

import (
	"encoding/json"
	"io"
	"net/http"

	"github.com/mattermost/mattermost/server/public/model"
	"github.com/mattermost/mattermost/server/public/shared/request"
)

const maxPreviewModalDataSize = 1024 * 1024

// Create/ Update a subscription history event
// This function is run daily to record the number of activated users in the system for Cloud workspaces
func (a *App) SendSubscriptionHistoryEvent(userID string) (*model.SubscriptionHistory, error) {
	license := a.Srv().License()

	// No need to create a Subscription History Event if the license isn't cloud
	if !license.IsCloud() {
		return nil, nil
	}

	userCount, err := a.Srv().Store().User().Count(model.UserCountOptions{})
	if err != nil {
		return nil, err
	}

	return a.Cloud().CreateOrUpdateSubscriptionHistoryEvent(userID, int(userCount))
}

// GetPreviewModalData fetches modal content data from the configured S3 bucket
func (a *App) GetPreviewModalData(rctx request.CTX) ([]model.PreviewModalContentData, *model.AppError) {
	bucketURL := a.Config().CloudSettings.PreviewModalBucketURL
	if bucketURL == nil || *bucketURL == "" {
		return nil, model.NewAppError("GetPreviewModalData", "app.cloud.preview_modal_bucket_url_not_configured", nil, "", http.StatusNotFound)
	}

	// Construct the full URL to the modal_content.json file
	fileURL := *bucketURL + "/modal_content.json"

	// Make HTTP request to S3
	req, err := http.NewRequestWithContext(rctx.Context(), http.MethodGet, fileURL, nil)
	if err != nil {
		return nil, model.NewAppError("GetPreviewModalData", "app.cloud.preview_modal_data_fetch_error", nil, "", http.StatusInternalServerError).Wrap(err)
	}

	resp, err := a.HTTPService().MakeClient(false).Do(req)
	if err != nil {
		return nil, model.NewAppError("GetPreviewModalData", "app.cloud.preview_modal_data_fetch_error", nil, "", http.StatusInternalServerError).Wrap(err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		return nil, model.NewAppError("GetPreviewModalData", "app.cloud.preview_modal_data_fetch_error", nil, "", resp.StatusCode)
	}

	// Parse the JSON response
	var modalData []model.PreviewModalContentData
	if err := json.NewDecoder(io.LimitReader(resp.Body, maxPreviewModalDataSize)).Decode(&modalData); err != nil {
		return nil, model.NewAppError("GetPreviewModalData", "app.cloud.preview_modal_data_parse_error", nil, "", http.StatusInternalServerError).Wrap(err)
	}

	return modalData, nil
}
