package main

import (
	"bytes"
	"context"
	"fmt"
	"time"

	"github.com/mattermost/mattermost/server/public/model"
)

// runFileTests covers MM-73361: file attachments on posts in a shared channel
// sync to Server B, stay attached across edits, and attach when added by an edit.
func (tr *TestRunner) runFileTests(ctx context.Context) error {
	tr.logger.Info("=== File Attachment Sync Tests ===")

	channelA, channelB, err := tr.setupSharedChannel(ctx, "file-test")
	if err != nil {
		tr.fail("file/setup", err.Error())
		return err
	}

	users, err := tr.createContentUsers(ctx, "fileuser", 1, channelA)
	if err != nil {
		tr.fail("file/create-user", err.Error())
		return err
	}
	if err = tr.waitForMembersOnB(ctx, channelB, users); err != nil {
		tr.fail("file/user-sync", "fileuser1 did not sync to Server B before posting")
		return err
	}
	author := users[0]

	// ── Test: Post with attachments syncs ────────────────────
	tr.logger.Info("Creating post with attachments on Server A...")
	want := map[string][]byte{}
	fileIDs, err := uploadFiles(ctx, author.client, channelA, want, "first.txt", "second.txt")
	if err != nil {
		tr.fail("file/upload", err.Error())
		return err
	}
	message := "Files from Server A " + model.NewId()[:8]
	post, _, err := author.client.CreatePost(ctx, &model.Post{
		ChannelId: channelA,
		Message:   message,
		FileIds:   fileIDs,
	})
	if err != nil {
		tr.fail("file/create-post", err.Error())
		return err
	}

	postB, ok := tr.expectFilesOnB(ctx, "file/sync-create", channelB, message, want)
	if !ok {
		return nil
	}

	// ── Test: Message-only edit keeps attachments ────────────
	tr.logger.Info("Editing post message on Server A...")
	message = "Edited: " + message
	if _, _, err = author.client.PatchPost(ctx, post.Id, &model.PostPatch{Message: &message}); err != nil {
		tr.fail("file/edit-message", err.Error())
		return err
	}
	testName := "file/sync-edit-keeps-files"
	if err = tr.waitFor(ctx, 30*time.Second, func() bool {
		return tr.findPostOnB(ctx, channelB, message) == postB
	}); err != nil {
		tr.fail(testName, "post edit did not sync to Server B")
		return nil
	}
	// Server B applies the message and any file removal together, so no wait is needed.
	if problem := tr.checkFilesOnB(ctx, postB, want); problem != "" {
		tr.fail(testName, problem)
		return nil
	}
	tr.pass(testName)

	// ── Test: Edit that adds a file attaches it ──────────────
	tr.logger.Info("Adding a file to the post on Server A...")
	added, err := uploadFiles(ctx, author.client, channelA, want, "added.txt")
	if err != nil {
		tr.fail("file/upload-added", err.Error())
		return err
	}
	allIDs := model.StringArray(append(fileIDs, added...))
	message = "Edited with a file: " + message
	if _, _, err = author.client.PatchPost(ctx, post.Id, &model.PostPatch{Message: &message, FileIds: &allIDs}); err != nil {
		tr.fail("file/edit-add", err.Error())
		return err
	}
	tr.expectFilesOnB(ctx, "file/sync-edit-adds-file", channelB, message, want)

	// ── Test: Attachment from a user who has not synced yet ──
	tr.logger.Info("Posting an attachment from a new user on Server A...")
	newUsers, err := tr.createContentUsers(ctx, "filenew", 1, channelA)
	if err != nil {
		tr.fail("file/create-new-user", err.Error())
		return err
	}
	// No wait for the user to sync: the upload must be accepted for a user Server B
	// learns about in the same sync.
	newWant := map[string][]byte{}
	newIDs, err := uploadFiles(ctx, newUsers[0].client, channelA, newWant, "newuser.txt")
	if err != nil {
		tr.fail("file/upload-new-user", err.Error())
		return err
	}
	newMessage := "File from a new user " + model.NewId()[:8]
	if _, _, err = newUsers[0].client.CreatePost(ctx, &model.Post{
		ChannelId: channelA,
		Message:   newMessage,
		FileIds:   newIDs,
	}); err != nil {
		tr.fail("file/create-new-user-post", err.Error())
		return err
	}
	tr.expectFilesOnB(ctx, "file/sync-new-author", channelB, newMessage, newWant)

	return nil
}

// uploadFiles uploads one small file per name to channelA, records each file's
// content in want, and returns the new file IDs.
func uploadFiles(ctx context.Context, client *model.Client4, channelA string, want map[string][]byte, names ...string) ([]string, error) {
	ids := make([]string, 0, len(names))
	for _, name := range names {
		data := []byte(name + " " + model.NewId())
		resp, _, err := client.UploadFile(ctx, data, channelA, name)
		if err != nil {
			return nil, fmt.Errorf("upload %s: %w", name, err)
		}
		if len(resp.FileInfos) != 1 {
			return nil, fmt.Errorf("upload %s: got %d file infos, want 1", name, len(resp.FileInfos))
		}
		want[name] = data
		ids = append(ids, resp.FileInfos[0].Id)
	}
	return ids, nil
}

// expectFilesOnB waits for the post with message to reach Server B carrying exactly
// the files in want, records the result under testName, and returns the post's ID on
// Server B.
func (tr *TestRunner) expectFilesOnB(ctx context.Context, testName, channelB, message string, want map[string][]byte) (string, bool) {
	var postB string
	if err := tr.waitFor(ctx, 30*time.Second, func() bool {
		postB = tr.findPostOnB(ctx, channelB, message)
		return postB != ""
	}); err != nil {
		tr.fail(testName, "post did not sync to Server B")
		return "", false
	}

	var problem string
	if err := tr.waitFor(ctx, 30*time.Second, func() bool {
		problem = tr.checkFilesOnB(ctx, postB, want)
		return problem == ""
	}); err != nil {
		tr.fail(testName, problem)
		return postB, false
	}
	tr.pass(testName)
	return postB, true
}

// checkFilesOnB describes how the post on Server B differs from carrying exactly the
// files in want, each bound to the post, not deleted and with the same content. It
// returns "" when there is no difference.
func (tr *TestRunner) checkFilesOnB(ctx context.Context, postB string, want map[string][]byte) string {
	post, _, err := tr.clientB.GetPost(ctx, postB, "")
	if err != nil {
		return fmt.Sprintf("get post on Server B: %v", err)
	}
	if len(post.FileIds) != len(want) {
		return fmt.Sprintf("post on Server B lists %d files, want %d", len(post.FileIds), len(want))
	}

	infos, _, err := tr.clientB.GetFileInfosForPostIncludeDeleted(ctx, postB, "")
	if err != nil {
		return fmt.Sprintf("get file infos on Server B: %v", err)
	}
	if len(infos) != len(want) {
		return fmt.Sprintf("Server B has %d of the post's %d files", len(infos), len(want))
	}

	seen := map[string]bool{}
	for _, info := range infos {
		data, ok := want[info.Name]
		switch {
		case !ok:
			return fmt.Sprintf("unexpected file %s on Server B", info.Name)
		case seen[info.Name]:
			return fmt.Sprintf("file %s appears twice on Server B", info.Name)
		case info.DeleteAt != 0:
			return fmt.Sprintf("file %s is deleted on Server B", info.Name)
		case info.PostId != postB:
			return fmt.Sprintf("file %s is bound to post %q on Server B, want %q", info.Name, info.PostId, postB)
		}
		seen[info.Name] = true

		got, _, getErr := tr.clientB.GetFile(ctx, info.Id)
		if getErr != nil {
			return fmt.Sprintf("download %s from Server B: %v", info.Name, getErr)
		}
		if !bytes.Equal(got, data) {
			return fmt.Sprintf("file %s has different content on Server B", info.Name)
		}
	}
	return ""
}
