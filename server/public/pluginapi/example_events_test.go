// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

package pluginapi_test

import (
	"github.com/mattermost/mattermost/server/public/model"
	"github.com/mattermost/mattermost/server/public/plugin"
	"github.com/mattermost/mattermost/server/public/pluginapi"
	"github.com/mattermost/mattermost/server/public/pluginapi/actions"
)

type pageStore struct{}

func (pageStore) Create(userID, title string) (string, error) { return userID + title, nil }

type examplePlugin struct {
	plugin.MattermostPlugin
	client *pluginapi.Client
	pages  pageStore
}

// OnActionCall hands calls to the handlers registered with Actions.Register.
func (p *examplePlugin) OnActionCall(c *plugin.Context, call *model.ActionCall) (*model.ActionResult, *model.AppError) {
	return p.client.Actions.ServeActionCall(c, call)
}

// Register an action with its handler. ctx.Emit continues the call's chain, so the server can
// enforce loop limits.
func ExampleActionService_Register() {
	p := &examplePlugin{}
	_ = p.client.Actions.Register(model.ActionDescriptor{
		Type:    "create_page",
		Label:   "Create page",
		Fields:  []model.EventField{{Key: "title", Label: "Title", Type: model.EventTypeText}},
		Results: []model.EventField{{Key: "page_id", Label: "Page", Type: model.EventTypeText}},
	}, func(ctx *actions.Context, in actions.Fields) (actions.Fields, error) {
		pageID, err := p.pages.Create(ctx.ActingUserID, in.Text("title"))
		if err != nil {
			return nil, err
		}
		_ = ctx.Emit("page_created", actions.Fields{"page_id": actions.Text(pageID)})
		return actions.Fields{"page_id": actions.Text(pageID)}, nil
	})
}
