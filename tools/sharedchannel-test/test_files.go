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

	postB, ok := tr.expectFilesOnB(ctx, "file/sync-create", channelB, message, want, 30*time.Second)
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
	tr.expectFilesOnB(ctx, "file/sync-edit-adds-file", channelB, message, want, 30*time.Second)

	return nil
}

// runNewAuthorFileTests covers an attachment from a user Server B has never seen.
// Server B is stopped before the user joins the channel, so the user, the file and
// the post all reach it in the same catch-up sync.
//
// The test requires managing the Server B lifecycle, so it is skipped in unmanaged mode.
func (tr *TestRunner) runNewAuthorFileTests(ctx context.Context) error {
	tr.logger.Info("=== New Author File Attachment Sync Tests ===")

	if !tr.cfg.Manage || tr.mgr == nil {
		tr.logger.Info("Skipping new-author attachment test (requires managed mode to stop/restart Server B)")
		return nil
	}

	channelA, channelB, err := tr.setupSharedChannel(ctx, "file-new-author-test")
	if err != nil {
		tr.fail("file/new-author-setup", err.Error())
		return err
	}

	tr.mgr.StopServerB()

	tr.logger.Info("Posting an attachment from a new user on Server A while Server B is offline...")
	message := "File from a new user " + model.NewId()[:8]
	want := map[string][]byte{}
	postErr := tr.postFromNewUser(ctx, channelA, message, want)

	if err = tr.mgr.StartServerB(ctx); err != nil {
		tr.fail("file/new-author-restart", "failed to restart Server B: "+err.Error())
		return err
	}
	if postErr != nil {
		tr.fail("file/new-author-post", postErr.Error())
		return postErr
	}

	// Retries run every SyncRetryDelay and remotes are pinged every minute.
	tr.expectFilesOnB(ctx, "file/sync-new-author", channelB, message, want, 5*time.Minute)
	return nil
}

func (tr *TestRunner) postFromNewUser(ctx context.Context, channelA, message string, want map[string][]byte) error {
	users, err := tr.createContentUsers(ctx, "filenew", 1, channelA)
	if err != nil {
		return err
	}
	fileIDs, err := uploadFiles(ctx, users[0].client, channelA, want, "newuser.txt")
	if err != nil {
		return err
	}
	if _, _, err = users[0].client.CreatePost(ctx, &model.Post{
		ChannelId: channelA,
		Message:   message,
		FileIds:   fileIDs,
	}); err != nil {
		return fmt.Errorf("create post: %w", err)
	}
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
// the files in want within timeout, records the result under testName, and returns
// the post's ID on Server B.
func (tr *TestRunner) expectFilesOnB(ctx context.Context, testName, channelB, message string, want map[string][]byte, timeout time.Duration) (string, bool) {
	var postB string
	if err := tr.waitFor(ctx, timeout, func() bool {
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
