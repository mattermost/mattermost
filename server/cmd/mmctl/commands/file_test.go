// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

package commands

import (
	"context"
	"errors"
	"net/http"
	"os"
	"path/filepath"

	"github.com/mattermost/mattermost/server/public/model"

	"github.com/mattermost/mattermost/server/v8/cmd/mmctl/printer"
)

func (s *MmctlUnitTestSuite) TestFileRegenerateImagesCmdF() {
	id1 := "ux9bxc1b8bf1zdoj1tfu14836e"
	id2 := "ux9bxc1b8bf1zdoj1tfu14836f"
	id3 := "ux9bxc1b8bf1zdoj1tfu14836g"
	id4 := "ux9bxc1b8bf1zdoj1tfu14836h"
	ok := &model.Response{StatusCode: http.StatusOK}

	s.Run("prints the result of each file and fails if any file failed", func() {
		printer.Clean()
		printer.SetFormat(printer.FormatPlain)
		defer printer.SetFormat(printer.FormatJSON)
		cmd := newTestCmd(s.T(), FileRegenerateImagesCmd)
		results := []*model.RegenerateFileImagesResult{
			{FileId: id1, Status: model.RegenerateFileImagesStatusOK},
			{FileId: id2, Status: model.RegenerateFileImagesStatusDisabled, Error: "original file is missing"},
			{FileId: id3, Status: model.RegenerateFileImagesStatusFailed, Error: "storage timeout"},
			{FileId: id4, Status: model.RegenerateFileImagesStatusNotFound},
		}
		s.client.
			EXPECT().
			RegenerateFileImages(context.TODO(), []string{id1, id2, id3, id4}).
			Return(results, ok, nil).
			Times(1)

		err := fileRegenerateImagesCmdF(s.client, cmd, []string{id1, id2, id3, id4})
		s.Require().Error(err)
		s.Require().ErrorContains(err, id3)
		s.Require().ErrorContains(err, id4)
		s.Require().NotContains(err.Error(), id1)
		s.Require().NotContains(err.Error(), id2)

		s.Require().Equal([]any{
			id1 + ": ok",
			id2 + ": disabled (original file is missing)",
			id3 + ": failed (storage timeout)",
			id4 + ": not_found",
		}, printer.GetLines())
		s.Require().Empty(printer.GetErrorLines())
	})

	s.Run("succeeds when no file failed", func() {
		printer.Clean()
		cmd := newTestCmd(s.T(), FileRegenerateImagesCmd)
		s.client.
			EXPECT().
			RegenerateFileImages(context.TODO(), []string{id1, id2}).
			Return([]*model.RegenerateFileImagesResult{
				{FileId: id1, Status: model.RegenerateFileImagesStatusOK},
				{FileId: id2, Status: model.RegenerateFileImagesStatusSkipped},
			}, ok, nil).
			Times(1)

		err := fileRegenerateImagesCmdF(s.client, cmd, []string{id1, id2})
		s.Require().NoError(err)
		s.Require().Len(printer.GetLines(), 2)
	})

	s.Run("sends each file only once", func() {
		printer.Clean()
		cmd := newTestCmd(s.T(), FileRegenerateImagesCmd)
		s.client.
			EXPECT().
			RegenerateFileImages(context.TODO(), []string{id1, id2}).
			Return([]*model.RegenerateFileImagesResult{
				{FileId: id1, Status: model.RegenerateFileImagesStatusOK},
				{FileId: id2, Status: model.RegenerateFileImagesStatusOK},
			}, ok, nil).
			Times(1)

		err := fileRegenerateImagesCmdF(s.client, cmd, []string{id1, id2, id1, id1})
		s.Require().NoError(err)
	})

	s.Run("splits the list into batches and goes on after a failed batch", func() {
		printer.Clean()
		cmd := newTestCmd(s.T(), FileRegenerateImagesCmd)
		s.Require().NoError(cmd.Flags().Set("batch-size", "2"))
		s.client.
			EXPECT().
			RegenerateFileImages(context.TODO(), []string{id1, id2}).
			Return(nil, &model.Response{StatusCode: http.StatusInternalServerError}, errors.New("server error")).
			Times(1)
		s.client.
			EXPECT().
			RegenerateFileImages(context.TODO(), []string{id3}).
			Return([]*model.RegenerateFileImagesResult{
				{FileId: id3, Status: model.RegenerateFileImagesStatusOK},
			}, ok, nil).
			Times(1)

		err := fileRegenerateImagesCmdF(s.client, cmd, []string{id1, id2, id3})
		s.Require().ErrorContains(err, "server error")
		s.Require().Equal([]any{&model.RegenerateFileImagesResult{FileId: id3, Status: model.RegenerateFileImagesStatusOK}}, printer.GetLines())
		s.Require().Len(printer.GetErrorLines(), 1)
		s.Require().Contains(printer.GetErrorLines()[0], "2 files starting with "+id1)
	})

	s.Run("reports an invalid file ID without sending it", func() {
		printer.Clean()
		cmd := newTestCmd(s.T(), FileRegenerateImagesCmd)
		s.client.
			EXPECT().
			RegenerateFileImages(context.TODO(), []string{id1}).
			Return([]*model.RegenerateFileImagesResult{
				{FileId: id1, Status: model.RegenerateFileImagesStatusOK},
			}, ok, nil).
			Times(1)

		err := fileRegenerateImagesCmdF(s.client, cmd, []string{"not-an-id", id1})
		s.Require().ErrorContains(err, "not-an-id")
		s.Require().Equal([]string{"Invalid file ID: not-an-id"}, printer.GetErrorLines())
	})

	s.Run("reads file IDs from a file", func() {
		printer.Clean()
		path := filepath.Join(s.T().TempDir(), "ids.txt")
		s.Require().NoError(os.WriteFile(path, []byte("# files from the report\n"+id2+"\n\n  "+id3+"  \n"), 0600))

		cmd := newTestCmd(s.T(), FileRegenerateImagesCmd)
		s.Require().NoError(cmd.Flags().Set("file", path))
		s.client.
			EXPECT().
			RegenerateFileImages(context.TODO(), []string{id1, id2, id3}).
			Return([]*model.RegenerateFileImagesResult{
				{FileId: id1, Status: model.RegenerateFileImagesStatusOK},
				{FileId: id2, Status: model.RegenerateFileImagesStatusOK},
				{FileId: id3, Status: model.RegenerateFileImagesStatusOK},
			}, ok, nil).
			Times(1)

		err := fileRegenerateImagesCmdF(s.client, cmd, []string{id1})
		s.Require().NoError(err)
	})

	s.Run("fails without file IDs", func() {
		printer.Clean()
		cmd := newTestCmd(s.T(), FileRegenerateImagesCmd)

		err := fileRegenerateImagesCmdF(s.client, cmd, nil)
		s.Require().ErrorContains(err, "no file IDs given")
	})

	s.Run("rejects a batch size out of range", func() {
		printer.Clean()
		for _, size := range []string{"0", "201"} {
			cmd := newTestCmd(s.T(), FileRegenerateImagesCmd)
			s.Require().NoError(cmd.Flags().Set("batch-size", size))

			err := fileRegenerateImagesCmdF(s.client, cmd, []string{id1})
			s.Require().ErrorContains(err, "--batch-size")
		}
	})
}
