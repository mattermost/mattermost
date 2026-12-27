// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

package flow

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/gorilla/mux"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"

	"github.com/mattermost/mattermost/server/public/model"
	"github.com/mattermost/mattermost/server/public/plugin/plugintest"
	"github.com/mattermost/mattermost/server/public/pluginapi"
)

func TestHandleDialogNoDonePost(t *testing.T) {
	const (
		flowName = Name("test-flow")
		stepName = Name("step1")
		userID   = "user1"
	)

	for name, button := range map[string]Button{
		"button without dialog submit handler": {
			Name:    "Click only",
			OnClick: Goto("step2"),
		},
		"dialog submit stays on the same step": {
			Name:   "Stay",
			Dialog: &model.Dialog{Title: "dialog"},
			OnDialogSubmit: func(_ *Flow, _ map[string]any) (Name, State, map[string]string, error) {
				return stepName, nil, nil, nil
			},
		},
	} {
		t.Run(name, func(t *testing.T) {
			api := &plugintest.API{}
			defer api.AssertExpectations(t)

			siteURL := "http://localhost:8065"
			api.On("GetConfig").Return(&model.Config{ServiceSettings: model.ServiceSettings{SiteURL: &siteURL}})

			stored, err := json.Marshal(flowState{StepName: stepName, PostID: model.NewId(), AppState: State{}})
			require.NoError(t, err)
			api.On("KVGet", kvKey(userID, flowName)).Return(stored, nil)
			api.On("KVSetWithOptions", kvKey(userID, flowName), mock.Anything, mock.Anything).Return(true, nil)
			api.On("UpdatePost", mock.Anything).Return(nil, model.NewAppError("UpdatePost", "unexpected", nil, "", http.StatusInternalServerError)).Maybe()

			client := pluginapi.NewClient(api, &plugintest.Driver{})
			f, err := NewFlow(flowName, client, "pluginid", "botid")
			require.NoError(t, err)
			f.WithSteps(
				NewStep(stepName).WithButton(button),
				NewStep("step2"),
			)

			router := mux.NewRouter()
			f.InitHTTP(router)

			body, err := json.Marshal(model.SubmitDialogRequest{
				UserId:     userID,
				State:      string(stepName) + ",1",
				Submission: map[string]any{},
			})
			require.NoError(t, err)

			req := httptest.NewRequest(http.MethodPost, namePath(flowName)+"/dialog", bytes.NewReader(body))
			req.Header.Set("Mattermost-User-ID", userID)
			rec := httptest.NewRecorder()

			require.NotPanics(t, func() {
				router.ServeHTTP(rec, req)
			})

			api.AssertNotCalled(t, "UpdatePost", mock.Anything)
			assert.Equal(t, http.StatusOK, rec.Code)

			var resp model.SubmitDialogResponse
			require.NoError(t, json.NewDecoder(rec.Body).Decode(&resp))
			assert.Equal(t, model.SubmitDialogResponse{}, resp)
		})
	}
}

func TestHandleDialogInvalidState(t *testing.T) {
	const (
		flowName = Name("test-flow")
		stepName = Name("step1")
		uid      = "uid1"
	)

	for _, tc := range []struct {
		name  string
		state string
	}{
		{name: "negative button index", state: string(stepName) + ",-1"},
		{name: "large negative button index", state: string(stepName) + ",-100"},
		{name: "zero button index", state: string(stepName) + ",0"},
		{name: "button index past last button", state: string(stepName) + ",2"},
		{name: "non-numeric button index", state: string(stepName) + ",abc"},
		{name: "missing separator", state: string(stepName)},
		{name: "too many separators", state: string(stepName) + ",1,1"},
		{name: "empty state", state: ""},
		{name: "unknown step", state: "other,1"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			api := &plugintest.API{}
			defer api.AssertExpectations(t)

			siteURL := "http://localhost:8065"
			api.On("GetConfig").Return(&model.Config{ServiceSettings: model.ServiceSettings{SiteURL: &siteURL}})

			stored, err := json.Marshal(flowState{StepName: stepName, PostID: model.NewId(), AppState: State{}})
			require.NoError(t, err)
			api.On("KVGet", kvKey(uid, flowName)).Return(stored, nil).Maybe()
			api.On("KVSetWithOptions", kvKey(uid, flowName), mock.Anything, mock.Anything).Return(true, nil).Maybe()
			api.On("UpdatePost", mock.Anything).Return(nil, model.NewAppError("UpdatePost", "unexpected", nil, "", http.StatusInternalServerError)).Maybe()

			client := pluginapi.NewClient(api, &plugintest.Driver{})
			f, err := NewFlow(flowName, client, "pluginid", "botid")
			require.NoError(t, err)
			f.WithSteps(
				NewStep(stepName).WithButton(Button{
					Name:           "Submit",
					Dialog:         &model.Dialog{Title: "dialog"},
					OnDialogSubmit: DialogGoto("step2"),
				}),
				NewStep("step2"),
			)

			router := mux.NewRouter()
			f.InitHTTP(router)

			body, err := json.Marshal(model.SubmitDialogRequest{
				UserId:     uid,
				State:      tc.state,
				Submission: map[string]any{},
			})
			require.NoError(t, err)

			req := httptest.NewRequest(http.MethodPost, namePath(flowName)+"/dialog", bytes.NewReader(body))
			req.Header.Set("Mattermost-User-ID", uid)
			rec := httptest.NewRecorder()

			require.NotPanics(t, func() {
				router.ServeHTTP(rec, req)
			})

			api.AssertNotCalled(t, "UpdatePost", mock.Anything)
			api.AssertNotCalled(t, "KVSetWithOptions", mock.Anything, mock.Anything, mock.Anything)

			var resp model.SubmitDialogResponse
			require.NoError(t, json.NewDecoder(rec.Body).Decode(&resp))
			assert.NotEmpty(t, resp.Error)
		})
	}
}
