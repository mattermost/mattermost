// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

package template

import (
	"context"
	"fmt"

	pluginv2 "github.com/mattermost/mattermost/server/public/pluginv2"
)

// NewStarterServer builds a minimal native Plugin v2 server that handles /starter
// and echoes request context fields.
func NewStarterServer() *pluginv2.Server {
	srv := pluginv2.NewServer(nil)
	srv.OnExecuteCommand(func(_ context.Context, req *pluginv2.ExecuteCommandRequest) (*pluginv2.ExecuteCommandResponse, error) {
		return &pluginv2.ExecuteCommandResponse{
			ResponseType: "ephemeral",
			Text:         fmt.Sprintf("Starter v2 plugin received %q (trigger_id=%s)", req.Command, req.TriggerID),
		}, nil
	})
	return srv
}
