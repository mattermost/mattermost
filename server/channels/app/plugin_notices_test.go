// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

package app

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/mattermost/mattermost/server/public/model"
)

func testNoticeTranslate(id string, _ ...any) string {
	return "translated:" + id
}

func noticeTestLicense(sku string) *model.License {
	if sku == "" {
		return nil
	}
	return &model.License{SkuShortName: sku}
}

func TestPluginNoticeFor(t *testing.T) {
	professionalNotice := &model.PluginNotice{
		Status:  "translated:app.plugin.notice.status.unsupported",
		Message: "translated:app.plugin.notice.playbooks_professional_unsupported",
	}

	tests := []struct {
		name     string
		pluginID string
		version  string
		sku      string
		expected *model.PluginNotice
	}{
		{"playbooks professional", model.PluginIdPlaybooks, "2.0.0", model.LicenseShortSkuProfessional, professionalNotice},
		{"playbooks 1.x professional", model.PluginIdPlaybooks, "1.40.0", model.LicenseShortSkuProfessional, professionalNotice},
		{"playbooks enterprise", model.PluginIdPlaybooks, "2.1.0", model.LicenseShortSkuEnterprise, nil},
		{"playbooks 1.x enterprise", model.PluginIdPlaybooks, "1.40.0", model.LicenseShortSkuEnterprise, nil},
		{"playbooks advanced", model.PluginIdPlaybooks, "2.1.0", model.LicenseShortSkuEnterpriseAdvanced, nil},
		{"playbooks entry", model.PluginIdPlaybooks, "2.1.0", model.LicenseShortSkuMattermostEntry, nil},
		{"playbooks unlicensed", model.PluginIdPlaybooks, "1.40.0", "", nil},
		{"other plugin professional", "com.example.other", "2.0.0", model.LicenseShortSkuProfessional, nil},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			manifest := &model.Manifest{Id: tc.pluginID, Version: tc.version}
			notice := pluginNoticeFor(manifest, noticeTestLicense(tc.sku), testNoticeTranslate)
			assert.Equal(t, tc.expected, notice)
		})
	}

	t.Run("nil manifest", func(t *testing.T) {
		assert.Nil(t, pluginNoticeFor(nil, nil, testNoticeTranslate))
	})
}

func TestLicenseSKUCondition(t *testing.T) {
	ctxWith := func(sku string) pluginNoticeContext {
		return pluginNoticeContext{Manifest: &model.Manifest{Id: "x"}, License: noticeTestLicense(sku)}
	}

	cond := licenseSKU(model.LicenseShortSkuProfessional, model.LicenseShortSkuMattermostEntry)
	assert.True(t, cond(ctxWith(model.LicenseShortSkuProfessional)))
	assert.True(t, cond(ctxWith(model.LicenseShortSkuMattermostEntry)))
	assert.False(t, cond(ctxWith(model.LicenseShortSkuEnterprise)))
	assert.False(t, cond(ctxWith("")))
}

func TestAttachPluginNotices(t *testing.T) {
	th := Setup(t)

	resp := &model.PluginsResponse{
		Active: []*model.PluginInfo{
			{Manifest: model.Manifest{Id: model.PluginIdPlaybooks, Version: "1.0.0"}},
		},
		Inactive: []*model.PluginInfo{
			{Manifest: model.Manifest{Id: "com.example.other", Version: "1.0.0"}},
			{Manifest: model.Manifest{Id: model.PluginIdPlaybooks, Version: "2.0.0"}},
		},
	}

	th.App.Srv().SetLicense(model.NewTestLicenseSKU(model.LicenseShortSkuProfessional))
	th.App.AttachPluginNotices(th.Context, resp)

	require.NotNil(t, resp.Active[0].Notice)
	assert.False(t, resp.Active[0].Notice.Deprecated)
	assert.Equal(t, "Unsupported", resp.Active[0].Notice.Status)
	assert.NotEmpty(t, resp.Active[0].Notice.Message)
	assert.Nil(t, resp.Inactive[0].Notice)
	require.NotNil(t, resp.Inactive[1].Notice)
	assert.Equal(t, "Unsupported", resp.Inactive[1].Notice.Status)

	th.App.Srv().SetLicense(model.NewTestLicenseSKU(model.LicenseShortSkuEnterprise))
	th.App.AttachPluginNotices(th.Context, resp)
	assert.Nil(t, resp.Active[0].Notice)
	assert.Nil(t, resp.Inactive[1].Notice)

	th.App.AttachPluginNotices(th.Context, nil)
}
