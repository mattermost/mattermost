// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

package gateway

import (
	"context"
	"encoding/json"
	"errors"
)

// ErrPropertiesNotConfigured is returned when a backend does not implement V2PropertyBackend.
var ErrPropertiesNotConfigured = errors.New("gateway/v2: property service not configured")

type V2PropertyGroup struct {
	ID   string `json:"id"`
	Name string `json:"name"`
}

type V2PropertyField struct {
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

type V2PropertyValue struct {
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

type V2GetPropertyGroupRequest struct {
	Name string `json:"name"`
}

type V2GetPropertyFieldRequest struct {
	GroupID string `json:"group_id"`
	FieldID string `json:"field_id"`
}

type V2DeletePropertyFieldRequest struct {
	GroupID string `json:"group_id"`
	FieldID string `json:"field_id"`
}

type V2SearchPropertyFieldsRequest struct {
	GroupID        string   `json:"group_id,omitempty"`
	TargetType     string   `json:"target_type,omitempty"`
	TargetIDs      []string `json:"target_ids,omitempty"`
	ObjectType     string   `json:"object_type,omitempty"`
	IncludeDeleted bool     `json:"include_deleted,omitempty"`
	PerPage        int      `json:"per_page,omitempty"`
	CursorID       string   `json:"cursor_id,omitempty"`
}

type V2PropertyFieldsListResponse struct {
	Fields []*V2PropertyField `json:"fields"`
}

type V2GetPropertyFieldOptionsRequest struct {
	FieldID string `json:"field_id"`
}

type V2PropertyFieldOptionsResponse struct {
	OptionsJSON json.RawMessage `json:"options_json"`
}

type V2SearchPropertyValuesRequest struct {
	GroupID        string   `json:"group_id,omitempty"`
	TargetType     string   `json:"target_type,omitempty"`
	TargetIDs      []string `json:"target_ids,omitempty"`
	FieldID        string   `json:"field_id,omitempty"`
	IncludeDeleted bool     `json:"include_deleted,omitempty"`
	SinceUpdateAt  int64    `json:"since_update_at,omitempty"`
	PerPage        int      `json:"per_page,omitempty"`
	CursorID       string   `json:"cursor_id,omitempty"`
}

type V2PropertyValuesListResponse struct {
	Values []*V2PropertyValue `json:"values"`
}

type V2UpsertPropertyValuesRequest struct {
	Values []*V2PropertyValue `json:"values"`
}

type V2DeletePropertyValueRequest struct {
	GroupID string `json:"group_id"`
	ValueID string `json:"value_id"`
}

// V2PropertyBackend is an optional interface implemented by Core backends supporting
// the 11 pluginapi.PropertyService methods over CoreGatewayService v2.
type V2PropertyBackend interface {
	GetPropertyGroup(ctx context.Context, pluginID string, req *V2GetPropertyGroupRequest) (*V2PropertyGroup, error)
	GetPropertyField(ctx context.Context, pluginID string, req *V2GetPropertyFieldRequest) (*V2PropertyField, error)
	CreatePropertyField(ctx context.Context, pluginID string, field *V2PropertyField) (*V2PropertyField, error)
	UpdatePropertyField(ctx context.Context, pluginID string, field *V2PropertyField) (*V2PropertyField, error)
	DeletePropertyField(ctx context.Context, pluginID string, req *V2DeletePropertyFieldRequest) error
	SearchPropertyFields(ctx context.Context, pluginID string, req *V2SearchPropertyFieldsRequest) (*V2PropertyFieldsListResponse, error)
	GetPropertyFieldOptions(ctx context.Context, pluginID string, req *V2GetPropertyFieldOptionsRequest) (*V2PropertyFieldOptionsResponse, error)
	SearchPropertyValues(ctx context.Context, pluginID string, req *V2SearchPropertyValuesRequest) (*V2PropertyValuesListResponse, error)
	UpsertPropertyValue(ctx context.Context, pluginID string, val *V2PropertyValue) (*V2PropertyValue, error)
	UpsertPropertyValues(ctx context.Context, pluginID string, req *V2UpsertPropertyValuesRequest) (*V2PropertyValuesListResponse, error)
	DeletePropertyValue(ctx context.Context, pluginID string, req *V2DeletePropertyValueRequest) error
}

func dispatchV2PropertyRPC(ctx context.Context, b any, pluginID, rpcName string, payload []byte) ([]byte, bool, error) {
	switch rpcName {
	case "GetPropertyGroup", "GetPropertyField", "CreatePropertyField", "UpdatePropertyField",
		"DeletePropertyField", "SearchPropertyFields", "GetPropertyFieldOptions",
		"SearchPropertyValues", "UpsertPropertyValue", "UpsertPropertyValues", "DeletePropertyValue":
	default:
		return nil, false, nil
	}

	pb, ok := b.(V2PropertyBackend)
	if !ok {
		return nil, true, ErrPropertiesNotConfigured
	}

	switch rpcName {
	case "GetPropertyGroup":
		var req V2GetPropertyGroupRequest
		if err := json.Unmarshal(payload, &req); err != nil {
			return nil, true, err
		}
		resp, err := pb.GetPropertyGroup(ctx, pluginID, &req)
		out, mErr := marshalV2Resp(resp, err)
		return out, true, mErr
	case "GetPropertyField":
		var req V2GetPropertyFieldRequest
		if err := json.Unmarshal(payload, &req); err != nil {
			return nil, true, err
		}
		resp, err := pb.GetPropertyField(ctx, pluginID, &req)
		out, mErr := marshalV2Resp(resp, err)
		return out, true, mErr
	case "CreatePropertyField":
		var field V2PropertyField
		if err := json.Unmarshal(payload, &field); err != nil {
			return nil, true, err
		}
		resp, err := pb.CreatePropertyField(ctx, pluginID, &field)
		out, mErr := marshalV2Resp(resp, err)
		return out, true, mErr
	case "UpdatePropertyField":
		var field V2PropertyField
		if err := json.Unmarshal(payload, &field); err != nil {
			return nil, true, err
		}
		resp, err := pb.UpdatePropertyField(ctx, pluginID, &field)
		out, mErr := marshalV2Resp(resp, err)
		return out, true, mErr
	case "DeletePropertyField":
		var req V2DeletePropertyFieldRequest
		if err := json.Unmarshal(payload, &req); err != nil {
			return nil, true, err
		}
		return nil, true, pb.DeletePropertyField(ctx, pluginID, &req)
	case "SearchPropertyFields":
		var req V2SearchPropertyFieldsRequest
		if len(payload) > 0 {
			if err := json.Unmarshal(payload, &req); err != nil {
				return nil, true, err
			}
		}
		resp, err := pb.SearchPropertyFields(ctx, pluginID, &req)
		out, mErr := marshalV2Resp(resp, err)
		return out, true, mErr
	case "GetPropertyFieldOptions":
		var req V2GetPropertyFieldOptionsRequest
		if err := json.Unmarshal(payload, &req); err != nil {
			return nil, true, err
		}
		resp, err := pb.GetPropertyFieldOptions(ctx, pluginID, &req)
		out, mErr := marshalV2Resp(resp, err)
		return out, true, mErr
	case "SearchPropertyValues":
		var req V2SearchPropertyValuesRequest
		if len(payload) > 0 {
			if err := json.Unmarshal(payload, &req); err != nil {
				return nil, true, err
			}
		}
		resp, err := pb.SearchPropertyValues(ctx, pluginID, &req)
		out, mErr := marshalV2Resp(resp, err)
		return out, true, mErr
	case "UpsertPropertyValue":
		var val V2PropertyValue
		if err := json.Unmarshal(payload, &val); err != nil {
			return nil, true, err
		}
		resp, err := pb.UpsertPropertyValue(ctx, pluginID, &val)
		out, mErr := marshalV2Resp(resp, err)
		return out, true, mErr
	case "UpsertPropertyValues":
		var req V2UpsertPropertyValuesRequest
		if err := json.Unmarshal(payload, &req); err != nil {
			return nil, true, err
		}
		resp, err := pb.UpsertPropertyValues(ctx, pluginID, &req)
		out, mErr := marshalV2Resp(resp, err)
		return out, true, mErr
	case "DeletePropertyValue":
		var req V2DeletePropertyValueRequest
		if err := json.Unmarshal(payload, &req); err != nil {
			return nil, true, err
		}
		return nil, true, pb.DeletePropertyValue(ctx, pluginID, &req)
	}
	return nil, false, nil
}
