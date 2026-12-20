// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

package sharedchannel

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"reflect"
	"slices"
	"strings"

	"github.com/mattermost/mattermost/server/public/model"
	"github.com/mattermost/mattermost/server/public/shared/mlog"
	"github.com/mattermost/mattermost/server/public/shared/request"
)

const propertySyncPageSize = 200

func (scs *Service) postPropertySyncEnabled() bool {
	return scs.server.Config().FeatureFlags.SharedChannelsPostPropertySync
}

// propertySyncContext returns a context that reads and lists properties as a local administrator,
// so a field's options and values are visible whatever the permissions of the posting user.
func propertySyncContext(rctx request.CTX) request.CTX {
	return withPropertyCaller(rctx, model.CallerIDLocalAdmin)
}

func withPropertyCaller(rctx request.CTX, callerID string) request.CTX {
	return rctx.WithContext(model.WithCallerID(rctx.Context(), callerID))
}

func isAppErrorNotFound(appErr *model.AppError) bool {
	return appErr != nil && appErr.StatusCode == http.StatusNotFound
}

// syncFieldKey identifies a field across servers, where field IDs differ.
type syncFieldKey struct {
	name      string
	fieldType model.PropertyFieldType
}

// syncField is a post property field with its options resolved for translation between option IDs
// and names.
type syncField struct {
	field      *model.PropertyField
	idToName   map[string]string
	nameToID   map[string]string
	hasOptions bool
}

// fieldIsSyncable reports whether a field's values may be synced: it is a live post field of the
// group, without masking and without an explicit value read restriction stricter than channel
// membership, and, for option based types, its options are available.
func fieldIsSyncable(field *model.PropertyField, groupID string) bool {
	if field == nil || field.GroupID != groupID || field.DeleteAt != 0 || field.ObjectType != model.PropertyFieldObjectTypePost {
		return false
	}
	if field.Name == "" || !field.Type.IsValid() {
		return false
	}
	if p := field.Permissions; p != nil {
		if p.Masking != nil {
			return false
		}
		if p.Restrictions != nil {
			if tier := p.Restrictions.TierFor(model.PropertyActionValueRead); !model.PermissionLevelMember.AtMostAsPermissiveAs(tier) {
				return false
			}
		}
	}
	return true
}

// newSyncField resolves the options of an option based field. ok is false when the options can't
// be read, which makes the field unsyncable.
func newSyncField(field *model.PropertyField) (*syncField, bool) {
	sf := &syncField{field: field}
	if !model.SyncPropertyValueUsesOptionNames(field.Type) {
		return sf, true
	}
	if model.PropertyFieldOptionsOmitted(field.Attrs) {
		return nil, false
	}

	sf.hasOptions = true
	sf.idToName = map[string]string{}
	sf.nameToID = map[string]string{}
	raw, ok := field.Attrs[model.PropertyFieldAttributeOptions]
	if !ok || raw == nil {
		return sf, true
	}
	encoded, err := json.Marshal(raw)
	if err != nil {
		return nil, false
	}
	var options []struct {
		ID   string `json:"id"`
		Name string `json:"name"`
	}
	if err := json.Unmarshal(encoded, &options); err != nil {
		return nil, false
	}

	ambiguous := map[string]bool{}
	for _, o := range options {
		if o.ID == "" || o.Name == "" {
			continue
		}
		sf.idToName[o.ID] = o.Name
		if _, dup := sf.nameToID[o.Name]; dup {
			ambiguous[o.Name] = true
		}
		sf.nameToID[o.Name] = o.ID
	}
	for name := range ambiguous {
		delete(sf.nameToID, name)
	}
	return sf, true
}

// syncFieldsByKey lists the fields that apply to channel and are syncable, keyed by name and type.
// A key shared by more than one field is dropped, since it can't be matched unambiguously.
func (scs *Service) syncFieldsByKey(rctx request.CTX, channel *model.Channel, group *model.PropertyGroup) (map[syncFieldKey]*syncField, error) {
	opts := model.PropertyFieldSearchOpts{
		GroupID:     group.ID,
		ObjectTypes: []string{model.PropertyFieldObjectTypePost},
		ChannelID:   channel.Id,
		TeamID:      channel.TeamId,
		PerPage:     propertySyncPageSize,
	}

	var fields []*model.PropertyField
	for {
		page, appErr := scs.app.SearchPropertyFields(rctx, group.ID, opts)
		if appErr != nil {
			return nil, fmt.Errorf("cannot search post property fields: %w", appErr)
		}
		fields = append(fields, page...)
		if len(page) < opts.PerPage {
			break
		}
		last := page[len(page)-1]
		opts.Cursor = model.PropertyFieldSearchCursor{PropertyFieldID: last.ID, CreateAt: last.CreateAt}
	}

	counts := map[syncFieldKey]int{}
	byKey := map[syncFieldKey]*syncField{}
	for _, field := range fields {
		if !fieldIsSyncable(field, group.ID) {
			continue
		}
		sf, ok := newSyncField(field)
		if !ok {
			scs.server.Log().Log(mlog.LvlSharedChannelServiceDebug, "Skipping post property field for sync, options unavailable",
				mlog.String("channel_id", channel.Id),
				mlog.String("field_id", field.ID),
			)
			continue
		}
		key := syncFieldKey{name: field.Name, fieldType: field.Type}
		counts[key]++
		byKey[key] = sf
	}
	for key, n := range counts {
		if n > 1 {
			delete(byKey, key)
			scs.server.Log().Log(mlog.LvlSharedChannelServiceDebug, "Skipping post property fields for sync, name and type are ambiguous",
				mlog.String("channel_id", channel.Id),
				mlog.String("field_name", key.name),
			)
		}
	}
	return byKey, nil
}

func (scs *Service) postAttributesGroup(rctx request.CTX) (*model.PropertyGroup, error) {
	group, appErr := scs.app.GetPropertyGroup(rctx, model.PostAttributesPropertyGroupName)
	if appErr != nil {
		if isAppErrorNotFound(appErr) {
			return nil, nil
		}
		return nil, fmt.Errorf("cannot get post attributes property group: %w", appErr)
	}
	return group, nil
}

// searchPostPropertyValues returns the live values of posts in a group.
func (scs *Service) searchPostPropertyValues(rctx request.CTX, groupID string, postIDs []string) ([]*model.PropertyValue, error) {
	opts := model.PropertyValueSearchOpts{
		GroupID:    groupID,
		TargetType: model.PropertyValueTargetTypePost,
		TargetIDs:  postIDs,
		PerPage:    propertySyncPageSize,
	}

	var values []*model.PropertyValue
	for {
		page, appErr := scs.app.SearchPropertyValues(rctx, groupID, opts)
		if appErr != nil {
			return nil, fmt.Errorf("cannot search post property values: %w", appErr)
		}
		values = append(values, page...)
		if len(page) < opts.PerPage {
			return values, nil
		}
		last := page[len(page)-1]
		opts.Cursor = model.PropertyValueSearchCursor{PropertyValueID: last.ID, CreateAt: last.CreateAt}
	}
}

// postPropertyValuesForSync builds a snapshot of the syncable post property values of each post
// that is not deleted. Every syncable field that applies to the channel is in the snapshot, with a
// null value when the post has none, so that clearing a value syncs too. Only the post_attributes
// group is read.
func (scs *Service) postPropertyValuesForSync(channelID string, posts []*model.Post) ([]*model.SyncPostPropertyValues, error) {
	if !scs.postPropertySyncEnabled() || len(posts) == 0 {
		return nil, nil
	}

	rctx := propertySyncContext(request.EmptyContext(scs.server.Log()))

	group, err := scs.postAttributesGroup(rctx)
	if err != nil || group == nil {
		return nil, err
	}

	channel, err := scs.server.GetStore().Channel().Get(channelID, true)
	if err != nil {
		return nil, fmt.Errorf("cannot get channel for post property sync: %w", err)
	}

	fields, err := scs.syncFieldsByKey(rctx, channel, group)
	if err != nil {
		return nil, err
	}
	if len(fields) == 0 {
		return nil, nil
	}

	sorted := make([]*syncField, 0, len(fields))
	for _, sf := range fields {
		sorted = append(sorted, sf)
	}
	slices.SortFunc(sorted, func(a, b *syncField) int {
		if c := strings.Compare(a.field.Name, b.field.Name); c != 0 {
			return c
		}
		return strings.Compare(a.field.ID, b.field.ID)
	})
	if len(sorted) > model.SyncPostPropertyValuesMaxValues {
		sorted = sorted[:model.SyncPostPropertyValuesMaxValues]
	}

	postIDs := make([]string, 0, len(posts))
	for _, post := range posts {
		if post != nil && post.DeleteAt == 0 && post.ChannelId == channelID {
			postIDs = append(postIDs, post.Id)
		}
	}
	if len(postIDs) == 0 {
		return nil, nil
	}

	values, err := scs.searchPostPropertyValues(rctx, group.ID, postIDs)
	if err != nil {
		return nil, err
	}
	type valueKey struct{ postID, fieldID string }
	valueByKey := make(map[valueKey]*model.PropertyValue, len(values))
	for _, v := range values {
		valueByKey[valueKey{v.TargetID, v.FieldID}] = v
	}

	snapshots := make([]*model.SyncPostPropertyValues, 0, len(postIDs))
	for _, postID := range postIDs {
		snapshot := &model.SyncPostPropertyValues{PostId: postID, Values: make([]*model.SyncPropertyValue, 0, len(sorted))}
		for _, sf := range sorted {
			sv := &model.SyncPropertyValue{
				FieldName: sf.field.Name,
				FieldType: sf.field.Type,
				Value:     json.RawMessage("null"),
			}
			if v := valueByKey[valueKey{postID, sf.field.ID}]; v != nil {
				if portable, ok := sf.toPortable(v.Value); ok {
					sv.Value = portable
					sv.UpdateAt = v.UpdateAt
					if model.IsValidId(v.UpdatedBy) {
						sv.UpdatedBy = v.UpdatedBy
					}
				}
			}
			snapshot.Values = append(snapshot.Values, sv)
		}
		snapshots = append(snapshots, snapshot)
	}
	return snapshots, nil
}

// toPortable converts a stored value to its cross-server form. ok is false, and the value is to be
// treated as unset, when nothing of it can be expressed.
func (sf *syncField) toPortable(raw json.RawMessage) (json.RawMessage, bool) {
	if model.IsEmptyPropertyValue(raw) {
		return nil, false
	}
	if !sf.hasOptions {
		return raw, true
	}

	switch sf.field.Type {
	case model.PropertyFieldTypeSelect, model.PropertyFieldTypeRank:
		var id string
		if err := json.Unmarshal(raw, &id); err != nil {
			return nil, false
		}
		name, ok := sf.idToName[id]
		if !ok {
			return nil, false
		}
		out, err := json.Marshal(name)
		return out, err == nil
	default:
		var ids []string
		if err := json.Unmarshal(raw, &ids); err != nil {
			return nil, false
		}
		names := make([]string, 0, len(ids))
		for _, id := range ids {
			if name, ok := sf.idToName[id]; ok {
				names = append(names, name)
			}
		}
		if len(names) == 0 {
			return nil, false
		}
		out, err := json.Marshal(names)
		return out, err == nil
	}
}

// fromPortable converts a received value to the stored form of this server's field. skip is true
// when nothing of a set value maps to this server, which leaves the field as it is rather than
// clearing it.
func (sf *syncField) fromPortable(raw json.RawMessage, userExists func(id string) bool) (value json.RawMessage, skip bool) {
	switch {
	case sf.hasOptions:
		return sf.optionNamesToIDs(raw)
	case model.SyncPropertyValueUsesUserIDs(sf.field.Type):
		return filterUserIDs(sf.field.Type, raw, userExists)
	default:
		return raw, false
	}
}

func (sf *syncField) optionNamesToIDs(raw json.RawMessage) (json.RawMessage, bool) {
	switch sf.field.Type {
	case model.PropertyFieldTypeSelect, model.PropertyFieldTypeRank:
		var name string
		if err := json.Unmarshal(raw, &name); err != nil {
			return nil, true
		}
		id, ok := sf.nameToID[name]
		if !ok {
			return nil, true
		}
		out, err := json.Marshal(id)
		return out, err != nil
	default:
		var names []string
		if err := json.Unmarshal(raw, &names); err != nil {
			return nil, true
		}
		ids := make([]string, 0, len(names))
		for _, name := range names {
			if id, ok := sf.nameToID[name]; ok {
				ids = append(ids, id)
			}
		}
		if len(ids) == 0 {
			return nil, true
		}
		out, err := json.Marshal(ids)
		return out, err != nil
	}
}

func filterUserIDs(fieldType model.PropertyFieldType, raw json.RawMessage, userExists func(id string) bool) (json.RawMessage, bool) {
	if fieldType == model.PropertyFieldTypeUser {
		var id string
		if err := json.Unmarshal(raw, &id); err != nil || id == "" || !userExists(id) {
			return nil, true
		}
		return raw, false
	}

	var ids []string
	if err := json.Unmarshal(raw, &ids); err != nil {
		return nil, true
	}
	kept := make([]string, 0, len(ids))
	for _, id := range ids {
		if userExists(id) {
			kept = append(kept, id)
		}
	}
	if len(kept) == 0 {
		return nil, true
	}
	out, err := json.Marshal(kept)
	return out, err != nil
}

// upsertSyncPostPropertyValues applies a snapshot of post property values received from a remote
// to the matching post. Fields and options are matched by name and type to this server's fields
// for the channel; nothing is created. Each value is written as the user who set it on the remote,
// or the post author when that user is not one of the remote's, so this server's field permissions
// apply to the remote's users as to local ones.
func (scs *Service) upsertSyncPostPropertyValues(rctx request.CTX, rc *model.RemoteCluster, post *model.Post, targetChannel *model.Channel, snapshot *model.SyncPostPropertyValues) error {
	if err := snapshot.IsValid(); err != nil {
		return fmt.Errorf("invalid post property values: %w", err)
	}
	if post.Id != snapshot.PostId || post.ChannelId != targetChannel.Id || post.DeleteAt != 0 {
		return nil
	}

	// Read the owner back instead of trusting the post as returned by the update, which may not carry it.
	stored, err := scs.server.GetStore().Post().GetSingle(rctx, post.Id, false)
	if err != nil {
		return fmt.Errorf("cannot fetch post for property values: %w", err)
	}
	if stored.GetRemoteID() != rc.RemoteId {
		scs.server.Log().Log(mlog.LvlSharedChannelServiceDebug, "Ignoring post property values for post not owned by remote",
			mlog.String("post_id", post.Id),
			mlog.String("remote_id", rc.RemoteId),
		)
		return nil
	}

	adminCtx := propertySyncContext(rctx)
	group, err := scs.postAttributesGroup(adminCtx)
	if err != nil || group == nil {
		return err
	}
	fields, err := scs.syncFieldsByKey(adminCtx, targetChannel, group)
	if err != nil {
		return err
	}
	if len(fields) == 0 {
		return nil
	}

	existing, err := scs.searchPostPropertyValues(adminCtx, group.ID, []string{post.Id})
	if err != nil {
		return err
	}
	existingByField := make(map[string]*model.PropertyValue, len(existing))
	for _, v := range existing {
		existingByField[v.FieldID] = v
	}

	users := map[string]*model.User{}
	lookupUser := func(id string) *model.User {
		if u, ok := users[id]; ok {
			return u
		}
		u, err := scs.server.GetStore().User().Get(adminCtx, id)
		if err != nil {
			u = nil
		}
		users[id] = u
		return u
	}
	userExists := func(id string) bool { return lookupUser(id) != nil }
	callerFor := func(sv *model.SyncPropertyValue) string {
		if sv.UpdatedBy != "" {
			if u := lookupUser(sv.UpdatedBy); u != nil && u.GetRemoteID() == rc.RemoteId {
				return u.Id
			}
		}
		return stored.UserId
	}

	type write struct {
		upserts []*model.PropertyValue
		deletes []*model.PropertyValue
	}
	writes := map[string]*write{}
	writeFor := func(callerID string) *write {
		w := writes[callerID]
		if w == nil {
			w = &write{}
			writes[callerID] = w
		}
		return w
	}

	seen := map[syncFieldKey]bool{}
	for _, sv := range snapshot.Values {
		key := syncFieldKey{name: sv.FieldName, fieldType: sv.FieldType}
		sf := fields[key]
		if sf == nil || seen[key] {
			scs.server.Log().Log(mlog.LvlSharedChannelServiceDebug, "Skipping synced post property value without a matching field",
				mlog.String("post_id", post.Id),
				mlog.String("field_name", sv.FieldName),
			)
			continue
		}
		seen[key] = true

		current := existingByField[sf.field.ID]
		callerID := callerFor(sv)

		if sv.IsCleared() {
			if current != nil && !model.IsEmptyPropertyValue(current.Value) {
				w := writeFor(callerID)
				w.deletes = append(w.deletes, current)
			}
			continue
		}

		value, skip := sf.fromPortable(sv.Value, userExists)
		if skip {
			scs.server.Log().Log(mlog.LvlSharedChannelServiceDebug, "Skipping synced post property value that does not map to local options or users",
				mlog.String("post_id", post.Id),
				mlog.String("field_name", sv.FieldName),
			)
			continue
		}
		if current != nil && propertyValuesEqual(current.Value, value) {
			continue
		}

		w := writeFor(callerID)
		w.upserts = append(w.upserts, &model.PropertyValue{
			TargetID:   post.Id,
			TargetType: model.PropertyValueTargetTypePost,
			GroupID:    group.ID,
			FieldID:    sf.field.ID,
			Value:      value,
			CreatedBy:  callerID,
			UpdatedBy:  callerID,
		})
	}

	var errs []error
	callers := make([]string, 0, len(writes))
	for callerID := range writes {
		callers = append(callers, callerID)
	}
	slices.Sort(callers)
	for _, callerID := range callers {
		w := writes[callerID]
		callerCtx := withPropertyCaller(rctx, callerID)
		if err := scs.upsertPostPropertyValuesAs(callerCtx, callerID, post.Id, w.upserts); err != nil {
			errs = append(errs, err)
		}
		for _, v := range w.deletes {
			if appErr := scs.app.DeletePropertyValue(callerCtx, group.ID, v.ID); appErr != nil {
				errs = append(errs, fmt.Errorf("cannot delete post property value as %s: %w", callerID, appErr))
			}
		}
	}
	return errors.Join(errs...)
}

// upsertPostPropertyValuesAs writes values as the caller on the context. A refused batch is written
// again value by value, so one field the caller may not set doesn't keep the others from syncing.
func (scs *Service) upsertPostPropertyValuesAs(callerCtx request.CTX, callerID, postID string, values []*model.PropertyValue) error {
	if len(values) == 0 {
		return nil
	}

	_, appErr := scs.app.UpsertPropertyValues(callerCtx, values, model.PropertyFieldObjectTypePost, postID, "")
	if appErr == nil {
		return nil
	}
	if len(values) == 1 {
		return fmt.Errorf("cannot upsert post property values as %s: %w", callerID, appErr)
	}

	var errs []error
	for _, v := range values {
		if _, appErr := scs.app.UpsertPropertyValues(callerCtx, []*model.PropertyValue{v}, model.PropertyFieldObjectTypePost, postID, ""); appErr != nil {
			errs = append(errs, fmt.Errorf("cannot upsert post property value as %s: %w", callerID, appErr))
		}
	}
	return errors.Join(errs...)
}

// propertyValuesEqual compares two values by their JSON content.
func propertyValuesEqual(a, b json.RawMessage) bool {
	if bytes.Equal(a, b) {
		return true
	}
	var av, bv any
	if json.Unmarshal(a, &av) != nil || json.Unmarshal(b, &bv) != nil {
		return false
	}
	return reflect.DeepEqual(av, bv)
}
