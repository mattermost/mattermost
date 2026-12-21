// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

package gateway_test

import (
	"context"
	"encoding/json"
	"net"
	"testing"

	"github.com/stretchr/testify/require"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	"github.com/mattermost/mattermost/server/platform/services/pluginv2/sdk"
	"github.com/mattermost/mattermost/server/v8/platform/services/pluginv2/contract"
	"github.com/mattermost/mattermost/server/v8/platform/services/pluginv2/gateway"
)

type fakePropertyCoreBackend struct {
	*fakeV2CoreBackend
	fields map[string]*gateway.V2PropertyField
	values map[string]*gateway.V2PropertyValue
}

func newFakePropertyCoreBackend() *fakePropertyCoreBackend {
	return &fakePropertyCoreBackend{
		fakeV2CoreBackend: newFakeV2CoreBackend(),
		fields:            make(map[string]*gateway.V2PropertyField),
		values:            make(map[string]*gateway.V2PropertyValue),
	}
}

func (f *fakePropertyCoreBackend) GetPropertyGroup(_ context.Context, _ string, req *gateway.V2GetPropertyGroupRequest) (*gateway.V2PropertyGroup, error) {
	return &gateway.V2PropertyGroup{ID: "grp-" + req.Name, Name: req.Name}, nil
}

func (f *fakePropertyCoreBackend) GetPropertyField(_ context.Context, _ string, req *gateway.V2GetPropertyFieldRequest) (*gateway.V2PropertyField, error) {
	return f.fields[req.FieldID], nil
}

func (f *fakePropertyCoreBackend) CreatePropertyField(_ context.Context, _ string, field *gateway.V2PropertyField) (*gateway.V2PropertyField, error) {
	cp := *field
	if cp.ID == "" {
		cp.ID = "fld-1"
	}
	f.fields[cp.ID] = &cp
	return &cp, nil
}

func (f *fakePropertyCoreBackend) UpdatePropertyField(_ context.Context, _ string, field *gateway.V2PropertyField) (*gateway.V2PropertyField, error) {
	cp := *field
	cp.UpdateAt = 2000
	f.fields[cp.ID] = &cp
	return &cp, nil
}

func (f *fakePropertyCoreBackend) DeletePropertyField(_ context.Context, _ string, req *gateway.V2DeletePropertyFieldRequest) error {
	delete(f.fields, req.FieldID)
	return nil
}

func (f *fakePropertyCoreBackend) SearchPropertyFields(_ context.Context, _ string, req *gateway.V2SearchPropertyFieldsRequest) (*gateway.V2PropertyFieldsListResponse, error) {
	out := make([]*gateway.V2PropertyField, 0, len(f.fields))
	for _, fld := range f.fields {
		if req.GroupID == "" || fld.GroupID == req.GroupID {
			out = append(out, fld)
		}
	}
	return &gateway.V2PropertyFieldsListResponse{Fields: out}, nil
}

func (f *fakePropertyCoreBackend) GetPropertyFieldOptions(_ context.Context, _ string, _ *gateway.V2GetPropertyFieldOptionsRequest) (*gateway.V2PropertyFieldOptionsResponse, error) {
	return &gateway.V2PropertyFieldOptionsResponse{
		OptionsJSON: json.RawMessage(`[{"id":"opt-1","name":"In Progress"}]`),
	}, nil
}

func (f *fakePropertyCoreBackend) SearchPropertyValues(_ context.Context, _ string, req *gateway.V2SearchPropertyValuesRequest) (*gateway.V2PropertyValuesListResponse, error) {
	out := make([]*gateway.V2PropertyValue, 0, len(f.values))
	for _, v := range f.values {
		if req.GroupID == "" || v.GroupID == req.GroupID {
			out = append(out, v)
		}
	}
	return &gateway.V2PropertyValuesListResponse{Values: out}, nil
}

func (f *fakePropertyCoreBackend) UpsertPropertyValue(_ context.Context, _ string, val *gateway.V2PropertyValue) (*gateway.V2PropertyValue, error) {
	cp := *val
	if cp.ID == "" {
		cp.ID = "val-" + cp.FieldID
	}
	f.values[cp.ID] = &cp
	return &cp, nil
}

func (f *fakePropertyCoreBackend) UpsertPropertyValues(_ context.Context, _ string, req *gateway.V2UpsertPropertyValuesRequest) (*gateway.V2PropertyValuesListResponse, error) {
	out := make([]*gateway.V2PropertyValue, 0, len(req.Values))
	for _, v := range req.Values {
		cp := *v
		if cp.ID == "" {
			cp.ID = "val-" + cp.FieldID + "-" + cp.TargetID
		}
		f.values[cp.ID] = &cp
		out = append(out, &cp)
	}
	return &gateway.V2PropertyValuesListResponse{Values: out}, nil
}

func (f *fakePropertyCoreBackend) DeletePropertyValue(_ context.Context, _ string, req *gateway.V2DeletePropertyValueRequest) error {
	delete(f.values, req.ValueID)
	return nil
}

func TestGatewayV2Properties_All11MethodsAndScopes(t *testing.T) {
	pluginID := "com.mattermost.boardsv2"
	scoped := contract.NewScopedGateway(nil, nil, nil, nil)
	scoped.RegisterGrant(contract.PluginGrant{
		PluginID: pluginID,
		Scopes: map[string]struct{}{
			"properties:read":  {},
			"properties:write": {},
		},
	})

	backend := newFakePropertyCoreBackend()
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	require.NoError(t, err)
	srv := gateway.NewMode3V2GatewayGRPCServer(pluginID, scoped, backend)
	go func() { _ = srv.Serve(ln) }()
	defer srv.Stop()

	cli := sdk.NewInsecureGatewayClient(ln.Addr().String())
	defer func() { _ = cli.Close() }()
	ctx := context.Background()

	// 1. GetPropertyGroup
	grp, err := cli.GetPropertyGroup(ctx, "boards")
	require.NoError(t, err)
	require.Equal(t, "grp-boards", grp.ID)

	// 2. CreatePropertyField
	fld, err := cli.CreatePropertyField(ctx, &sdk.PropertyField{
		GroupID:    grp.ID,
		Name:       "Status",
		Type:       "select",
		TargetID:   "board-1",
		TargetType: "channel",
	})
	require.NoError(t, err)
	require.Equal(t, "fld-1", fld.ID)

	// 3. GetPropertyField
	gotFld, err := cli.GetPropertyField(ctx, grp.ID, fld.ID)
	require.NoError(t, err)
	require.Equal(t, "Status", gotFld.Name)

	// 4. UpdatePropertyField
	gotFld.Name = "Card Status"
	updFld, err := cli.UpdatePropertyField(ctx, gotFld)
	require.NoError(t, err)
	require.Equal(t, "Card Status", updFld.Name)

	// 5. SearchPropertyFields
	flds, err := cli.SearchPropertyFields(ctx, &sdk.SearchPropertyFieldsRequest{GroupID: grp.ID})
	require.NoError(t, err)
	require.Len(t, flds, 1)

	// 6. GetPropertyFieldOptions
	opts, err := cli.GetPropertyFieldOptions(ctx, fld.ID)
	require.NoError(t, err)
	require.Contains(t, string(opts), "In Progress")

	// 7. UpsertPropertyValue
	pv, err := cli.UpsertPropertyValue(ctx, &sdk.PropertyValue{
		GroupID:    grp.ID,
		FieldID:    fld.ID,
		TargetID:   "post-card-1",
		TargetType: "post",
		ValueJSON:  json.RawMessage(`"opt-1"`),
	})
	require.NoError(t, err)
	require.Equal(t, "val-fld-1", pv.ID)

	// 8. UpsertPropertyValues (batch)
	batch, err := cli.UpsertPropertyValues(ctx, []*sdk.PropertyValue{
		{GroupID: grp.ID, FieldID: fld.ID, TargetID: "post-card-2", TargetType: "post", ValueJSON: json.RawMessage(`"opt-1"`)},
	})
	require.NoError(t, err)
	require.Len(t, batch, 1)

	// 9. SearchPropertyValues
	vals, err := cli.SearchPropertyValues(ctx, &sdk.SearchPropertyValuesRequest{GroupID: grp.ID})
	require.NoError(t, err)
	require.Len(t, vals, 2)

	// 10. DeletePropertyValue
	require.NoError(t, cli.DeletePropertyValue(ctx, grp.ID, pv.ID))

	// 11. DeletePropertyField
	require.NoError(t, cli.DeletePropertyField(ctx, grp.ID, fld.ID))

	// Verify read-only plugin cannot invoke properties:write RPCs (PermissionDenied).
	roScoped := contract.NewScopedGateway(nil, nil, nil, nil)
	roScoped.RegisterGrant(contract.PluginGrant{
		PluginID: pluginID,
		Scopes:   map[string]struct{}{"properties:read": {}},
	})
	roLn, err := net.Listen("tcp", "127.0.0.1:0")
	require.NoError(t, err)
	roSrv := gateway.NewMode3V2GatewayGRPCServer(pluginID, roScoped, backend)
	go func() { _ = roSrv.Serve(roLn) }()
	defer roSrv.Stop()
	roCli := sdk.NewInsecureGatewayClient(roLn.Addr().String())
	defer func() { _ = roCli.Close() }()

	_, err = roCli.GetPropertyGroup(ctx, "boards")
	require.NoError(t, err)
	_, err = roCli.CreatePropertyField(ctx, &sdk.PropertyField{GroupID: grp.ID, Name: "Denied", Type: "text"})
	require.Error(t, err)
	require.Equal(t, codes.PermissionDenied, status.Code(err))
}
