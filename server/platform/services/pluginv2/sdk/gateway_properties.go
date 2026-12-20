// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

package sdk

import (
	"context"
	"encoding/json"
)

// Properties API DTOs & GatewayClient methods (11 pluginapi.PropertyService RPCs).

type PropertyGroup struct {
	ID   string `json:"id"`
	Name string `json:"name"`
}

type PropertyField struct {
	ID         string          `json:"id,omitempty"`
	GroupID    string          `json:"group_id"`
	Name       string          `json:"name"`
	Type       string          `json:"type"`
	AttrsJSON  json.RawMessage `json:"attrs_json,omitempty"`
	TargetID   string          `json:"target_id,omitempty"`
	TargetType string          `json:"target_type,omitempty"`
	ObjectType string          `json:"object_type,omitempty"`
	CreateAt   int64           `json:"create_at,omitempty"`
	UpdateAt   int64           `json:"update_at,omitempty"`
	DeleteAt   int64           `json:"delete_at,omitempty"`
}

type PropertyValue struct {
	ID         string          `json:"id,omitempty"`
	TargetID   string          `json:"target_id"`
	TargetType string          `json:"target_type"`
	GroupID    string          `json:"group_id"`
	FieldID    string          `json:"field_id"`
	ValueJSON  json.RawMessage `json:"value_json,omitempty"`
	CreateAt   int64           `json:"create_at,omitempty"`
	UpdateAt   int64           `json:"update_at,omitempty"`
	DeleteAt   int64           `json:"delete_at,omitempty"`
}

type SearchPropertyFieldsRequest struct {
	GroupID        string   `json:"group_id,omitempty"`
	TargetType     string   `json:"target_type,omitempty"`
	TargetIDs      []string `json:"target_ids,omitempty"`
	ObjectType     string   `json:"object_type,omitempty"`
	IncludeDeleted bool     `json:"include_deleted,omitempty"`
	PerPage        int      `json:"per_page,omitempty"`
	CursorID       string   `json:"cursor_id,omitempty"`
}

type SearchPropertyValuesRequest struct {
	GroupID        string   `json:"group_id,omitempty"`
	TargetType     string   `json:"target_type,omitempty"`
	TargetIDs      []string `json:"target_ids,omitempty"`
	FieldID        string   `json:"field_id,omitempty"`
	IncludeDeleted bool     `json:"include_deleted,omitempty"`
	SinceUpdateAt  int64    `json:"since_update_at,omitempty"`
	PerPage        int      `json:"per_page,omitempty"`
	CursorID       string   `json:"cursor_id,omitempty"`
}

func (c *GatewayClient) GetPropertyGroup(ctx context.Context, name string) (*PropertyGroup, error) {
	var resp PropertyGroup
	err := c.CallRPC(ctx, "GetPropertyGroup", "", map[string]string{"name": name}, &resp)
	return &resp, err
}

func (c *GatewayClient) GetPropertyField(ctx context.Context, groupID, fieldID string) (*PropertyField, error) {
	var resp PropertyField
	err := c.CallRPC(ctx, "GetPropertyField", "", map[string]string{
		"group_id": groupID,
		"field_id": fieldID,
	}, &resp)
	return &resp, err
}

func (c *GatewayClient) CreatePropertyField(ctx context.Context, field *PropertyField) (*PropertyField, error) {
	var resp PropertyField
	err := c.CallRPC(ctx, "CreatePropertyField", "", field, &resp)
	return &resp, err
}

func (c *GatewayClient) UpdatePropertyField(ctx context.Context, field *PropertyField) (*PropertyField, error) {
	var resp PropertyField
	err := c.CallRPC(ctx, "UpdatePropertyField", "", field, &resp)
	return &resp, err
}

func (c *GatewayClient) DeletePropertyField(ctx context.Context, groupID, fieldID string) error {
	return c.CallRPC(ctx, "DeletePropertyField", "", map[string]string{
		"group_id": groupID,
		"field_id": fieldID,
	}, nil)
}

func (c *GatewayClient) SearchPropertyFields(ctx context.Context, req *SearchPropertyFieldsRequest) ([]*PropertyField, error) {
	var resp struct {
		Fields []*PropertyField `json:"fields"`
	}
	err := c.CallRPC(ctx, "SearchPropertyFields", "", req, &resp)
	return resp.Fields, err
}

func (c *GatewayClient) GetPropertyFieldOptions(ctx context.Context, fieldID string) (json.RawMessage, error) {
	var resp struct {
		OptionsJSON json.RawMessage `json:"options_json"`
	}
	err := c.CallRPC(ctx, "GetPropertyFieldOptions", "", map[string]string{"field_id": fieldID}, &resp)
	return resp.OptionsJSON, err
}

func (c *GatewayClient) SearchPropertyValues(ctx context.Context, req *SearchPropertyValuesRequest) ([]*PropertyValue, error) {
	var resp struct {
		Values []*PropertyValue `json:"values"`
	}
	err := c.CallRPC(ctx, "SearchPropertyValues", "", req, &resp)
	return resp.Values, err
}

func (c *GatewayClient) UpsertPropertyValue(ctx context.Context, val *PropertyValue) (*PropertyValue, error) {
	var resp PropertyValue
	err := c.CallRPC(ctx, "UpsertPropertyValue", "", val, &resp)
	return &resp, err
}

func (c *GatewayClient) UpsertPropertyValues(ctx context.Context, vals []*PropertyValue) ([]*PropertyValue, error) {
	var resp struct {
		Values []*PropertyValue `json:"values"`
	}
	err := c.CallRPC(ctx, "UpsertPropertyValues", "", map[string]any{"values": vals}, &resp)
	return resp.Values, err
}

func (c *GatewayClient) DeletePropertyValue(ctx context.Context, groupID, valueID string) error {
	return c.CallRPC(ctx, "DeletePropertyValue", "", map[string]string{
		"group_id": groupID,
		"value_id": valueID,
	}, nil)
}
