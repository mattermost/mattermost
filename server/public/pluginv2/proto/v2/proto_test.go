// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

package v2

import (
	"testing"

	"github.com/stretchr/testify/require"
	"google.golang.org/protobuf/reflect/protoreflect"
	"google.golang.org/protobuf/reflect/protoregistry"
)

func TestProtoHooksAndBridgeDescriptors(t *testing.T) {
	expectedServices := []protoreflect.FullName{
		"mattermost.plugin.v2.PluginHooksService",
		"mattermost.plugin.v2.BridgeService",
		"mattermost.plugin.v2.LegacyBridgeGatewayService",
	}
	for _, fullName := range expectedServices {
		desc, err := protoregistry.GlobalFiles.FindDescriptorByName(fullName)
		require.NoError(t, err, "missing service %s", fullName)
		require.NotNil(t, desc)
	}

	expectedMessages := []protoreflect.FullName{
		"mattermost.plugin.v2.EmptyRequest",
		"mattermost.plugin.v2.EmptyResponse",
		"mattermost.plugin.v2.ActorToken",
		"mattermost.plugin.v2.PostSnapshot",
		"mattermost.plugin.v2.ImplementedResponse",
		"mattermost.plugin.v2.HeaderValues",
		"mattermost.plugin.v2.HTTPHeaders",
		"mattermost.plugin.v2.HTTPRequestHead",
		"mattermost.plugin.v2.HTTPResponseHead",
		"mattermost.plugin.v2.HTTPStreamFrame",
		"mattermost.plugin.v2.MessageHookRequest",
		"mattermost.plugin.v2.MessageHookResponse",
		"mattermost.plugin.v2.ValidationResponse",
		"mattermost.plugin.v2.ExecuteCommandRequest",
		"mattermost.plugin.v2.ExecuteCommandResponse",
		"mattermost.plugin.v2.EntityLookupRequest",
		"mattermost.plugin.v2.EntityLookupResponse",
		"mattermost.plugin.v2.FileUploadChunk",
		"mattermost.plugin.v2.DeliverEventRequest",
		"mattermost.plugin.v2.DeliverEventResponse",
		"mattermost.plugin.v2.ReplicaEvent",
		"mattermost.plugin.v2.ReplicaEventAck",
		"mattermost.plugin.v2.LifecycleRequest",
		"mattermost.plugin.v2.LifecycleResponse",
		"mattermost.plugin.v2.ConfigurationChangeRequest",
		"mattermost.plugin.v2.ChannelHookRequest",
		"mattermost.plugin.v2.ChannelHookResponse",
		"mattermost.plugin.v2.PropertyValuesUpdatedRequest",
		"mattermost.plugin.v2.SupportDataResponse",
		"mattermost.plugin.v2.RawHookRequest",
		"mattermost.plugin.v2.RawHookResponse",
		"mattermost.plugin.v2.BridgeCallRequest",
		"mattermost.plugin.v2.BridgeCallResponse",
		"mattermost.plugin.v2.LegacyCallRequest",
		"mattermost.plugin.v2.LegacyCallResponse",
	}
	for _, fullName := range expectedMessages {
		desc, err := protoregistry.GlobalFiles.FindDescriptorByName(fullName)
		require.NoError(t, err, "missing message %s", fullName)
		require.NotNil(t, desc)
	}

	require.NotNil(t, E_RequiredScope)
}
