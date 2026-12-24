// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

package commands

import (
	"context"
	"errors"
	"net/http"
	"strings"
	"text/template"

	"github.com/mattermost/mattermost/server/public/model"

	"github.com/mattermost/mattermost/server/v8/cmd/mmctl/printer"
)

func (s *MmctlUnitTestSuite) TestConfigCopiedSettingsCmds() {
	status := &model.CopiedSettingsStatus{
		CopiedKeys:  []string{model.CopiedSettingSessionLengthWeb, model.CopiedSettingSessionLengthMobile},
		DriftedKeys: []string{model.CopiedSettingSessionLengthMobile},
	}
	matching := &model.CopiedSettingsStatus{CopiedKeys: status.CopiedKeys, DriftedKeys: []string{}}
	ok := &model.Response{StatusCode: http.StatusOK}

	s.Run("show lists the copied settings and the differences in config", func() {
		printer.Clean()
		s.client.EXPECT().GetCopiedSettings(context.TODO()).Return(status, ok, nil).Times(1)

		s.Require().NoError(configCopiedSettingsShowCmdF(s.client, newTestCmd(s.T(), ConfigCopiedSettingsShowCmd), nil))
		s.Require().Len(printer.GetLines(), 1)
		s.Equal(status, printer.GetLines()[0])
	})

	s.Run("the plain output names the differences", func() {
		render := func(v *model.CopiedSettingsStatus) string {
			sb := &strings.Builder{}
			s.Require().NoError(template.Must(template.New("").Parse(copiedSettingsTemplate)).Execute(sb, v))
			return sb.String()
		}
		s.Equal(`Copied settings:
  ServiceSettings.SessionLengthWebInHours
  ServiceSettings.SessionLengthMobileInHours
Different in config, with no effect:
  ServiceSettings.SessionLengthMobileInHours`, render(status))
		s.Equal(`Copied settings:
  ServiceSettings.SessionLengthWebInHours
  ServiceSettings.SessionLengthMobileInHours
Config matches the database.`, render(matching))
	})

	s.Run("show fails on an error", func() {
		printer.Clean()
		s.client.EXPECT().GetCopiedSettings(context.TODO()).Return(nil, &model.Response{StatusCode: http.StatusNotImplemented}, errors.New("not available")).Times(1)
		s.Require().ErrorContains(configCopiedSettingsShowCmdF(s.client, newTestCmd(s.T(), ConfigCopiedSettingsShowCmd), nil), "not available")
	})

	s.Run("import sends the named settings", func() {
		printer.Clean()
		keys := []string{model.CopiedSettingSessionLengthMobile}
		s.client.EXPECT().ImportCopiedSettings(context.TODO(), keys).Return(matching, ok, nil).Times(1)

		s.Require().NoError(configCopiedSettingsImportCmdF(s.client, newTestCmd(s.T(), ConfigCopiedSettingsImportCmd), keys))
		s.Require().Len(printer.GetLines(), 1)
		s.Equal(matching, printer.GetLines()[0])
	})

	s.Run("import fails on an error", func() {
		printer.Clean()
		s.client.EXPECT().ImportCopiedSettings(context.TODO(), []string{"Nope"}).Return(nil, &model.Response{StatusCode: http.StatusBadRequest}, errors.New("not copied")).Times(1)
		s.Require().ErrorContains(configCopiedSettingsImportCmdF(s.client, newTestCmd(s.T(), ConfigCopiedSettingsImportCmd), []string{"Nope"}), "not copied")
	})

	s.Run("write-back with --confirm writes without asking", func() {
		printer.Clean()
		s.client.EXPECT().WriteBackCopiedSettings(context.TODO()).Return(matching, ok, nil).Times(1)

		cmd := newTestCmd(s.T(), ConfigCopiedSettingsWriteBackCmd)
		s.Require().NoError(cmd.Flags().Set("confirm", "true"))
		s.Require().NoError(configCopiedSettingsWriteBackCmdF(s.client, cmd, nil))
		s.Require().Len(printer.GetLines(), 1)
	})

	s.Run("write-back without --confirm outside a terminal writes nothing", func() {
		printer.Clean()
		err := configCopiedSettingsWriteBackCmdF(s.client, newTestCmd(s.T(), ConfigCopiedSettingsWriteBackCmd), nil)
		s.Require().ErrorContains(err, "--confirm")
	})

	s.Run("write-back fails on an error", func() {
		printer.Clean()
		s.client.EXPECT().WriteBackCopiedSettings(context.TODO()).Return(nil, &model.Response{StatusCode: http.StatusForbidden}, errors.New("read-only")).Times(1)

		cmd := newTestCmd(s.T(), ConfigCopiedSettingsWriteBackCmd)
		s.Require().NoError(cmd.Flags().Set("confirm", "true"))
		s.Require().ErrorContains(configCopiedSettingsWriteBackCmdF(s.client, cmd, nil), "read-only")
	})
}
