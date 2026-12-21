// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

package sdk

import (
	"context"
	"encoding/json"

	pb "github.com/mattermost/mattermost/server/platform/services/pluginv2/sdk/proto/v2"
)

// Properties API DTOs & GatewayClient gRPC methods (11 pluginapi.PropertyService RPCs).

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

func propertyFieldFromProto(f *pb.PropertyFieldResponse) *PropertyField {
	if f == nil {
		return nil
	}
	return &PropertyField{
		ID:         f.GetId(),
		GroupID:    f.GetGroupId(),
		Name:       f.GetName(),
		Type:       f.GetType(),
		AttrsJSON:  f.GetAttrsJson(),
		TargetID:   f.GetTargetId(),
		TargetType: f.GetTargetType(),
		ObjectType: f.GetObjectType(),
		CreateAt:   f.GetCreateAt(),
		UpdateAt:   f.GetUpdateAt(),
		DeleteAt:   f.GetDeleteAt(),
	}
}

func propertyFieldToProto(f *PropertyField) *pb.PropertyFieldResponse {
	if f == nil {
		return nil
	}
	return &pb.PropertyFieldResponse{
		Id:         f.ID,
		GroupId:    f.GroupID,
		Name:       f.Name,
		Type:       f.Type,
		AttrsJson:  f.AttrsJSON,
		TargetId:   f.TargetID,
		TargetType: f.TargetType,
		ObjectType: f.ObjectType,
		CreateAt:   f.CreateAt,
		UpdateAt:   f.UpdateAt,
		DeleteAt:   f.DeleteAt,
	}
}

func propertyValueFromProto(v *pb.PropertyValueResponse) *PropertyValue {
	if v == nil {
		return nil
	}
	return &PropertyValue{
		ID:         v.GetId(),
		TargetID:   v.GetTargetId(),
		TargetType: v.GetTargetType(),
		GroupID:    v.GetGroupId(),
		FieldID:    v.GetFieldId(),
		ValueJSON:  v.GetValueJson(),
		CreateAt:   v.GetCreateAt(),
		UpdateAt:   v.GetUpdateAt(),
		DeleteAt:   v.GetDeleteAt(),
	}
}

func propertyValueToProto(v *PropertyValue) *pb.PropertyValueResponse {
	if v == nil {
		return nil
	}
	return &pb.PropertyValueResponse{
		Id:         v.ID,
		TargetId:   v.TargetID,
		TargetType: v.TargetType,
		GroupId:    v.GroupID,
		FieldId:    v.FieldID,
		ValueJson:  v.ValueJSON,
		CreateAt:   v.CreateAt,
		UpdateAt:   v.UpdateAt,
		DeleteAt:   v.DeleteAt,
	}
}

func (c *GatewayClient) GetPropertyGroup(ctx context.Context, name string) (*PropertyGroup, error) {
	ctx, err := c.callCtx(ctx, "")
	if err != nil {
		return nil, err
	}
	resp, err := c.client.GetPropertyGroup(ctx, &pb.GetPropertyGroupRequest{Name: name})
	if err != nil {
		return nil, mapGRPCError(err)
	}
	return &PropertyGroup{ID: resp.GetId(), Name: resp.GetName()}, nil
}

func (c *GatewayClient) GetPropertyField(ctx context.Context, groupID, fieldID string) (*PropertyField, error) {
	ctx, err := c.callCtx(ctx, "")
	if err != nil {
		return nil, err
	}
	resp, err := c.client.GetPropertyField(ctx, &pb.GetPropertyFieldRequest{GroupId: groupID, FieldId: fieldID})
	if err != nil {
		return nil, mapGRPCError(err)
	}
	return propertyFieldFromProto(resp), nil
}

func (c *GatewayClient) CreatePropertyField(ctx context.Context, field *PropertyField) (*PropertyField, error) {
	ctx, err := c.callCtx(ctx, "")
	if err != nil {
		return nil, err
	}
	resp, err := c.client.CreatePropertyField(ctx, &pb.CreatePropertyFieldRequest{Field: propertyFieldToProto(field)})
	if err != nil {
		return nil, mapGRPCError(err)
	}
	return propertyFieldFromProto(resp), nil
}

func (c *GatewayClient) UpdatePropertyField(ctx context.Context, field *PropertyField) (*PropertyField, error) {
	ctx, err := c.callCtx(ctx, "")
	if err != nil {
		return nil, err
	}
	resp, err := c.client.UpdatePropertyField(ctx, &pb.UpdatePropertyFieldRequest{Field: propertyFieldToProto(field)})
	if err != nil {
		return nil, mapGRPCError(err)
	}
	return propertyFieldFromProto(resp), nil
}

func (c *GatewayClient) DeletePropertyField(ctx context.Context, groupID, fieldID string) error {
	ctx, err := c.callCtx(ctx, "")
	if err != nil {
		return err
	}
	_, err = c.client.DeletePropertyField(ctx, &pb.DeletePropertyFieldRequest{GroupId: groupID, FieldId: fieldID})
	return mapGRPCError(err)
}

func (c *GatewayClient) SearchPropertyFields(ctx context.Context, req *SearchPropertyFieldsRequest) ([]*PropertyField, error) {
	ctx, err := c.callCtx(ctx, "")
	if err != nil {
		return nil, err
	}
	resp, err := c.client.SearchPropertyFields(ctx, &pb.SearchPropertyFieldsRequest{
		GroupId:        req.GroupID,
		TargetType:     req.TargetType,
		TargetIds:      req.TargetIDs,
		ObjectType:     req.ObjectType,
		IncludeDeleted: req.IncludeDeleted,
		PerPage:        int32(req.PerPage),
		CursorId:       req.CursorID,
	})
	if err != nil {
		return nil, mapGRPCError(err)
	}
	out := make([]*PropertyField, 0, len(resp.GetFields()))
	for _, f := range resp.GetFields() {
		out = append(out, propertyFieldFromProto(f))
	}
	return out, nil
}

func (c *GatewayClient) GetPropertyFieldOptions(ctx context.Context, fieldID string) (json.RawMessage, error) {
	ctx, err := c.callCtx(ctx, "")
	if err != nil {
		return nil, err
	}
	resp, err := c.client.GetPropertyFieldOptions(ctx, &pb.GetPropertyFieldOptionsRequest{FieldId: fieldID})
	if err != nil {
		return nil, mapGRPCError(err)
	}
	return resp.GetOptionsJson(), nil
}

func (c *GatewayClient) SearchPropertyValues(ctx context.Context, req *SearchPropertyValuesRequest) ([]*PropertyValue, error) {
	ctx, err := c.callCtx(ctx, "")
	if err != nil {
		return nil, err
	}
	resp, err := c.client.SearchPropertyValues(ctx, &pb.SearchPropertyValuesRequest{
		GroupId:        req.GroupID,
		TargetType:     req.TargetType,
		TargetIds:      req.TargetIDs,
		FieldId:        req.FieldID,
		IncludeDeleted: req.IncludeDeleted,
		SinceUpdateAt:  req.SinceUpdateAt,
		PerPage:        int32(req.PerPage),
		CursorId:       req.CursorID,
	})
	if err != nil {
		return nil, mapGRPCError(err)
	}
	out := make([]*PropertyValue, 0, len(resp.GetValues()))
	for _, v := range resp.GetValues() {
		out = append(out, propertyValueFromProto(v))
	}
	return out, nil
}

func (c *GatewayClient) UpsertPropertyValue(ctx context.Context, val *PropertyValue) (*PropertyValue, error) {
	ctx, err := c.callCtx(ctx, "")
	if err != nil {
		return nil, err
	}
	resp, err := c.client.UpsertPropertyValue(ctx, &pb.UpsertPropertyValueRequest{Value: propertyValueToProto(val)})
	if err != nil {
		return nil, mapGRPCError(err)
	}
	return propertyValueFromProto(resp), nil
}

func (c *GatewayClient) UpsertPropertyValues(ctx context.Context, vals []*PropertyValue) ([]*PropertyValue, error) {
	ctx, err := c.callCtx(ctx, "")
	if err != nil {
		return nil, err
	}
	pbVals := make([]*pb.PropertyValueResponse, 0, len(vals))
	for _, v := range vals {
		pbVals = append(pbVals, propertyValueToProto(v))
	}
	resp, err := c.client.UpsertPropertyValues(ctx, &pb.UpsertPropertyValuesRequest{Values: pbVals})
	if err != nil {
		return nil, mapGRPCError(err)
	}
	out := make([]*PropertyValue, 0, len(resp.GetValues()))
	for _, v := range resp.GetValues() {
		out = append(out, propertyValueFromProto(v))
	}
	return out, nil
}

func (c *GatewayClient) DeletePropertyValue(ctx context.Context, groupID, valueID string) error {
	ctx, err := c.callCtx(ctx, "")
	if err != nil {
		return err
	}
	_, err = c.client.DeletePropertyValue(ctx, &pb.DeletePropertyValueRequest{GroupId: groupID, ValueId: valueID})
	return mapGRPCError(err)
}
