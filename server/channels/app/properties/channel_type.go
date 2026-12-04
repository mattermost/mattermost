// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

package properties

import (
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"net/http"

	"github.com/mattermost/mattermost/server/public/model"
	"github.com/mattermost/mattermost/server/public/shared/request"
	"github.com/mattermost/mattermost/server/v8/channels/store"
)

// The methods in this file maintain the channel type attribute, the system-level select field named
// "type" in the access_control group, and the values of it that mark a channel as a space. They
// reach the field and its values without going through the property hooks, for the same reason as
// EnsureImportMarkerField:
//
//   - The attribute is locked to every user, system administrators included, and to every plugin
//     but Boards, so that no one can change what a channel is. Core is not a plugin and holds no
//     grant on a field that Boards created first, so only the service itself can add the space
//     option to it.
//   - The access_control group's hooks require an Enterprise license, and a space must work without
//     one.
//
// The bypass is confined to this one field and to the values of it that these methods name.

// ErrChannelTypeFieldUnusable is returned when the channel type attribute exists but cannot hold
// the space option, because it is not a select field or its options cannot be read. It is not
// repaired by retyping the field, since a change of type clears the values of the field.
var ErrChannelTypeFieldUnusable = errors.New("the channel type attribute cannot hold the space option")

const channelTypeValuePageSize = 200

// ChannelTypeField is the channel type attribute and the ID of its space option.
type ChannelTypeField struct {
	GroupID       string
	FieldID       string
	SpaceOptionID string
}

// FindChannelTypeField returns the channel type attribute, or nil when it does not exist or has no
// space option yet. It never changes anything.
func (ps *PropertyService) FindChannelTypeField(rctx request.CTX) (*ChannelTypeField, error) {
	group, err := ps.Group(model.AccessControlPropertyGroupName)
	if err != nil {
		return nil, fmt.Errorf("FindChannelTypeField: %w", err)
	}

	field, err := ps.getPropertyFieldByNameForObjectType(store.RequestContextWithMaster(rctx), group.ID, "", model.PropertyFieldObjectTypeChannel, model.ChannelTypeFieldName)
	if err != nil {
		if store.IsErrNotFound(err) {
			return nil, nil
		}
		return nil, fmt.Errorf("FindChannelTypeField: %w", err)
	}

	optionID, _, err := channelTypeOptionID(field, model.ChannelTypeOptionSpace)
	if err != nil {
		return nil, fmt.Errorf("FindChannelTypeField: %w", err)
	}
	if optionID == "" {
		return nil, nil
	}
	return &ChannelTypeField{GroupID: group.ID, FieldID: field.ID, SpaceOptionID: optionID}, nil
}

// EnsureChannelTypeField returns the channel type attribute with its space option, creating or
// repairing the field first when needed.
//
// A field that does not exist is created in the shape the Boards plugin expects, with the board and
// space options. A field that exists, because Boards created it first, gets the space option added
// and nothing else changes: its options, grants and masking are kept as they are. A field that is
// not a select field is never retyped; ErrChannelTypeFieldUnusable is returned instead.
func (ps *PropertyService) EnsureChannelTypeField(rctx request.CTX) (*ChannelTypeField, error) {
	group, err := ps.Group(model.AccessControlPropertyGroupName)
	if err != nil {
		return nil, fmt.Errorf("EnsureChannelTypeField: %w", err)
	}

	masterCtx := store.RequestContextWithMaster(rctx)

	// Two attempts: another node, or Boards, may create the field between this one's read and write.
	for range 2 {
		field, err := ps.getPropertyFieldByNameForObjectType(masterCtx, group.ID, "", model.PropertyFieldObjectTypeChannel, model.ChannelTypeFieldName)
		if err != nil {
			if !store.IsErrNotFound(err) {
				return nil, fmt.Errorf("EnsureChannelTypeField: failed to get field: %w", err)
			}

			created, createErr := ps.createPropertyField(rctx, model.NewChannelTypeField(group.ID), false, true)
			if createErr != nil {
				if isFieldCreateConflict(createErr) {
					continue
				}
				return nil, fmt.Errorf("EnsureChannelTypeField: failed to create field: %w", createErr)
			}
			field = created
		}

		optionID, options, err := channelTypeOptionID(field, model.ChannelTypeOptionSpace)
		if err != nil {
			return nil, fmt.Errorf("EnsureChannelTypeField: %w", err)
		}
		if optionID == "" {
			option := model.NewChannelTypeFieldOption(model.ChannelTypeOptionSpace)
			updated := *field
			updated.Attrs = make(model.StringInterface, len(field.Attrs)+1)
			maps.Copy(updated.Attrs, field.Attrs)
			kept := make([]any, 0, len(options)+1)
			for _, existing := range options {
				kept = append(kept, existing)
			}
			updated.Attrs[model.PropertyFieldAttributeOptions] = append(kept, option)

			_, _, _, updateErr := ps.updatePropertyFieldsIfUnchanged(rctx, group.ID, []*model.PropertyField{&updated}, map[string]int64{field.ID: field.UpdateAt})
			if updateErr != nil {
				if _, ok := errors.AsType[*store.ErrConflict](updateErr); ok {
					continue
				}
				return nil, fmt.Errorf("EnsureChannelTypeField: failed to add the space option: %w", updateErr)
			}
			optionID, _ = option["id"].(string)
		}

		return &ChannelTypeField{GroupID: group.ID, FieldID: field.ID, SpaceOptionID: optionID}, nil
	}

	return nil, fmt.Errorf("EnsureChannelTypeField: the field changed concurrently and could not be settled")
}

// isFieldCreateConflict reports whether a failed create means that the field exists already.
func isFieldCreateConflict(err error) bool {
	if _, ok := errors.AsType[*store.ErrConflict](err); ok {
		return true
	}
	if _, ok := errors.AsType[*store.ErrUniqueConstraint](err); ok {
		return true
	}
	if appErr, ok := errors.AsType[*model.AppError](err); ok {
		return appErr.StatusCode == http.StatusConflict
	}
	return false
}

// channelTypeOptionID returns the ID of the option of the field with the given name, or "" when
// the field has none, together with the options as stored. A field that is not a select field, or
// whose options are withheld or unreadable, is ErrChannelTypeFieldUnusable.
func channelTypeOptionID(field *model.PropertyField, name string) (string, []map[string]any, error) {
	if field.Type != model.PropertyFieldTypeSelect {
		return "", nil, fmt.Errorf("%w: it is a %s field", ErrChannelTypeFieldUnusable, field.Type)
	}
	if model.PropertyFieldOptionsOmitted(field.Attrs) {
		return "", nil, fmt.Errorf("%w: its options are not available", ErrChannelTypeFieldUnusable)
	}

	var options []map[string]any
	if raw, ok := field.Attrs[model.PropertyFieldAttributeOptions]; ok && raw != nil {
		encoded, err := json.Marshal(raw)
		if err != nil {
			return "", nil, fmt.Errorf("%w: %w", ErrChannelTypeFieldUnusable, err)
		}
		if err := json.Unmarshal(encoded, &options); err != nil {
			return "", nil, fmt.Errorf("%w: %w", ErrChannelTypeFieldUnusable, err)
		}
	}

	for _, option := range options {
		if optionName, _ := option["name"].(string); optionName == name {
			id, _ := option["id"].(string)
			return id, options, nil
		}
	}
	return "", options, nil
}

// SetChannelTypeValue marks the channel with the option of the channel type attribute, replacing
// any other type it has. userID is recorded as the author and may be empty.
func (ps *PropertyService) SetChannelTypeValue(rctx request.CTX, field *ChannelTypeField, channelID, optionID, userID string) error {
	raw, err := json.Marshal(optionID)
	if err != nil {
		return fmt.Errorf("SetChannelTypeValue: %w", err)
	}
	if _, err := ps.upsertPropertyValue(rctx, &model.PropertyValue{
		GroupID:    field.GroupID,
		FieldID:    field.FieldID,
		TargetType: model.PropertyValueTargetTypeChannel,
		TargetID:   channelID,
		Value:      raw,
		CreatedBy:  userID,
		UpdatedBy:  userID,
	}); err != nil {
		return fmt.Errorf("SetChannelTypeValue: %w", err)
	}
	return nil
}

// ClearChannelTypeValue removes the type of the channel.
func (ps *PropertyService) ClearChannelTypeValue(rctx request.CTX, field *ChannelTypeField, channelID string) error {
	values, err := ps.searchPropertyValues(store.RequestContextWithMaster(rctx), field.GroupID, model.PropertyValueSearchOpts{
		FieldID:    field.FieldID,
		TargetType: model.PropertyValueTargetTypeChannel,
		TargetIDs:  []string{channelID},
		PerPage:    10,
	})
	if err != nil {
		return fmt.Errorf("ClearChannelTypeValue: %w", err)
	}
	for _, value := range values {
		if err := ps.deletePropertyValue(field.GroupID, value.ID); err != nil {
			return fmt.Errorf("ClearChannelTypeValue: %w", err)
		}
	}
	return nil
}

// ChannelIDsWithChannelType returns the IDs of every channel marked with the option of the channel
// type attribute. It reads from the primary database so that a channel marked a moment ago is not
// missed.
func (ps *PropertyService) ChannelIDsWithChannelType(rctx request.CTX, field *ChannelTypeField, optionID string) ([]string, error) {
	raw, err := json.Marshal(optionID)
	if err != nil {
		return nil, fmt.Errorf("ChannelIDsWithChannelType: %w", err)
	}

	masterCtx := store.RequestContextWithMaster(rctx)
	var channelIDs []string
	var cursor model.PropertyValueSearchCursor
	for {
		values, err := ps.searchPropertyValues(masterCtx, field.GroupID, model.PropertyValueSearchOpts{
			FieldID:    field.FieldID,
			TargetType: model.PropertyValueTargetTypeChannel,
			Value:      raw,
			Cursor:     cursor,
			PerPage:    channelTypeValuePageSize,
		})
		if err != nil {
			return nil, fmt.Errorf("ChannelIDsWithChannelType: %w", err)
		}
		for _, value := range values {
			channelIDs = append(channelIDs, value.TargetID)
		}
		if len(values) < channelTypeValuePageSize {
			return channelIDs, nil
		}
		last := values[len(values)-1]
		cursor = model.PropertyValueSearchCursor{PropertyValueID: last.ID, CreateAt: last.CreateAt}
	}
}
