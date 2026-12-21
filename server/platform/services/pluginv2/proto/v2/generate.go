// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

// Package v2 holds the canonical Mattermost Plugin v2 protobuf schema and descriptor tests.
// Generated Go stubs live in github.com/mattermost/mattermost/server/platform/services/pluginv2/sdk/proto/v2
// so both the standalone plugin SDK module and Mattermost server import one single generated package.
package v2

//go:generate protoc -I . --go_out=../../sdk/proto/v2 --go_opt=paths=source_relative --go-grpc_out=../../sdk/proto/v2 --go-grpc_opt=paths=source_relative plugin_v2.proto
