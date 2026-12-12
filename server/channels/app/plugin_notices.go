// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

package app

import (
	"slices"

	"github.com/mattermost/mattermost/server/public/model"
	"github.com/mattermost/mattermost/server/public/shared/i18n"
	"github.com/mattermost/mattermost/server/public/shared/request"
)

type pluginNoticeContext struct {
	Manifest *model.Manifest
	// License is nil when the server is unlicensed.
	License *model.License
}

type pluginNoticeCondition func(pluginNoticeContext) bool

type pluginNoticeRule struct {
	PluginID string
	// Conditions must all match for the rule to apply.
	Conditions []pluginNoticeCondition
	Deprecated bool
	// StatusID is an optional i18n id for the status label override.
	StatusID  string
	MessageID string
}

func licenseSKU(skus ...string) pluginNoticeCondition {
	return func(ctx pluginNoticeContext) bool {
		return ctx.License != nil && slices.Contains(skus, ctx.License.SkuShortName)
	}
}

// pluginNoticeRules is ordered: the first matching rule for a plugin wins, so
// more specific rules go first.
var pluginNoticeRules = []pluginNoticeRule{
	{
		PluginID:   model.PluginIdPlaybooks,
		Conditions: []pluginNoticeCondition{licenseSKU(model.LicenseShortSkuProfessional)},
		StatusID:   i18n.TranslationId("app.plugin.notice.status.unsupported"),
		MessageID:  i18n.TranslationId("app.plugin.notice.playbooks_professional_unsupported"),
	},
}

func (r pluginNoticeRule) matches(ctx pluginNoticeContext) bool {
	if r.PluginID != ctx.Manifest.Id {
		return false
	}
	for _, cond := range r.Conditions {
		if !cond(ctx) {
			return false
		}
	}
	return true
}

// pluginNoticeFor returns the notice for one manifest, or nil.
func pluginNoticeFor(manifest *model.Manifest, license *model.License, T i18n.TranslateFunc) *model.PluginNotice {
	if manifest == nil {
		return nil
	}

	ctx := pluginNoticeContext{Manifest: manifest, License: license}

	for _, rule := range pluginNoticeRules {
		if !rule.matches(ctx) {
			continue
		}

		notice := &model.PluginNotice{
			Deprecated: rule.Deprecated,
			Message:    T(rule.MessageID),
		}
		if rule.StatusID != "" {
			notice.Status = T(rule.StatusID)
		}
		return notice
	}

	return nil
}

// AttachPluginNotices sets the notice on every plugin in the response using the
// server license and the request's translator.
func (a *App) AttachPluginNotices(rctx request.CTX, resp *model.PluginsResponse) {
	if resp == nil {
		return
	}

	license := a.Srv().License()
	T := rctx.T
	for _, list := range [][]*model.PluginInfo{resp.Active, resp.Inactive} {
		for _, info := range list {
			if info == nil {
				continue
			}
			info.Notice = pluginNoticeFor(&info.Manifest, license, T)
		}
	}
}
