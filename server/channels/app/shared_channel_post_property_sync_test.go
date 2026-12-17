// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

package app

import (
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"sync"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/mattermost/mattermost/server/public/model"
	"github.com/mattermost/mattermost/server/v8/platform/services/sharedchannel"
)

type postPropertySyncHelper struct {
	*TestHelper
	groupID string
}

func setupPostPropertySync(t *testing.T) *postPropertySyncHelper {
	t.Helper()
	th := setupSharedChannels(t).InitBasic(t)
	th.App.UpdateConfig(func(cfg *model.Config) {
		cfg.FeatureFlags.SharedChannelsPostPropertySync = true
	})

	group, appErr := th.App.GetPropertyGroup(th.Context, model.PostAttributesPropertyGroupName)
	require.Nil(t, appErr)
	return &postPropertySyncHelper{TestHelper: th, groupID: group.ID}
}

// createField registers a field scoped to the channel, with its options when it has them.
func (h *postPropertySyncHelper) createField(t *testing.T, channel *model.Channel, name string, fieldType model.PropertyFieldType, optionNames ...string) *model.PropertyField {
	t.Helper()
	field := &model.PropertyField{
		GroupID:    h.groupID,
		Name:       name,
		Type:       fieldType,
		ObjectType: model.PropertyFieldObjectTypePost,
		TargetType: string(model.PropertyFieldTargetLevelChannel),
		TargetID:   channel.Id,
	}
	if len(optionNames) > 0 {
		options := make([]any, 0, len(optionNames))
		for _, optionName := range optionNames {
			options = append(options, map[string]any{"name": optionName})
		}
		field.Attrs = model.StringInterface{model.PropertyFieldAttributeOptions: options}
	}
	created, appErr := h.App.CreatePropertyField(h.Context, field, false, "")
	require.Nil(t, appErr)
	return created
}

func optionIDByName(t *testing.T, field *model.PropertyField, name string) string {
	t.Helper()
	raw, err := json.Marshal(field.Attrs[model.PropertyFieldAttributeOptions])
	require.NoError(t, err)
	var options []struct {
		ID   string `json:"id"`
		Name string `json:"name"`
	}
	require.NoError(t, json.Unmarshal(raw, &options))
	for _, o := range options {
		if o.Name == name {
			return o.ID
		}
	}
	require.Failf(t, "option not found", "field %s has no option %q", field.Name, name)
	return ""
}

func (h *postPropertySyncHelper) post(t *testing.T, channel *model.Channel) *model.Post {
	t.Helper()
	post, _, appErr := h.App.CreatePost(h.Context, &model.Post{
		UserId:    h.BasicUser.Id,
		ChannelId: channel.Id,
		Message:   "card " + model.NewId(),
	}, channel, model.CreatePostFlags{})
	require.Nil(t, appErr)
	return post
}

func (h *postPropertySyncHelper) setValue(t *testing.T, post *model.Post, field *model.PropertyField, value any) {
	t.Helper()
	raw, err := json.Marshal(value)
	require.NoError(t, err)
	_, appErr := h.App.UpsertPropertyValues(h.Context, []*model.PropertyValue{{
		TargetID:   post.Id,
		TargetType: model.PropertyValueTargetTypePost,
		GroupID:    h.groupID,
		FieldID:    field.ID,
		Value:      raw,
		CreatedBy:  h.BasicUser.Id,
		UpdatedBy:  h.BasicUser.Id,
	}}, model.PropertyFieldObjectTypePost, post.Id, "")
	require.Nil(t, appErr)
}

func (h *postPropertySyncHelper) storedPost(t *testing.T, postID string) *model.Post {
	t.Helper()
	post, err := h.App.Srv().Store().Post().GetSingle(h.Context, postID, true)
	require.NoError(t, err)
	return post
}

func (h *postPropertySyncHelper) valuesByFieldName(t *testing.T, postID string, fields ...*model.PropertyField) map[string]json.RawMessage {
	t.Helper()
	values, appErr := h.App.SearchPropertyValues(h.Context, h.groupID, model.PropertyValueSearchOpts{
		TargetType: model.PropertyValueTargetTypePost,
		TargetIDs:  []string{postID},
		PerPage:    100,
	})
	require.Nil(t, appErr)

	nameByID := map[string]string{}
	for _, f := range fields {
		nameByID[f.ID] = f.Name
	}
	out := map[string]json.RawMessage{}
	for _, v := range values {
		out[nameByID[v.FieldID]] = v.Value
	}
	return out
}

func TestPostPropertyValueWriteTouchesSharedChannelPost(t *testing.T) {
	h := setupPostPropertySync(t)

	shared := h.CreateChannel(t, h.BasicTeam)
	_, err := h.App.ShareChannel(h.Context, &model.SharedChannel{
		ChannelId: shared.Id,
		TeamId:    h.BasicTeam.Id,
		Home:      true,
		ShareName: "property-touch",
		CreatorId: h.BasicUser.Id,
	})
	require.NoError(t, err)
	local := h.CreateChannel(t, h.BasicTeam)

	sharedField := h.createField(t, shared, "Notes", model.PropertyFieldTypeText)
	localField := h.createField(t, local, "Notes", model.PropertyFieldTypeText)

	// The post's UpdateAt and the touch are both in milliseconds.
	tick := func() { time.Sleep(5 * time.Millisecond) }

	t.Run("a shared channel post gets a newer UpdateAt and keeps EditAt", func(t *testing.T) {
		post := h.post(t, shared)
		before := h.storedPost(t, post.Id)
		tick()

		h.setValue(t, post, sharedField, "one")

		after := h.storedPost(t, post.Id)
		assert.Greater(t, after.UpdateAt, before.UpdateAt)
		assert.Equal(t, before.EditAt, after.EditAt)
		assert.Equal(t, before.Message, after.Message)
	})

	t.Run("deleting a value touches the post too", func(t *testing.T) {
		post := h.post(t, shared)
		h.setValue(t, post, sharedField, "one")
		values, appErr := h.App.SearchPropertyValues(h.Context, h.groupID, model.PropertyValueSearchOpts{TargetType: model.PropertyValueTargetTypePost, TargetIDs: []string{post.Id}, PerPage: 10})
		require.Nil(t, appErr)
		require.Len(t, values, 1)
		before := h.storedPost(t, post.Id)
		tick()

		require.Nil(t, h.App.DeletePropertyValue(h.Context, h.groupID, values[0].ID))

		after := h.storedPost(t, post.Id)
		assert.Greater(t, after.UpdateAt, before.UpdateAt)
		assert.Equal(t, before.EditAt, after.EditAt)
	})

	t.Run("a post in a channel that is not shared is left alone", func(t *testing.T) {
		post := h.post(t, local)
		before := h.storedPost(t, post.Id)
		tick()

		h.setValue(t, post, localField, "one")

		assert.Equal(t, before.UpdateAt, h.storedPost(t, post.Id).UpdateAt)
	})

	t.Run("nothing changes when the feature flag is off", func(t *testing.T) {
		h.App.UpdateConfig(func(cfg *model.Config) { cfg.FeatureFlags.SharedChannelsPostPropertySync = false })
		t.Cleanup(func() {
			h.App.UpdateConfig(func(cfg *model.Config) { cfg.FeatureFlags.SharedChannelsPostPropertySync = true })
		})
		post := h.post(t, shared)
		before := h.storedPost(t, post.Id)
		tick()

		h.setValue(t, post, sharedField, "one")

		assert.Equal(t, before.UpdateAt, h.storedPost(t, post.Id).UpdateAt)
	})
}

// postPropertySyncRecorder stands in for a remote: it records the post property snapshots it is sent.
type postPropertySyncRecorder struct {
	mu        sync.Mutex
	snapshots map[string]*model.SyncPostPropertyValues
}

func (r *postPropertySyncRecorder) ServeHTTP(w http.ResponseWriter, req *http.Request) {
	if req.URL.Path == "/api/v4/remotecluster/msg" {
		body, _ := io.ReadAll(req.Body)
		var frame model.RemoteClusterFrame
		var syncMsg model.SyncMsg
		if json.Unmarshal(body, &frame) == nil && frame.Msg.Topic == sharedchannel.TopicSync &&
			json.Unmarshal(frame.Msg.Payload, &syncMsg) == nil {
			r.mu.Lock()
			for _, s := range syncMsg.PostPropertyValues {
				r.snapshots[s.PostId] = s
			}
			r.mu.Unlock()
		}
	}
	writeOKResponse(w)
}

func (r *postPropertySyncRecorder) snapshot(postID string) *model.SyncPostPropertyValues {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.snapshots[postID]
}

func TestSharedChannelPostPropertySyncSelfReferential(t *testing.T) {
	h := setupPostPropertySync(t)
	ss := h.App.Srv().Store()

	service, ok := h.App.Srv().GetSharedChannelSyncService().(*sharedchannel.Service)
	require.True(t, ok, "Expected sharedchannel.Service concrete type")
	require.NoError(t, service.Start())
	require.Eventually(t, service.Active, 5*time.Second, 100*time.Millisecond)
	if rcService := h.App.Srv().GetRemoteClusterService(); rcService != nil {
		_ = rcService.Start()
		require.Eventually(t, rcService.Active, 5*time.Second, 100*time.Millisecond)
	}

	EnsureCleanState(t, h.TestHelper, ss)
	h.App.UpdateConfig(func(cfg *model.Config) { cfg.FeatureFlags.SharedChannelsPostPropertySync = true })

	recorder := &postPropertySyncRecorder{snapshots: map[string]*model.SyncPostPropertyValues{}}
	testServer := httptest.NewServer(recorder)
	t.Cleanup(testServer.Close)

	rc, err := ss.RemoteCluster().Save(&model.RemoteCluster{
		RemoteId:    model.NewId(),
		Name:        "self-cluster",
		SiteURL:     testServer.URL,
		CreateAt:    model.GetMillis(),
		LastPingAt:  model.GetMillis(),
		Token:       model.NewId(),
		CreatorId:   h.BasicUser.Id,
		RemoteToken: model.NewId(),
	})
	require.NoError(t, err)

	shareWithRemote := func(channel *model.Channel, name string) {
		_, err = h.App.ShareChannel(h.Context, &model.SharedChannel{
			ChannelId: channel.Id,
			TeamId:    h.BasicTeam.Id,
			Home:      true,
			ShareName: name,
			CreatorId: h.BasicUser.Id,
		})
		require.NoError(t, err)
		now := model.GetMillis()
		_, err = ss.SharedChannel().SaveRemote(&model.SharedChannelRemote{
			Id:                model.NewId(),
			ChannelId:         channel.Id,
			CreatorId:         h.BasicUser.Id,
			RemoteId:          rc.RemoteId,
			IsInviteAccepted:  true,
			IsInviteConfirmed: true,
			LastPostCreateAt:  now,
			LastPostUpdateAt:  now,
		})
		require.NoError(t, err)
	}

	// Two channels stand for the two servers: each has fields of its own, with IDs of its own.
	source := h.CreateChannel(t, h.BasicTeam)
	target := h.CreateChannel(t, h.BasicTeam)
	shareWithRemote(source, "property-source")
	shareWithRemote(target, "property-target")

	sourceStatus := h.createField(t, source, "Status", model.PropertyFieldTypeSelect, "To do", "Done")
	sourceTags := h.createField(t, source, "Tags", model.PropertyFieldTypeMultiselect, "red", "blue")
	sourceNotes := h.createField(t, source, "Notes", model.PropertyFieldTypeText)
	sourceOwner := h.createField(t, source, "Owner", model.PropertyFieldTypeUser)

	targetStatus := h.createField(t, target, "Status", model.PropertyFieldTypeSelect, "Done", "Blocked", "To do")
	targetTags := h.createField(t, target, "Tags", model.PropertyFieldTypeMultiselect, "blue", "green")
	targetNotes := h.createField(t, target, "Notes", model.PropertyFieldTypeText)
	targetOwner := h.createField(t, target, "Owner", model.PropertyFieldTypeUser)
	targetFields := []*model.PropertyField{targetStatus, targetTags, targetNotes, targetOwner}

	post := h.post(t, source)
	h.setValue(t, post, sourceStatus, optionIDByName(t, sourceStatus, "Done"))
	h.setValue(t, post, sourceTags, []string{optionIDByName(t, sourceTags, "red"), optionIDByName(t, sourceTags, "blue")})
	h.setValue(t, post, sourceNotes, "ship it")
	h.setValue(t, post, sourceOwner, h.BasicUser.Id)

	require.Eventually(t, func() bool {
		s := recorder.snapshot(post.Id)
		return s != nil && len(s.Values) == 4 && !service.HasPendingTasksForTesting()
	}, 30*time.Second, 100*time.Millisecond, "the post's values were not sent")

	sent := recorder.snapshot(post.Id)
	require.NoError(t, sent.IsValid())
	byName := map[string]*model.SyncPropertyValue{}
	for _, v := range sent.Values {
		byName[v.FieldName] = v
	}
	assert.JSONEq(t, `"Done"`, string(byName["Status"].Value))
	assert.JSONEq(t, `["red","blue"]`, string(byName["Tags"].Value))
	assert.JSONEq(t, `"ship it"`, string(byName["Notes"].Value))
	assert.JSONEq(t, `"`+h.BasicUser.Id+`"`, string(byName["Owner"].Value))
	assert.Equal(t, h.BasicUser.Id, byName["Status"].UpdatedBy)

	// Receive what was sent as a card the remote owns in the other channel: its fields and
	// options have other IDs, so the values can only arrive by name.
	remoteUser, err := ss.User().Save(h.Context, &model.User{
		Email:    model.NewId() + "@example.com",
		Username: "remote" + model.NewId()[:8],
		RemoteId: new(rc.RemoteId),
	})
	require.NoError(t, err)
	h.LinkUserToTeam(t, remoteUser, h.BasicTeam)
	h.AddUserToChannel(t, remoteUser, target)

	remotePost := &model.Post{
		Id:        model.NewId(),
		ChannelId: target.Id,
		UserId:    remoteUser.Id,
		Message:   "remote card",
		CreateAt:  model.GetMillis(),
		UpdateAt:  model.GetMillis(),
	}
	snapshot := &model.SyncPostPropertyValues{PostId: remotePost.Id, Values: sent.Values}
	for _, v := range snapshot.Values {
		v.UpdatedBy = ""
	}
	msg := model.NewSyncMsg(target.Id)
	msg.Posts = []*model.Post{remotePost}
	msg.PostPropertyValues = []*model.SyncPostPropertyValues{snapshot}

	resp, err := service.ProcessSyncMessage(h.Context, msg, rc)
	require.NoError(t, err)
	require.Empty(t, resp.PostErrors)
	require.Empty(t, resp.PostPropertyValueErrors)

	values := h.valuesByFieldName(t, remotePost.Id, targetFields...)
	assert.JSONEq(t, `"`+optionIDByName(t, targetStatus, "Done")+`"`, string(values["Status"]))
	assert.JSONEq(t, `["`+optionIDByName(t, targetTags, "blue")+`"]`, string(values["Tags"]), "an option the target has no name for is left out")
	assert.JSONEq(t, `"ship it"`, string(values["Notes"]))
	assert.JSONEq(t, `"`+h.BasicUser.Id+`"`, string(values["Owner"]))

	t.Run("a null value clears the field", func(t *testing.T) {
		cleared := &model.SyncPostPropertyValues{PostId: remotePost.Id}
		for _, v := range snapshot.Values {
			value := *v
			if v.FieldName == "Notes" {
				value.Value = json.RawMessage("null")
			}
			cleared.Values = append(cleared.Values, &value)
		}
		update := remotePost.Clone()
		update.UpdateAt = model.GetMillis()
		msg := model.NewSyncMsg(target.Id)
		msg.Posts = []*model.Post{update}
		msg.PostPropertyValues = []*model.SyncPostPropertyValues{cleared}

		resp, err := service.ProcessSyncMessage(h.Context, msg, rc)
		require.NoError(t, err)
		require.Empty(t, resp.PostErrors)
		require.Empty(t, resp.PostPropertyValueErrors)

		values := h.valuesByFieldName(t, remotePost.Id, targetFields...)
		assert.NotContains(t, values, "Notes")
		assert.Contains(t, values, "Status")
	})

	t.Run("a field the remote's user may not set doesn't keep the others from syncing", func(t *testing.T) {
		sysadminOnly := model.PermissionLevelSysadmin
		_, appErr := h.App.CreatePropertyField(h.Context, &model.PropertyField{
			GroupID:          h.groupID,
			Name:             "Locked",
			Type:             model.PropertyFieldTypeText,
			ObjectType:       model.PropertyFieldObjectTypePost,
			TargetType:       string(model.PropertyFieldTargetLevelChannel),
			TargetID:         target.Id,
			PermissionValues: &sysadminOnly,
		}, false, "")
		require.Nil(t, appErr)

		other := &model.Post{
			Id:        model.NewId(),
			ChannelId: target.Id,
			UserId:    remoteUser.Id,
			Message:   "another remote card",
			CreateAt:  model.GetMillis(),
			UpdateAt:  model.GetMillis(),
		}
		snapshot := &model.SyncPostPropertyValues{PostId: other.Id, Values: []*model.SyncPropertyValue{
			{FieldName: "Locked", FieldType: model.PropertyFieldTypeText, Value: json.RawMessage(`"nope"`)},
			{FieldName: "Notes", FieldType: model.PropertyFieldTypeText, Value: json.RawMessage(`"fine"`)},
		}}
		msg := model.NewSyncMsg(target.Id)
		msg.Posts = []*model.Post{other}
		msg.PostPropertyValues = []*model.SyncPostPropertyValues{snapshot}

		resp, err := service.ProcessSyncMessage(h.Context, msg, rc)
		require.NoError(t, err)
		require.Empty(t, resp.PostErrors)
		assert.Equal(t, []string{other.Id}, resp.PostPropertyValueErrors)

		values := h.valuesByFieldName(t, other.Id, targetNotes)
		assert.JSONEq(t, `"fine"`, string(values["Notes"]))
		assert.Len(t, values, 1)
	})
}
