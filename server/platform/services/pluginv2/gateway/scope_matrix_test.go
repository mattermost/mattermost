// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

package gateway

import (
	"testing"
	"time"

	"github.com/prometheus/client_golang/prometheus/testutil"
	"github.com/stretchr/testify/require"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
	"google.golang.org/protobuf/proto"

	pb "github.com/mattermost/mattermost/server/public/pluginv2/proto/v2"
	"github.com/mattermost/mattermost/server/v8/platform/services/pluginv2/contract"
)

func TestGateway_RPCScopeNegativeMatrix_All74RPCs(t *testing.T) {
	svc := pb.File_gateway_proto.Services().ByName("CoreGatewayService")
	require.NotNil(t, svc)

	auth := contract.NewActorTokenAuthority("k1", []byte("cluster-secret-key-0123456789abcdef"))
	consent := contract.NewConsentEvaluator()
	gw := contract.NewScopedGateway(auth, consent, nil, nil)

	m := contract.ManifestPermissions{
		PluginID:       "com.test.zero_scopes",
		Scopes:         nil,
		IsolationLevel: contract.IsolationNone,
	}
	gw.RegisterGrant(contract.PluginGrant{
		PluginID: m.PluginID,
		Scopes:   map[string]struct{}{},
		Manifest: m,
	})

	methods := svc.Methods()
	require.GreaterOrEqual(t, methods.Len(), 74)
	for i := range methods.Len() {
		meth := methods.Get(i)
		rpcName := string(meth.Name())
		protoScope, ok := proto.GetExtension(meth.Options(), pb.E_RequiredScope).(string)
		require.True(t, ok && protoScope != "", "RPC %s missing required_scope", rpcName)

		tableScope, exists := contract.RPCScopeTable[rpcName]
		require.True(t, exists, "RPC %s missing from contract.RPCScopeTable", rpcName)
		require.Equal(t, protoScope, tableScope, "RPC %s proto scope != RPCScopeTable", rpcName)

		_, _, err := gw.AuthorizeRPC(m.PluginID, rpcName, "")
		if protoScope == contract.ScopeKVOwn {
			require.NoError(t, err, "KV is available to every plugin")
			continue
		}
		require.ErrorIs(t, err, contract.ErrScopeDenied, "RPC %s must deny when scope %s is absent", rpcName, protoScope)
	}
}

func TestGateway_MetricsInterceptorRecordsPluginMethodAndCode(t *testing.T) {
	before := testutil.ToFloat64(GatewayRPCRequestsTotal.WithLabelValues("com.test.metrics", "GetPost", codes.PermissionDenied.String()))
	observeGatewayRPC("com.test.metrics", "/mattermost.plugin.v2.CoreGatewayService/GetPost", status.Error(codes.PermissionDenied, "denied"), 5*time.Millisecond)
	after := testutil.ToFloat64(GatewayRPCRequestsTotal.WithLabelValues("com.test.metrics", "GetPost", codes.PermissionDenied.String()))
	require.Equal(t, before+1, after)
}
