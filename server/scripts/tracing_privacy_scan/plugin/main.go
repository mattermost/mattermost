// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

// The plugin that the privacy scan installs, to send private data through every kind of plugin call.
package main

import (
	"net/http"
	"strings"

	"github.com/mattermost/mattermost/server/public/model"
	"github.com/mattermost/mattermost/server/public/plugin"
)

type scanPlugin struct {
	plugin.MattermostPlugin
}

func (p *scanPlugin) ServeHTTP(_ *plugin.Context, w http.ResponseWriter, r *http.Request) {
	if !strings.HasPrefix(r.URL.Path, "/internal") {
		return
	}
	req, err := http.NewRequest(http.MethodGet, "/"+r.URL.Query().Get("plugin_id")+"/called?"+r.URL.RawQuery, nil)
	if err != nil {
		http.Error(w, "invalid request", http.StatusBadRequest)
		return
	}
	req.Header = r.Header.Clone()
	resp := p.API.PluginHTTP(req)
	if resp == nil {
		w.WriteHeader(http.StatusBadGateway)
		return
	}
	defer resp.Body.Close()
	w.WriteHeader(resp.StatusCode)
}

// MessageWillBePosted refuses a post that starts with "reject:", and gives the rest as the reason.
func (p *scanPlugin) MessageWillBePosted(_ *plugin.Context, post *model.Post) (*model.Post, string) {
	if reason, ok := strings.CutPrefix(post.Message, "reject:"); ok {
		return nil, reason
	}
	return nil, ""
}

func (p *scanPlugin) MessageHasBeenPosted(*plugin.Context, *model.Post) {}

func main() {
	plugin.ClientMain(&scanPlugin{})
}
