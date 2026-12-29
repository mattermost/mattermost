// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import path from 'node:path';

import {assetPath, expect, test} from '@mattermost/playwright-lib';

/**
 * @objective Verify Up arrow does not open edit when the user has not posted in the channel.
 */
test('MM-T1235 does not open edit when the user has not posted', {tag: '@keyboard_shortcuts'}, async ({pw}) => {
    const {adminClient, user, team} = await pw.initSetup();
    const [other] = await adminClient.createUsers(team.id, 1, 'other');
    const channel = await adminClient.getChannelByName(team.id, 'town-square');
    await adminClient.createPost({channel_id: channel.id, user_id: other.id, message: 'Test message from User 2'});

    // # Open the channel, where only the other user has posted, and press Up
    const {channelsPage, page} = await pw.testBrowser.login(user);
    await channelsPage.goto(team.name, 'town-square');
    await channelsPage.toBeVisible();
    await channelsPage.centerView.waitUntilLastPostContains('Test message from User 2');
    await channelsPage.centerView.postCreate.input.focus();
    await page.keyboard.press('ArrowUp');

    // * Verify edit does not open
    await expect(channelsPage.centerView.postEdit.input).not.toBeVisible();
});

/**
 * @objective Verify Up arrow edits the user's own previous post when a later post is from someone else.
 */
test('MM-T1236 edits the user own previous post with Up arrow', {tag: '@keyboard_shortcuts'}, async ({pw}) => {
    const {adminClient, user, team} = await pw.initSetup();
    const [other] = await adminClient.createUsers(team.id, 1, 'other');
    const channel = await adminClient.getChannelByName(team.id, 'town-square');
    const ownMessage = 'Test message from User 1';

    // # Post as the user, then have someone else post afterwards
    const {channelsPage, page} = await pw.testBrowser.login(user);
    await channelsPage.goto(team.name, 'town-square');
    await channelsPage.toBeVisible();
    await channelsPage.postMessage(ownMessage);
    await adminClient.createPost({channel_id: channel.id, user_id: other.id, message: 'Test message from User 2'});
    await channelsPage.centerView.waitUntilLastPostContains('Test message from User 2');

    // # Press Up
    await channelsPage.centerView.postCreate.input.focus();
    await page.keyboard.press('ArrowUp');

    // * Verify edit opens on the user's own message
    await channelsPage.centerView.postEdit.toBeVisible();
    await expect(channelsPage.centerView.postEdit.input).toHaveValue(ownMessage);
});

/**
 * @objective Verify Up arrow in a thread edits the latest reply.
 */
test('MM-T1261 edits the latest reply with Up arrow', {tag: '@keyboard_shortcuts'}, async ({pw}) => {
    const {user, team} = await pw.initSetup();
    const reply = 'Well, hello there.';

    // # Post a root message and a reply
    const {channelsPage, page} = await pw.testBrowser.login(user);
    await channelsPage.goto(team.name, 'town-square');
    await channelsPage.toBeVisible();
    await channelsPage.postMessage('Hello World');
    const root = await channelsPage.getLastPost();
    await root.reply();
    await channelsPage.sidebarRight.postMessage(reply);

    // # Press Up from the reply box
    await channelsPage.sidebarRight.postCreate.input.focus();
    await page.keyboard.press('ArrowUp');

    // * Verify the reply opens for edit
    await channelsPage.sidebarRight.postEdit.toBeVisible();
    await expect(channelsPage.sidebarRight.postEdit.input).toHaveValue(reply);
});

/**
 * @objective Verify Up arrow skips an ephemeral slash-command error and edits the previous regular post.
 */
test(
    'MM-T1264 edits the previous regular post when the latest message is ephemeral',
    {tag: '@keyboard_shortcuts'},
    async ({pw}) => {
        const {user, team} = await pw.initSetup();
        const message = 'Hello World';

        // # Post a message, then a /code command with no body
        const {channelsPage, page} = await pw.testBrowser.login(user);
        await channelsPage.goto(team.name, 'town-square');
        await channelsPage.toBeVisible();
        await channelsPage.postMessage(message);
        await channelsPage.postMessage('/code ');

        // * Verify the ephemeral error is shown
        await expect(channelsPage.centerView.container.getByText('(Only visible to you)')).toBeVisible();
        await expect(
            channelsPage.centerView.container.getByText('A message must be provided with the /code command.', {
                exact: true,
            }),
        ).toBeVisible();

        // # Press Up
        await page.keyboard.press('ArrowUp');

        // * Verify edit opens on the regular message
        await channelsPage.centerView.postEdit.toBeVisible();
        await expect(channelsPage.centerView.postEdit.input).toHaveValue(message);
    },
);

/**
 * @objective Verify Up arrow skips a system message and edits the previous regular post.
 */
test(
    'MM-T1265 edits the previous regular post when the latest message is a system message',
    {tag: '@keyboard_shortcuts'},
    async ({pw}) => {
        const {adminClient, user, team} = await pw.initSetup();
        const channel = await adminClient.getChannelByName(team.id, 'off-topic');
        const message = 'Test message';
        const header = `New Header ${pw.random.id()}`;

        // # Post a message, then change the channel header so a system message is last
        const {channelsPage, page} = await pw.testBrowser.login(user);
        await channelsPage.goto(team.name, 'off-topic');
        await channelsPage.toBeVisible();
        await channelsPage.postMessage(message);
        await adminClient.patchChannel(channel.id, {header});
        await channelsPage.centerView.waitUntilLastPostContains(header);

        // # Press Up
        await channelsPage.centerView.postCreate.input.focus();
        await page.keyboard.press('ArrowUp');

        // * Verify edit opens on the regular message
        await channelsPage.centerView.postEdit.toBeVisible();
        await expect(channelsPage.centerView.postEdit.input).toHaveValue(message);
    },
);

/**
 * @objective Verify Up arrow can replace a posted code block with another code block.
 */
test('MM-T1269 edits a code block with Up arrow', {tag: '@keyboard_shortcuts'}, async ({pw}) => {
    const {user, team} = await pw.initSetup();
    const {channelsPage, page} = await pw.testBrowser.login(user);
    await channelsPage.goto(team.name, 'town-square');
    await channelsPage.toBeVisible();

    // # Compose and post a fenced code block
    const input = channelsPage.centerView.postCreate.input;
    await input.focus();
    await input.pressSequentially('```');
    await page.keyboard.press('Shift+Enter');
    await input.pressSequentially('codeblock1');
    await page.keyboard.press('Shift+Enter');
    await input.pressSequentially('```');
    await channelsPage.centerView.postCreate.sendMessage();
    await channelsPage.centerView.waitUntilLastPostContains('codeblock1');

    // # Press Up and replace the code block
    await input.focus();
    await page.keyboard.press('ArrowUp');
    const edit = channelsPage.centerView.postEdit;
    await edit.toBeVisible();
    await edit.input.fill('');
    await edit.input.pressSequentially('```');
    await page.keyboard.press('Shift+Enter');
    await edit.input.pressSequentially('codeblock2');
    await page.keyboard.press('Shift+Enter');
    await edit.input.pressSequentially('```');
    await edit.sendMessage();

    // * Verify the post shows the edited code
    await channelsPage.centerView.waitUntilLastPostContains('codeblock2');
});

/**
 * @objective Verify Up arrow can add text to a post that was sent with only an attachment.
 */
test('MM-T1270 edits an attachment-only post with Up arrow', {tag: '@keyboard_shortcuts'}, async ({pw}) => {
    const {user, team} = await pw.initSetup();
    const {channelsPage, page} = await pw.testBrowser.login(user);
    await channelsPage.goto(team.name, 'town-square');
    await channelsPage.toBeVisible();

    // # Send a file with no message text
    const postCreate = channelsPage.centerView.postCreate;
    await postCreate.container.locator('input[type="file"]').setInputFiles(path.join(assetPath, 'mattermost.png'));
    await postCreate.waitUntilFilePreviewContains(['mattermost.png']);
    await expect(postCreate.sendMessageButton).toBeEnabled();
    await postCreate.sendMessageButton.click();
    let post = await channelsPage.getLastPost();
    await expect(post.getFileAttachmentThumbnail('mattermost.png')).toBeVisible();
    await expect(post.editedIndicator).toHaveCount(0);

    // # Press Up, add text, and save
    await postCreate.input.focus();
    await page.keyboard.press('ArrowUp');
    await channelsPage.centerView.postEdit.toBeVisible();
    await channelsPage.centerView.postEdit.input.fill('Test');
    await channelsPage.centerView.postEdit.sendMessage();

    // * Verify the text, the attachment, and the edited marker
    post = await channelsPage.getLastPost();
    await post.toContainText('Test');
    await expect(post.getFileAttachmentThumbnail('mattermost.png')).toBeVisible();
    await post.toBeEdited();
});

/**
 * @objective Verify clearing an Up-arrow edit deletes a text post, and a post removed by its author shows as deleted.
 */
test('MM-T1271_1 deletes a text post when an Up-arrow edit is cleared', {tag: '@keyboard_shortcuts'}, async ({pw}) => {
    const {adminClient, user, team} = await pw.initSetup();
    const [other] = await adminClient.createUsers(team.id, 1, 'other');
    const channel = await adminClient.createPublicChannel(team.id, 'Delete Edit');
    await adminClient.addToChannel(user.id, channel.id);
    await adminClient.addToChannel(other.id, channel.id);
    const message = 'Message to be deleted';

    // # Post a message and clear it from the Up-arrow edit
    const {channelsPage, page} = await pw.testBrowser.login(user);
    await channelsPage.goto(team.name, channel.name);
    await channelsPage.toBeVisible();
    await channelsPage.postMessage(message);
    const postId = await channelsPage.centerView.getLastPostID();
    await channelsPage.centerView.postCreate.input.focus();
    await page.keyboard.press('ArrowUp');
    await expect(channelsPage.centerView.postEdit.input).toHaveValue(message);
    await channelsPage.centerView.postEdit.input.fill('');
    await channelsPage.centerView.postEdit.sendMessage();

    // * Verify the delete confirmation removes the post
    await channelsPage.deletePostModal.toBeVisible();
    await channelsPage.deletePostModal.confirm();
    await expect(channelsPage.centerView.postById(postId)).toHaveCount(0);

    // # Have the other user post, then delete that post
    const otherPost = await adminClient.createPost({channel_id: channel.id, user_id: other.id, message});
    await channelsPage.centerView.waitUntilLastPostContains(message);
    await adminClient.deletePost(otherPost.id);

    // * Verify the deleted post is shown as deleted
    const deleted = await channelsPage.centerView.getPostById(otherPost.id);
    await deleted.toBeDeleted(message);
});

/**
 * @objective Verify clearing the text of an Up-arrow edit keeps a post that still has an attachment, and marks it edited.
 */
test(
    'MM-T1271_2 keeps an attachment when an Up-arrow edit clears the text',
    {tag: '@keyboard_shortcuts'},
    async ({pw}) => {
        const {adminClient, user, team} = await pw.initSetup();
        const [other] = await adminClient.createUsers(team.id, 1, 'other');
        const channel = await adminClient.createPublicChannel(team.id, 'Keep File');
        await adminClient.addToChannel(user.id, channel.id);
        await adminClient.addToChannel(other.id, channel.id);
        const message = 'This is a message';

        // # Post a message with an attachment and clear the text in edit
        const {channelsPage, page} = await pw.testBrowser.login(user);
        await channelsPage.goto(team.name, channel.name);
        await channelsPage.toBeVisible();
        await channelsPage.postMessage(message, ['mattermost.png']);
        await channelsPage.centerView.postCreate.input.focus();
        await page.keyboard.press('ArrowUp');
        await channelsPage.centerView.postEdit.input.fill('');
        await channelsPage.centerView.postEdit.sendMessage();

        // * Verify the post is not deleted, the file remains, and it is marked edited
        await expect(channelsPage.deletePostModal.container).not.toBeVisible();
        const post = await channelsPage.getLastPost();
        await expect(post.getFileAttachmentThumbnail('mattermost.png')).toBeVisible();
        await post.toBeEdited();

        // * Verify the other user sees the same edited attachment
        const {channelsPage: otherPage} = await pw.testBrowser.login(other);
        await otherPage.goto(team.name, channel.name);
        await otherPage.toBeVisible();
        const otherView = await otherPage.getLastPost();
        await expect(otherView.getFileAttachmentThumbnail('mattermost.png')).toBeVisible();
        await otherView.toBeEdited();
    },
);

/**
 * @objective Verify clearing an Up-arrow edit of a reply deletes that reply.
 */
test('MM-T1272 deletes a reply when an Up-arrow edit is cleared', {tag: '@keyboard_shortcuts'}, async ({pw}) => {
    const {user, team} = await pw.initSetup();
    const reply = 'Reply from User 1';

    // # Post a root message and a reply
    const {channelsPage, page} = await pw.testBrowser.login(user);
    await channelsPage.goto(team.name, 'town-square');
    await channelsPage.toBeVisible();
    await channelsPage.postMessage('Test message from User 1');
    const root = await channelsPage.getLastPost();
    await root.reply();
    await channelsPage.sidebarRight.postMessage(reply);

    // # Press Up in the reply box, clear the text, and confirm delete
    await channelsPage.sidebarRight.postCreate.input.focus();
    await page.keyboard.press('ArrowUp');
    await channelsPage.sidebarRight.postEdit.toBeVisible();
    await channelsPage.sidebarRight.postEdit.input.fill('');
    await page.keyboard.press('Enter');
    await channelsPage.deletePostModal.toBeVisible();
    await channelsPage.deletePostModal.confirm();

    // * Verify the reply is gone
    await expect(channelsPage.sidebarRight.container.getByText(reply)).toHaveCount(0);
});
