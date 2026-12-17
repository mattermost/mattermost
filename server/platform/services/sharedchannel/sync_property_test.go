// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

package sharedchannel

import (
	"encoding/json"
	"net/http"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"

	"github.com/mattermost/mattermost/server/public/model"
	"github.com/mattermost/mattermost/server/public/shared/mlog"
	"github.com/mattermost/mattermost/server/public/shared/request"
	"github.com/mattermost/mattermost/server/v8/channels/store"
	"github.com/mattermost/mattermost/server/v8/channels/store/storetest/mocks"
)

func propertySyncTestConfig(enabled bool) *model.Config {
	cfg := &model.Config{}
	cfg.SetDefaults()
	cfg.FeatureFlags.SharedChannelsPostPropertySync = enabled
	return cfg
}

func callerIs(id string) any {
	return mock.MatchedBy(func(rctx request.CTX) bool {
		caller, _ := model.CallerIDFromContext(rctx.Context())
		return caller == id
	})
}

func selectFieldWithOptions(groupID, name string, fieldType model.PropertyFieldType, options map[string]string) *model.PropertyField {
	list := make([]any, 0, len(options))
	for id, optionName := range options {
		list = append(list, map[string]any{"id": id, "name": optionName})
	}
	return &model.PropertyField{
		ID:         model.NewId(),
		GroupID:    groupID,
		Name:       name,
		Type:       fieldType,
		ObjectType: model.PropertyFieldObjectTypePost,
		TargetType: string(model.PropertyFieldTargetLevelChannel),
		Attrs:      model.StringInterface{model.PropertyFieldAttributeOptions: list},
	}
}

func textField(groupID, name string) *model.PropertyField {
	return &model.PropertyField{
		ID:         model.NewId(),
		GroupID:    groupID,
		Name:       name,
		Type:       model.PropertyFieldTypeText,
		ObjectType: model.PropertyFieldObjectTypePost,
		TargetType: string(model.PropertyFieldTargetLevelChannel),
	}
}

func rawJSON(v any) json.RawMessage {
	b, err := json.Marshal(v)
	if err != nil {
		panic(err)
	}
	return b
}

type propertySyncFixture struct {
	scs      *Service
	app      *MockAppIface
	users    *mocks.UserStore
	posts    *mocks.PostStore
	channel  *model.Channel
	group    *model.PropertyGroup
	remoteID string
}

func newPropertySyncFixture(t *testing.T, enabled bool) *propertySyncFixture {
	t.Helper()

	channel := &model.Channel{Id: model.NewId(), TeamId: model.NewId(), Type: model.ChannelTypeOpen}

	channels := &mocks.ChannelStore{}
	channels.On("Get", channel.Id, true).Return(channel, nil)
	users := &mocks.UserStore{}
	posts := &mocks.PostStore{}

	mockStore := &mocks.Store{}
	mockStore.On("Channel").Return(channels)
	mockStore.On("User").Return(users)
	mockStore.On("Post").Return(posts)

	mockServer := &MockServerIface{}
	mockServer.On("GetStore").Return(mockStore)
	mockServer.On("Log").Return(mlog.CreateConsoleTestLogger(t))
	mockServer.On("Config").Return(propertySyncTestConfig(enabled))

	mockApp := &MockAppIface{}
	group := &model.PropertyGroup{ID: model.NewId(), Name: model.PostAttributesPropertyGroupName}
	mockApp.On("GetPropertyGroup", mock.Anything, model.PostAttributesPropertyGroupName).Return(group, (*model.AppError)(nil)).Maybe()

	return &propertySyncFixture{
		scs:      &Service{server: mockServer, app: mockApp},
		app:      mockApp,
		users:    users,
		posts:    posts,
		channel:  channel,
		group:    group,
		remoteID: model.NewId(),
	}
}

func (f *propertySyncFixture) withFields(fields ...*model.PropertyField) {
	f.app.On("SearchPropertyFields", callerIs(model.CallerIDLocalAdmin), f.group.ID, mock.MatchedBy(func(opts model.PropertyFieldSearchOpts) bool {
		return opts.ChannelID == f.channel.Id && opts.TeamID == f.channel.TeamId &&
			len(opts.ObjectTypes) == 1 && opts.ObjectTypes[0] == model.PropertyFieldObjectTypePost
	})).Return(fields, (*model.AppError)(nil))
}

func (f *propertySyncFixture) withValues(values ...*model.PropertyValue) {
	f.app.On("SearchPropertyValues", callerIs(model.CallerIDLocalAdmin), f.group.ID, mock.MatchedBy(func(opts model.PropertyValueSearchOpts) bool {
		return opts.TargetType == model.PropertyValueTargetTypePost
	})).Return(values, (*model.AppError)(nil))
}

func (f *propertySyncFixture) withUser(user *model.User) {
	f.users.On("Get", mock.Anything, user.Id).Return(user, nil)
}

func (f *propertySyncFixture) withoutUser(id string) {
	f.users.On("Get", mock.Anything, id).Return(nil, store.NewErrNotFound("User", id))
}

func snapshotValue(t *testing.T, snapshot *model.SyncPostPropertyValues, name string) *model.SyncPropertyValue {
	t.Helper()
	for _, v := range snapshot.Values {
		if v.FieldName == name {
			return v
		}
	}
	require.Failf(t, "value not in snapshot", "no value for field %q", name)
	return nil
}

func TestPostPropertyValuesForSync(t *testing.T) {
	t.Run("does nothing when the feature flag is off", func(t *testing.T) {
		f := newPropertySyncFixture(t, false)

		snapshots, err := f.scs.postPropertyValuesForSync(f.channel.Id, []*model.Post{{Id: model.NewId(), ChannelId: f.channel.Id}})

		require.NoError(t, err)
		assert.Nil(t, snapshots)
		f.app.AssertNotCalled(t, "GetPropertyGroup", mock.Anything, mock.Anything)
		f.app.AssertNotCalled(t, "SearchPropertyFields", mock.Anything, mock.Anything, mock.Anything)
	})

	t.Run("builds a snapshot with option names and nulls for unset fields", func(t *testing.T) {
		f := newPropertySyncFixture(t, true)
		optDone, optTodo, tagA, tagB := model.NewId(), model.NewId(), model.NewId(), model.NewId()
		status := selectFieldWithOptions(f.group.ID, "Status", model.PropertyFieldTypeSelect, map[string]string{optDone: "Done", optTodo: "To do"})
		tags := selectFieldWithOptions(f.group.ID, "Tags", model.PropertyFieldTypeMultiselect, map[string]string{tagA: "alpha", tagB: "beta"})
		notes := textField(f.group.ID, "Notes")
		unset := textField(f.group.ID, "Unset")
		assignee := &model.PropertyField{ID: model.NewId(), GroupID: f.group.ID, Name: "Assignee", Type: model.PropertyFieldTypeUser, ObjectType: model.PropertyFieldObjectTypePost}
		f.withFields(status, tags, notes, unset, assignee)

		postID := model.NewId()
		author := model.NewId()
		assigneeID := model.NewId()
		f.withValues(
			&model.PropertyValue{ID: model.NewId(), TargetID: postID, TargetType: "post", GroupID: f.group.ID, FieldID: status.ID, Value: rawJSON(optDone), UpdatedBy: author, UpdateAt: 42},
			&model.PropertyValue{ID: model.NewId(), TargetID: postID, TargetType: "post", GroupID: f.group.ID, FieldID: tags.ID, Value: rawJSON([]string{tagB, tagA, model.NewId()})},
			&model.PropertyValue{ID: model.NewId(), TargetID: postID, TargetType: "post", GroupID: f.group.ID, FieldID: notes.ID, Value: rawJSON("hello")},
			&model.PropertyValue{ID: model.NewId(), TargetID: postID, TargetType: "post", GroupID: f.group.ID, FieldID: assignee.ID, Value: rawJSON(assigneeID)},
		)

		snapshots, err := f.scs.postPropertyValuesForSync(f.channel.Id, []*model.Post{{Id: postID, ChannelId: f.channel.Id}})

		require.NoError(t, err)
		require.Len(t, snapshots, 1)
		snapshot := snapshots[0]
		assert.Equal(t, postID, snapshot.PostId)
		require.Len(t, snapshot.Values, 5)
		require.NoError(t, snapshot.IsValid())

		got := snapshotValue(t, snapshot, "Status")
		assert.Equal(t, model.PropertyFieldTypeSelect, got.FieldType)
		assert.JSONEq(t, `"Done"`, string(got.Value))
		assert.Equal(t, author, got.UpdatedBy)
		assert.Equal(t, int64(42), got.UpdateAt)

		assert.JSONEq(t, `["beta","alpha"]`, string(snapshotValue(t, snapshot, "Tags").Value))
		assert.JSONEq(t, `"hello"`, string(snapshotValue(t, snapshot, "Notes").Value))
		assert.JSONEq(t, rawJSONString(assigneeID), string(snapshotValue(t, snapshot, "Assignee").Value))
		assert.True(t, snapshotValue(t, snapshot, "Unset").IsCleared())
	})

	t.Run("reads only the post attributes group", func(t *testing.T) {
		f := newPropertySyncFixture(t, true)
		other := model.NewId()
		foreign := textField(other, "Foreign")
		own := textField(f.group.ID, "Own")
		f.withFields(foreign, own)
		f.withValues()

		postID := model.NewId()
		snapshots, err := f.scs.postPropertyValuesForSync(f.channel.Id, []*model.Post{{Id: postID, ChannelId: f.channel.Id}})

		require.NoError(t, err)
		require.Len(t, snapshots, 1)
		require.Len(t, snapshots[0].Values, 1)
		assert.Equal(t, "Own", snapshots[0].Values[0].FieldName)
		f.app.AssertNotCalled(t, "GetPropertyGroup", mock.Anything, model.AccessControlPropertyGroupName)
		f.app.AssertNumberOfCalls(t, "GetPropertyGroup", 1)
	})

	t.Run("skips deleted posts and posts from other channels", func(t *testing.T) {
		f := newPropertySyncFixture(t, true)
		f.withFields(textField(f.group.ID, "Notes"))
		f.withValues()

		live := model.NewId()
		snapshots, err := f.scs.postPropertyValuesForSync(f.channel.Id, []*model.Post{
			{Id: model.NewId(), ChannelId: f.channel.Id, DeleteAt: 5},
			{Id: model.NewId(), ChannelId: model.NewId()},
			{Id: live, ChannelId: f.channel.Id},
		})

		require.NoError(t, err)
		require.Len(t, snapshots, 1)
		assert.Equal(t, live, snapshots[0].PostId)
	})

	t.Run("sends nothing when no field applies", func(t *testing.T) {
		f := newPropertySyncFixture(t, true)
		f.withFields()

		snapshots, err := f.scs.postPropertyValuesForSync(f.channel.Id, []*model.Post{{Id: model.NewId(), ChannelId: f.channel.Id}})

		require.NoError(t, err)
		assert.Empty(t, snapshots)
		f.app.AssertNotCalled(t, "SearchPropertyValues", mock.Anything, mock.Anything, mock.Anything)
	})

	t.Run("sends nothing when the group does not exist", func(t *testing.T) {
		f := newPropertySyncFixture(t, true)
		f.app.ExpectedCalls = nil
		f.app.On("GetPropertyGroup", mock.Anything, model.PostAttributesPropertyGroupName).
			Return((*model.PropertyGroup)(nil), model.NewAppError("test", "id", nil, "", http.StatusNotFound))

		snapshots, err := f.scs.postPropertyValuesForSync(f.channel.Id, []*model.Post{{Id: model.NewId(), ChannelId: f.channel.Id}})

		require.NoError(t, err)
		assert.Empty(t, snapshots)
	})

	t.Run("skips fields that can't be matched or are restricted", func(t *testing.T) {
		f := newPropertySyncFixture(t, true)
		everyone := model.PermissionLevelEveryone
		adminOnly := model.PermissionLevelAdmin

		ok := textField(f.group.ID, "Ok")
		dupA, dupB := textField(f.group.ID, "Dup"), textField(f.group.ID, "Dup")
		masked := textField(f.group.ID, "Masked")
		masked.Permissions = &model.Permissions{Restrictions: &model.Restrictions{Value: model.ReadWrite{Read: everyone}}, Masking: &model.Masking{}}
		restricted := textField(f.group.ID, "Restricted")
		restricted.Permissions = &model.Permissions{Restrictions: &model.Restrictions{Value: model.ReadWrite{Read: adminOnly}}}
		open := textField(f.group.ID, "Open")
		open.Permissions = &model.Permissions{Restrictions: &model.Restrictions{Value: model.ReadWrite{Read: everyone}}}
		deleted := textField(f.group.ID, "Deleted")
		deleted.DeleteAt = 9
		omitted := selectFieldWithOptions(f.group.ID, "Omitted", model.PropertyFieldTypeSelect, nil)
		omitted.Attrs[model.PropertyFieldAttributeOptionsOmitted] = true
		f.withFields(ok, dupA, dupB, masked, restricted, open, deleted, omitted)
		f.withValues()

		snapshots, err := f.scs.postPropertyValuesForSync(f.channel.Id, []*model.Post{{Id: model.NewId(), ChannelId: f.channel.Id}})

		require.NoError(t, err)
		require.Len(t, snapshots, 1)
		names := make([]string, 0)
		for _, v := range snapshots[0].Values {
			names = append(names, v.FieldName)
		}
		assert.ElementsMatch(t, []string{"Ok", "Open"}, names)
	})
}

func rawJSONString(v any) string {
	return string(rawJSON(v))
}

func TestUpsertSyncPostPropertyValues(t *testing.T) {
	setup := func(t *testing.T, ownedByRemote bool) (*propertySyncFixture, *model.Post, *model.User) {
		f := newPropertySyncFixture(t, true)
		author := &model.User{Id: model.NewId(), RemoteId: new(f.remoteID)}
		f.withUser(author)

		post := &model.Post{Id: model.NewId(), ChannelId: f.channel.Id, UserId: author.Id}
		if ownedByRemote {
			post.RemoteId = new(f.remoteID)
		}
		f.posts.On("GetSingle", mock.Anything, post.Id, false).Return(post, nil)
		return f, post, author
	}
	rc := func(f *propertySyncFixture) *model.RemoteCluster {
		return &model.RemoteCluster{RemoteId: f.remoteID, Name: "remote"}
	}
	run := func(f *propertySyncFixture, post *model.Post, values ...*model.SyncPropertyValue) error {
		return f.scs.upsertSyncPostPropertyValues(request.TestContext(t), rc(f), post, f.channel, &model.SyncPostPropertyValues{PostId: post.Id, Values: values})
	}
	captureUpsert := func(f *propertySyncFixture, caller string) *[]*model.PropertyValue {
		var captured []*model.PropertyValue
		f.app.On("UpsertPropertyValues", callerIs(caller), mock.Anything, model.PropertyFieldObjectTypePost, mock.Anything, "").
			Run(func(args mock.Arguments) {
				captured = append(captured, args.Get(1).([]*model.PropertyValue)...)
			}).
			Return(func(_ request.CTX, values []*model.PropertyValue, _, _, _ string) []*model.PropertyValue {
				return values
			}, (*model.AppError)(nil))
		return &captured
	}

	t.Run("maps fields by name and type and options by name", func(t *testing.T) {
		f, post, author := setup(t, true)
		localDone, localTodo := model.NewId(), model.NewId()
		status := selectFieldWithOptions(f.group.ID, "Status", model.PropertyFieldTypeSelect, map[string]string{localDone: "Done", localTodo: "To do"})
		notes := textField(f.group.ID, "Notes")
		f.withFields(status, notes)
		f.withValues()
		captured := captureUpsert(f, author.Id)

		err := run(f, post,
			&model.SyncPropertyValue{FieldName: "Status", FieldType: model.PropertyFieldTypeSelect, Value: rawJSON("Done")},
			&model.SyncPropertyValue{FieldName: "Notes", FieldType: model.PropertyFieldTypeText, Value: rawJSON("hi")},
		)

		require.NoError(t, err)
		require.Len(t, *captured, 2)
		byField := map[string]*model.PropertyValue{}
		for _, v := range *captured {
			byField[v.FieldID] = v
			assert.Equal(t, post.Id, v.TargetID)
			assert.Equal(t, model.PropertyValueTargetTypePost, v.TargetType)
			assert.Equal(t, f.group.ID, v.GroupID)
			assert.Equal(t, author.Id, v.UpdatedBy)
		}
		assert.JSONEq(t, rawJSONString(localDone), string(byField[status.ID].Value))
		assert.JSONEq(t, `"hi"`, string(byField[notes.ID].Value))
	})

	t.Run("skips values whose field name or type has no local match", func(t *testing.T) {
		f, post, _ := setup(t, true)
		f.withFields(textField(f.group.ID, "Notes"))
		f.withValues()

		err := run(f, post,
			&model.SyncPropertyValue{FieldName: "Notes", FieldType: model.PropertyFieldTypeDate, Value: rawJSON("2026-01-01")},
			&model.SyncPropertyValue{FieldName: "Missing", FieldType: model.PropertyFieldTypeText, Value: rawJSON("x")},
		)

		require.NoError(t, err)
		f.app.AssertNotCalled(t, "UpsertPropertyValues", mock.Anything, mock.Anything, mock.Anything, mock.Anything, mock.Anything)
		f.app.AssertNotCalled(t, "DeletePropertyValue", mock.Anything, mock.Anything, mock.Anything)
	})

	t.Run("skips ambiguous local fields", func(t *testing.T) {
		f, post, _ := setup(t, true)
		f.withFields(textField(f.group.ID, "Notes"), textField(f.group.ID, "Notes"))
		f.withValues()

		err := run(f, post, &model.SyncPropertyValue{FieldName: "Notes", FieldType: model.PropertyFieldTypeText, Value: rawJSON("x")})

		require.NoError(t, err)
		f.app.AssertNotCalled(t, "UpsertPropertyValues", mock.Anything, mock.Anything, mock.Anything, mock.Anything, mock.Anything)
	})

	t.Run("skips unmatched option names and keeps matched ones", func(t *testing.T) {
		f, post, author := setup(t, true)
		tagA, tagB := model.NewId(), model.NewId()
		tags := selectFieldWithOptions(f.group.ID, "Tags", model.PropertyFieldTypeMultiselect, map[string]string{tagA: "alpha", tagB: "beta"})
		status := selectFieldWithOptions(f.group.ID, "Status", model.PropertyFieldTypeSelect, map[string]string{model.NewId(): "Done"})
		f.withFields(tags, status)
		f.withValues()
		captured := captureUpsert(f, author.Id)

		err := run(f, post,
			&model.SyncPropertyValue{FieldName: "Tags", FieldType: model.PropertyFieldTypeMultiselect, Value: rawJSON([]string{"beta", "unknown"})},
			&model.SyncPropertyValue{FieldName: "Status", FieldType: model.PropertyFieldTypeSelect, Value: rawJSON("Nope")},
		)

		require.NoError(t, err)
		require.Len(t, *captured, 1)
		assert.Equal(t, tags.ID, (*captured)[0].FieldID)
		assert.JSONEq(t, rawJSONString([]string{tagB}), string((*captured)[0].Value))
	})

	t.Run("does not clear a multiselect when no option name matches", func(t *testing.T) {
		f, post, _ := setup(t, true)
		tags := selectFieldWithOptions(f.group.ID, "Tags", model.PropertyFieldTypeMultiselect, map[string]string{model.NewId(): "alpha"})
		f.withFields(tags)
		f.withValues(&model.PropertyValue{ID: model.NewId(), TargetID: post.Id, TargetType: "post", GroupID: f.group.ID, FieldID: tags.ID, Value: rawJSON([]string{"x"})})

		err := run(f, post, &model.SyncPropertyValue{FieldName: "Tags", FieldType: model.PropertyFieldTypeMultiselect, Value: rawJSON([]string{"unknown"})})

		require.NoError(t, err)
		f.app.AssertNotCalled(t, "UpsertPropertyValues", mock.Anything, mock.Anything, mock.Anything, mock.Anything, mock.Anything)
		f.app.AssertNotCalled(t, "DeletePropertyValue", mock.Anything, mock.Anything, mock.Anything)
	})

	t.Run("keeps only user ids that exist locally", func(t *testing.T) {
		f, post, author := setup(t, true)
		known, unknown := model.NewId(), model.NewId()
		f.withUser(&model.User{Id: known})
		f.withoutUser(unknown)
		owners := &model.PropertyField{ID: model.NewId(), GroupID: f.group.ID, Name: "Owners", Type: model.PropertyFieldTypeMultiuser, ObjectType: model.PropertyFieldObjectTypePost}
		assignee := &model.PropertyField{ID: model.NewId(), GroupID: f.group.ID, Name: "Assignee", Type: model.PropertyFieldTypeUser, ObjectType: model.PropertyFieldObjectTypePost}
		f.withFields(owners, assignee)
		f.withValues()
		captured := captureUpsert(f, author.Id)

		err := run(f, post,
			&model.SyncPropertyValue{FieldName: "Owners", FieldType: model.PropertyFieldTypeMultiuser, Value: rawJSON([]string{known, unknown})},
			&model.SyncPropertyValue{FieldName: "Assignee", FieldType: model.PropertyFieldTypeUser, Value: rawJSON(unknown)},
		)

		require.NoError(t, err)
		require.Len(t, *captured, 1)
		assert.JSONEq(t, rawJSONString([]string{known}), string((*captured)[0].Value))
	})

	t.Run("null clears an existing value", func(t *testing.T) {
		f, post, author := setup(t, true)
		notes := textField(f.group.ID, "Notes")
		unsetAlready := textField(f.group.ID, "Other")
		f.withFields(notes, unsetAlready)
		existing := &model.PropertyValue{ID: model.NewId(), TargetID: post.Id, TargetType: "post", GroupID: f.group.ID, FieldID: notes.ID, Value: rawJSON("old")}
		f.withValues(existing)
		f.app.On("DeletePropertyValue", callerIs(author.Id), f.group.ID, existing.ID).Return((*model.AppError)(nil)).Once()

		err := run(f, post,
			&model.SyncPropertyValue{FieldName: "Notes", FieldType: model.PropertyFieldTypeText, Value: rawJSON(nil)},
			&model.SyncPropertyValue{FieldName: "Other", FieldType: model.PropertyFieldTypeText, Value: rawJSON(nil)},
		)

		require.NoError(t, err)
		f.app.AssertNumberOfCalls(t, "DeletePropertyValue", 1)
		f.app.AssertNotCalled(t, "UpsertPropertyValues", mock.Anything, mock.Anything, mock.Anything, mock.Anything, mock.Anything)
	})

	t.Run("does not write an unchanged value", func(t *testing.T) {
		f, post, _ := setup(t, true)
		notes := textField(f.group.ID, "Notes")
		f.withFields(notes)
		f.withValues(&model.PropertyValue{ID: model.NewId(), TargetID: post.Id, TargetType: "post", GroupID: f.group.ID, FieldID: notes.ID, Value: rawJSON("same")})

		err := run(f, post, &model.SyncPropertyValue{FieldName: "Notes", FieldType: model.PropertyFieldTypeText, Value: rawJSON("same")})

		require.NoError(t, err)
		f.app.AssertNotCalled(t, "UpsertPropertyValues", mock.Anything, mock.Anything, mock.Anything, mock.Anything, mock.Anything)
	})

	t.Run("writes as UpdatedBy when that user belongs to the remote", func(t *testing.T) {
		f, post, _ := setup(t, true)
		editor := &model.User{Id: model.NewId(), RemoteId: new(f.remoteID)}
		f.withUser(editor)
		notes := textField(f.group.ID, "Notes")
		f.withFields(notes)
		f.withValues()
		captured := captureUpsert(f, editor.Id)

		err := run(f, post, &model.SyncPropertyValue{FieldName: "Notes", FieldType: model.PropertyFieldTypeText, Value: rawJSON("x"), UpdatedBy: editor.Id})

		require.NoError(t, err)
		require.Len(t, *captured, 1)
		assert.Equal(t, editor.Id, (*captured)[0].UpdatedBy)
		assert.Equal(t, editor.Id, (*captured)[0].CreatedBy)
	})

	t.Run("falls back to the post author when UpdatedBy is not the remote's", func(t *testing.T) {
		f, post, author := setup(t, true)
		localUser := &model.User{Id: model.NewId()}
		otherRemoteUser := &model.User{Id: model.NewId(), RemoteId: new(model.NewId())}
		missing := model.NewId()
		f.withUser(localUser)
		f.withUser(otherRemoteUser)
		f.withoutUser(missing)
		notes := textField(f.group.ID, "Notes")
		f.withFields(notes)
		f.withValues()
		captured := captureUpsert(f, author.Id)

		for _, updatedBy := range []string{localUser.Id, otherRemoteUser.Id, missing, ""} {
			err := run(f, post, &model.SyncPropertyValue{FieldName: "Notes", FieldType: model.PropertyFieldTypeText, Value: rawJSON("x"), UpdatedBy: updatedBy})
			require.NoError(t, err)
		}

		require.Len(t, *captured, 4)
		for _, v := range *captured {
			assert.Equal(t, author.Id, v.UpdatedBy)
		}
	})

	t.Run("groups writes by caller", func(t *testing.T) {
		f, post, author := setup(t, true)
		editor := &model.User{Id: model.NewId(), RemoteId: new(f.remoteID)}
		f.withUser(editor)
		a, b := textField(f.group.ID, "A"), textField(f.group.ID, "B")
		f.withFields(a, b)
		f.withValues()
		byAuthor := captureUpsert(f, author.Id)
		byEditor := captureUpsert(f, editor.Id)

		err := run(f, post,
			&model.SyncPropertyValue{FieldName: "A", FieldType: model.PropertyFieldTypeText, Value: rawJSON("1"), UpdatedBy: editor.Id},
			&model.SyncPropertyValue{FieldName: "B", FieldType: model.PropertyFieldTypeText, Value: rawJSON("2")},
		)

		require.NoError(t, err)
		require.Len(t, *byEditor, 1)
		assert.Equal(t, a.ID, (*byEditor)[0].FieldID)
		require.Len(t, *byAuthor, 1)
		assert.Equal(t, b.ID, (*byAuthor)[0].FieldID)
	})

	t.Run("ignores a post the remote does not own", func(t *testing.T) {
		f, post, _ := setup(t, false)
		f.withFields(textField(f.group.ID, "Notes"))
		f.withValues()

		err := run(f, post, &model.SyncPropertyValue{FieldName: "Notes", FieldType: model.PropertyFieldTypeText, Value: rawJSON("x")})

		require.NoError(t, err)
		f.app.AssertNotCalled(t, "UpsertPropertyValues", mock.Anything, mock.Anything, mock.Anything, mock.Anything, mock.Anything)
		f.app.AssertNotCalled(t, "DeletePropertyValue", mock.Anything, mock.Anything, mock.Anything)
	})

	t.Run("ignores a post owned by a different remote", func(t *testing.T) {
		f, post, _ := setup(t, false)
		post.RemoteId = new(model.NewId())
		f.withFields(textField(f.group.ID, "Notes"))
		f.withValues()

		err := run(f, post, &model.SyncPropertyValue{FieldName: "Notes", FieldType: model.PropertyFieldTypeText, Value: rawJSON("x")})

		require.NoError(t, err)
		f.app.AssertNotCalled(t, "UpsertPropertyValues", mock.Anything, mock.Anything, mock.Anything, mock.Anything, mock.Anything)
	})

	t.Run("reports a failed write", func(t *testing.T) {
		f, post, author := setup(t, true)
		f.withFields(textField(f.group.ID, "Notes"))
		f.withValues()
		f.app.On("UpsertPropertyValues", callerIs(author.Id), mock.Anything, mock.Anything, mock.Anything, mock.Anything).
			Return(([]*model.PropertyValue)(nil), model.NewAppError("test", "id", nil, "denied", http.StatusForbidden))

		err := run(f, post, &model.SyncPropertyValue{FieldName: "Notes", FieldType: model.PropertyFieldTypeText, Value: rawJSON("x")})

		require.Error(t, err)
	})

	t.Run("rejects an invalid snapshot", func(t *testing.T) {
		f, post, _ := setup(t, true)

		err := run(f, post, &model.SyncPropertyValue{FieldName: "", FieldType: model.PropertyFieldTypeText, Value: rawJSON("x")})

		require.Error(t, err)
		f.app.AssertNotCalled(t, "SearchPropertyFields", mock.Anything, mock.Anything, mock.Anything)
	})
}

func TestProcessSyncMessagePostPropertyValues(t *testing.T) {
	type env struct {
		f        *propertySyncFixture
		post     *model.Post
		author   *model.User
		rc       *model.RemoteCluster
		syncMsg  *model.SyncMsg
		notes    *model.PropertyField
		upserted *[]*model.PropertyValue
	}

	setup := func(t *testing.T, enabled bool) *env {
		f := newPropertySyncFixture(t, enabled)
		f.channel.Type = model.ChannelTypeOpen

		author := &model.User{Id: model.NewId(), RemoteId: new(f.remoteID)}
		f.withUser(author)

		post := &model.Post{Id: model.NewId(), ChannelId: f.channel.Id, UserId: author.Id, Message: "card"}
		// The post is created on first sight, then read back as stored when its values are applied.
		stored := &model.Post{Id: post.Id, ChannelId: f.channel.Id, UserId: author.Id, Message: "card", RemoteId: new(f.remoteID)}
		f.posts.On("GetSingle", mock.Anything, post.Id, true).Return(nil, store.NewErrNotFound("Post", post.Id))
		f.posts.On("GetSingle", mock.Anything, post.Id, false).Return(stored, nil)

		// ProcessSyncMessage reaches the same mocked store.
		channels := &mocks.ChannelStore{}
		channels.On("Get", f.channel.Id, true).Return(f.channel, nil)
		channels.On("GetTeamForChannel", f.channel.Id).Return(&model.Team{Id: f.channel.TeamId}, nil)
		sharedChannels := &mocks.SharedChannelStore{}
		rc := &model.RemoteCluster{RemoteId: f.remoteID, Name: "remote"}
		sharedChannels.On("HasRemote", f.channel.Id, f.remoteID).Return(true, nil)

		mockStore := &mocks.Store{}
		mockStore.On("Channel").Return(channels)
		mockStore.On("SharedChannel").Return(sharedChannels)
		mockStore.On("Post").Return(f.posts)
		mockStore.On("User").Return(f.users)
		f.scs.server.(*MockServerIface).ExpectedCalls = nil
		f.scs.server.(*MockServerIface).On("GetStore").Return(mockStore)
		f.scs.server.(*MockServerIface).On("Log").Return(mlog.CreateConsoleTestLogger(t))
		f.scs.server.(*MockServerIface).On("Config").Return(propertySyncTestConfig(enabled))

		f.app.On("CreatePost", mock.Anything, mock.AnythingOfType("*model.Post"), f.channel, mock.AnythingOfType("model.CreatePostFlags")).
			Return(&model.Post{Id: post.Id, ChannelId: f.channel.Id, UpdateAt: 10}, false, (*model.AppError)(nil))

		notes := textField(f.group.ID, "Notes")
		f.withFields(notes)
		f.withValues()

		e := &env{f: f, post: post, author: author, rc: rc, notes: notes}
		var upserted []*model.PropertyValue
		e.upserted = &upserted
		f.app.On("UpsertPropertyValues", callerIs(author.Id), mock.Anything, model.PropertyFieldObjectTypePost, post.Id, "").
			Run(func(args mock.Arguments) {
				upserted = append(upserted, args.Get(1).([]*model.PropertyValue)...)
			}).
			Return(func(_ request.CTX, values []*model.PropertyValue, _, _, _ string) []*model.PropertyValue {
				return values
			}, (*model.AppError)(nil)).Maybe()

		e.syncMsg = model.NewSyncMsg(f.channel.Id)
		e.syncMsg.Posts = []*model.Post{post}
		e.syncMsg.PostPropertyValues = []*model.SyncPostPropertyValues{{
			PostId: post.Id,
			Values: []*model.SyncPropertyValue{{FieldName: "Notes", FieldType: model.PropertyFieldTypeText, Value: rawJSON("synced")}},
		}}
		return e
	}

	t.Run("applies values after the post is saved when the flag is on", func(t *testing.T) {
		e := setup(t, true)

		resp, err := e.f.scs.ProcessSyncMessage(request.TestContext(t), e.syncMsg, e.rc)

		require.NoError(t, err)
		assert.Empty(t, resp.PostErrors)
		assert.Empty(t, resp.PostPropertyValueErrors)
		require.Len(t, *e.upserted, 1)
		assert.Equal(t, e.notes.ID, (*e.upserted)[0].FieldID)
		assert.JSONEq(t, `"synced"`, string((*e.upserted)[0].Value))
	})

	t.Run("ignores values when the flag is off", func(t *testing.T) {
		e := setup(t, false)

		resp, err := e.f.scs.ProcessSyncMessage(request.TestContext(t), e.syncMsg, e.rc)

		require.NoError(t, err)
		assert.Empty(t, resp.PostErrors)
		assert.Empty(t, resp.PostPropertyValueErrors)
		assert.Empty(t, *e.upserted)
		e.f.app.AssertNotCalled(t, "SearchPropertyFields", mock.Anything, mock.Anything, mock.Anything)
		e.f.app.AssertNotCalled(t, "UpsertPropertyValues", mock.Anything, mock.Anything, mock.Anything, mock.Anything, mock.Anything)
	})

	t.Run("reports a post whose values fail without failing the post", func(t *testing.T) {
		e := setup(t, true)
		e.f.app.ExpectedCalls = filterCalls(e.f.app.ExpectedCalls, "UpsertPropertyValues")
		e.f.app.On("UpsertPropertyValues", mock.Anything, mock.Anything, mock.Anything, mock.Anything, mock.Anything).
			Return(([]*model.PropertyValue)(nil), model.NewAppError("test", "id", nil, "denied", http.StatusForbidden))

		resp, err := e.f.scs.ProcessSyncMessage(request.TestContext(t), e.syncMsg, e.rc)

		require.NoError(t, err)
		assert.Empty(t, resp.PostErrors)
		assert.Equal(t, []string{e.post.Id}, resp.PostPropertyValueErrors)
		assert.Equal(t, int64(10), resp.PostsLastUpdateAt)
	})

	t.Run("applies values of an update with no content change", func(t *testing.T) {
		e := setup(t, true)
		existing := &model.Post{Id: e.post.Id, ChannelId: e.f.channel.Id, UserId: e.author.Id, Message: "card", UpdateAt: 100, RemoteId: new(e.f.remoteID)}
		e.f.posts.ExpectedCalls = nil
		e.f.posts.On("GetSingle", mock.Anything, e.post.Id, true).Return(existing, nil)
		e.f.posts.On("GetSingle", mock.Anything, e.post.Id, false).Return(existing, nil)
		e.post.UpdateAt = 50

		resp, err := e.f.scs.ProcessSyncMessage(request.TestContext(t), e.syncMsg, e.rc)

		require.NoError(t, err)
		assert.Empty(t, resp.PostErrors)
		e.f.app.AssertNotCalled(t, "UpdatePost", mock.Anything, mock.Anything, mock.Anything)
		require.Len(t, *e.upserted, 1)
	})
}

func filterCalls(calls []*mock.Call, method string) []*mock.Call {
	kept := make([]*mock.Call, 0, len(calls))
	for _, c := range calls {
		if c.Method != method {
			kept = append(kept, c)
		}
	}
	return kept
}
