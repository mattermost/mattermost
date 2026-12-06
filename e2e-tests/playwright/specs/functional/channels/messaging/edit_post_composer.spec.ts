// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import {expect, test} from '@mattermost/playwright-lib';

/**
 * @objective Verify Escape closes autocomplete and the emoji picker inside the edit box without discarding the edit.
 */
test(
    'MM-T121 Escape closes autocomplete and the emoji picker without closing the edit box',
    {tag: '@messaging'},
    async ({pw}) => {
        const {user, team} = await pw.initSetup();

        // # Post a message and open it for editing
        const {channelsPage} = await pw.testBrowser.login(user);
        await channelsPage.goto(team.name, 'off-topic');
        await channelsPage.toBeVisible();
        await channelsPage.postMessage('Hello World!');
        await channelsPage.centerView.postCreate.input.press('ArrowUp');
        const edit = channelsPage.centerView.postEdit;
        await edit.toBeVisible();

        // # Type @ so user autocomplete opens
        await edit.input.pressSequentially(' @');
        await expect(edit.suggestionList).toBeVisible();

        // # Press Escape
        await edit.input.press('Escape');

        // * Verify the edit box kept the text and the autocomplete closed
        await expect(edit.input).toHaveValue('Hello World! @');
        await expect(edit.suggestionList).not.toBeVisible();

        // # Type ~ so channel autocomplete opens, then press Escape
        await edit.input.pressSequentially(' ~');
        await expect(edit.suggestionList).toBeVisible();
        await edit.input.press('Escape');

        // * Verify the edit box kept the text and the autocomplete closed
        await expect(edit.input).toHaveValue('Hello World! @ ~');
        await expect(edit.suggestionList).not.toBeVisible();

        // # Open the emoji picker from the edit box
        await edit.container.locator('#emojiPickerButton').click();
        await channelsPage.emojiGifPickerPopup.toBeVisible();

        // # Press Escape
        await channelsPage.emojiGifPickerPopup.emojiSearchInput.press('Escape');

        // * Verify the emoji picker closed and the edit box is still open
        await channelsPage.emojiGifPickerPopup.notToBeVisible();
        await edit.toBeVisible();
    },
);

/**
 * @objective Verify editing a post does not change its original timestamp in the center or the thread.
 */
test('MM-T102 Edited post keeps its original timestamp', {tag: '@messaging'}, async ({pw}) => {
    const {user, team} = await pw.initSetup();

    // # Post a message and read its timestamp
    const {channelsPage} = await pw.testBrowser.login(user);
    await channelsPage.goto(team.name, 'off-topic');
    await channelsPage.toBeVisible();
    await channelsPage.postMessage('Checking timestamp');
    const post = await channelsPage.getLastPost();
    const postId = await post.getId();
    await post.hover();
    const original = await post.container.locator('time').getAttribute('dateTime');

    // # Edit the post
    await post.postMenu.openDotMenu();
    await channelsPage.postDotMenu.editMenuItem.click();
    await channelsPage.centerView.postEdit.toBeVisible();
    await channelsPage.centerView.postEdit.input.pressSequentially(' extra');
    await channelsPage.centerView.postEdit.input.press('Enter');
    await post.toBeEdited();

    // * Verify the center timestamp is unchanged
    await post.hover();
    await expect(post.container.locator('time')).toHaveAttribute('dateTime', original ?? '');

    // # Open the thread
    await post.reply();
    await channelsPage.sidebarRight.toBeVisible();

    // * Verify the thread shows the same timestamp
    const rhsPost = await channelsPage.sidebarRight.getPostById(postId);
    await expect(rhsPost.container.locator('time')).toHaveAttribute('dateTime', original ?? '');
});

/**
 * @objective Verify the edit box can be opened immediately after posting and saves the change to that post.
 */
test('MM-T97 Open the edit box immediately after posting', {tag: '@messaging'}, async ({pw}) => {
    const {user, team} = await pw.initSetup();

    // # Post two messages
    const {channelsPage} = await pw.testBrowser.login(user);
    await channelsPage.goto(team.name, 'off-topic');
    await channelsPage.toBeVisible();
    await channelsPage.postMessage('Hello');
    await (await channelsPage.getLastPost()).toContainText('Hello');
    await channelsPage.postMessage('World!');
    const post = await channelsPage.getLastPost();
    const postId = await post.getId();
    await post.toContainText('World!');

    // # Open the edit box with the up arrow and append text
    await channelsPage.centerView.postCreate.input.press('ArrowUp');
    const edit = channelsPage.centerView.postEdit;
    await edit.toBeVisible();
    await expect(edit.input).toHaveValue('World!');
    await edit.input.pressSequentially(' Another new message');
    await edit.input.press('Enter');
    await edit.toNotBeVisible();

    // * Verify the second post has the edited text
    const edited = await channelsPage.centerView.getPostById(postId);
    await edited.toContainText('World! Another new message');
    await edited.toBeEdited();
});

/**
 * @objective Verify cancelling an edit discards the change, and opening the edit box again shows the original message.
 */
test('MM-T5416 Cancelling an edit keeps the original message', {tag: '@messaging'}, async ({pw}) => {
    const {user, team} = await pw.initSetup();
    const message = 'World!';

    // # Post a message and start editing it
    const {channelsPage} = await pw.testBrowser.login(user);
    await channelsPage.goto(team.name, 'off-topic');
    await channelsPage.toBeVisible();
    await channelsPage.postMessage(message);
    const post = await channelsPage.getLastPost();
    await channelsPage.centerView.postCreate.input.press('ArrowUp');
    const edit = channelsPage.centerView.postEdit;
    await edit.toBeVisible();
    await expect(edit.input).toHaveValue(message);

    // # Change the text and press Escape
    await edit.input.pressSequentially(' Another new message');
    await edit.input.press('Escape');

    // * Verify the edit box closed and the post is unchanged
    await edit.toNotBeVisible();
    await post.toContainText(message);
    await expect(post.editedIndicator).toHaveCount(0);

    // # Open the edit box again
    await channelsPage.centerView.postCreate.input.press('ArrowUp');
    await edit.toBeVisible();

    // * Verify it shows the original message
    await expect(edit.input).toHaveValue(message);
});

/**
 * @objective Verify editing a message that contains an @mention warns that the mention will not notify anyone.
 */
test('MM-T121_2 Editing an @mention warns that it will not notify', {tag: '@messaging'}, async ({pw}) => {
    const {user, team} = await pw.initSetup();
    const warning = "Editing this message with an '@mention' will not notify the recipient.";

    // # Post a message and add an @mention in the edit box
    const {channelsPage} = await pw.testBrowser.login(user);
    await channelsPage.goto(team.name, 'off-topic');
    await channelsPage.toBeVisible();
    await channelsPage.postMessage('Hello World!');
    await channelsPage.centerView.postCreate.input.press('ArrowUp');
    const edit = channelsPage.centerView.postEdit;
    await edit.toBeVisible();
    await edit.input.pressSequentially(' @user');
    await edit.input.press('Enter');

    // * Verify the warning is shown and the edit box is still open
    await expect(channelsPage.page.getByText(warning)).toBeVisible();
    await edit.toBeVisible();

    // # Save the edit, open the thread, and edit the post again
    await edit.input.press('Enter');
    const post = await channelsPage.getLastPost();
    await post.toContainText('@user');
    await post.reply();
    await channelsPage.sidebarRight.toBeVisible();
    await channelsPage.centerView.postCreate.input.focus();
    await channelsPage.centerView.postCreate.input.press('ArrowUp');

    // * Verify the warning is shown again
    await expect(channelsPage.page.getByText(warning)).toBeVisible();
});
