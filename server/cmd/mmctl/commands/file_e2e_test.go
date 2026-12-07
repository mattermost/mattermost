// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

package commands

import (
	"context"

	"github.com/mattermost/mattermost/server/public/model"
	"github.com/mattermost/mattermost/server/v8/channels/utils/testutils"
	"github.com/mattermost/mattermost/server/v8/cmd/mmctl/client"
	"github.com/mattermost/mattermost/server/v8/cmd/mmctl/printer"
)

func (s *MmctlE2ETestSuite) TestFileRegenerateImagesCmd() {
	s.SetupTestHelper().InitBasic(s.T())

	image, err := testutils.ReadTestFile("test.png")
	s.Require().NoError(err)

	// uploadImageWithoutPreview uploads an image and deletes its preview and
	// thumbnail from the file store.
	uploadImageWithoutPreview := func() *model.FileInfo {
		uploaded, _, err := s.th.Client.UploadFile(context.Background(), image, s.th.BasicChannel.Id, "test.png")
		s.Require().NoError(err)
		s.Require().Len(uploaded.FileInfos, 1)
		info, err := s.th.App.Srv().Store().FileInfo().GetFromMaster(uploaded.FileInfos[0].Id)
		s.Require().NoError(err)
		s.Require().Nil(s.th.App.RemoveFile(info.PreviewPath))
		s.Require().Nil(s.th.App.RemoveFile(info.ThumbnailPath))
		return info
	}

	s.RunForSystemAdminAndLocal("regenerate the images of a file", func(c client.Client) {
		info := uploadImageWithoutPreview()

		cmd := newTestCmd(s.T(), FileRegenerateImagesCmd)
		err := fileRegenerateImagesCmdF(c, cmd, []string{info.Id})
		s.Require().NoError(err)

		s.Require().Equal([]any{
			&model.RegenerateFileImagesResult{FileId: info.Id, Status: model.RegenerateFileImagesStatusOK},
		}, printer.GetLines())
		for _, path := range []string{info.PreviewPath, info.ThumbnailPath} {
			exists, appErr := s.th.App.FileExists(path)
			s.Require().Nil(appErr)
			s.Require().True(exists, "expected %s to exist", path)
		}
	})

	s.Run("fail without the manage system permission", func() {
		info := uploadImageWithoutPreview()

		cmd := newTestCmd(s.T(), FileRegenerateImagesCmd)
		err := fileRegenerateImagesCmdF(s.th.Client, cmd, []string{info.Id})
		s.Require().Error(err)
		s.Require().Empty(printer.GetLines())

		exists, appErr := s.th.App.FileExists(info.PreviewPath)
		s.Require().Nil(appErr)
		s.Require().False(exists)
	})
}
