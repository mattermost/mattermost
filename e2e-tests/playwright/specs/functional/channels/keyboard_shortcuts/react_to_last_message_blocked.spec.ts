// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import type {Page} from '@playwright/test';

import {expect, test} from '@mattermost/playwright-lib';
import type {ChannelsPage} from '@mattermost/playwright-lib';

const reactKey = 'Control+Shift+\\';

/**
 * @objective Verify Ctrl+Shift+\ does not move an emoji picker that is already open on an older post onto the latest post.
 */
test(
    'MM-T4059_1 does not retarget the emoji picker when it is already open on another post',
    {tag: '@keyboard_shortcuts'},
    async ({pw}) => {
        const {user, team} = await pw.initSetup();

        // # Post two messages and open the reaction picker on the first
        const {channelsPage, page} = await pw.testBrowser.login(user);
        await channelsPage.goto(team.name, 'off-topic');
        await channelsPage.toBeVisible();
        await channelsPage.postMessage('hello');
        const firstId = await channelsPage.centerView.getLastPostID();
        await channelsPage.postMessage('second message for the shortcut');
        const first = await channelsPage.centerView.getPostById(firstId);
        await first.openReactionPicker();
        await channelsPage.reactionEmojiPicker.toBeVisible();

        // # Press the react shortcut, then choose smile in the picker that is already open
        await page.keyboard.press(reactKey);
        await channelsPage.reactionEmojiPicker.clickEmoji('smile');

        // * Verify the latest post did not receive the reaction
        const latest = await channelsPage.getLastPost();
        await expect(latest.container.getByRole('button', {name: /smile/i})).toHaveCount(0);
    },
);

/**
 * @objective Verify Ctrl+Shift+\ does not open the emoji picker when the latest post has been scrolled out of view.
 */
test(
    'MM-T4059_2 does not open the emoji picker when the latest post is scrolled out of view',
    {tag: '@keyboard_shortcuts'},
    async ({pw}) => {
        const {user, team} = await pw.initSetup();
        const {channelsPage, page} = await pw.testBrowser.login(user);
        await channelsPage.goto(team.name, 'off-topic');
        await channelsPage.toBeVisible();
        await channelsPage.postMessage('hello');

        // # Add enough posts to scroll, then scroll the latest post out of view
        const filler = 'scrolled line '.repeat(40);
        for (let count = 0; count < 8; count++) {
            await channelsPage.postMessage(`${filler}${count}`);
        }
        await channelsPage.postMessage('last visible candidate');
        const latest = await channelsPage.getLastPost();
        await page.locator('#postListScrollContainer').evaluate((element) => {
            element.scrollTop = 0;
        });
        await page.keyboard.press(reactKey);

        // * Verify the picker stays closed and the latest post has no reaction
        await expect(channelsPage.reactionEmojiPicker.container).not.toBeVisible();
        await expect(latest.container.getByLabel('reactions')).toHaveCount(0);
    },
);

/**
 * @objective Verify Ctrl+Shift+\ does not open the emoji picker while a modal is open.
 */
test('MM-T4059_3 does not open the emoji picker while a modal is open', {tag: '@keyboard_shortcuts'}, async ({pw}) => {
    const {user, team} = await pw.initSetup();
    const {channelsPage, page} = await pw.testBrowser.login(user);
    await channelsPage.goto(team.name, 'off-topic');
    await channelsPage.toBeVisible();
    await channelsPage.postMessage('hello');

    // # About Mattermost
    const about = await channelsPage.globalHeader.openAbout();

    // * Verify the shortcut does not open the emoji picker
    await assertPickerStaysClosed(page, channelsPage);
    await about.close();

    // # Settings
    const settings = await channelsPage.openSettings();
    await assertPickerStaysClosed(page, channelsPage);
    await settings.close();

    // # Invite people
    await channelsPage.sidebarLeft.teamMenuButton.click();
    await channelsPage.teamMenu.clickInvitePeople();
    const invite = await channelsPage.getInvitePeopleModal(team.display_name);
    await invite.toBeVisible();
    await assertPickerStaysClosed(page, channelsPage);
    await invite.close();
});

/**
 * @objective Verify Ctrl+Shift+\ does not open the emoji picker while a menu is open.
 */
test('MM-T4059_4 does not open the emoji picker while a menu is open', {tag: '@keyboard_shortcuts'}, async ({pw}) => {
    const {user, team} = await pw.initSetup();
    const {channelsPage, page} = await pw.testBrowser.login(user);
    await channelsPage.goto(team.name, 'off-topic');
    await channelsPage.toBeVisible();
    await channelsPage.postMessage('hello');

    // # Channel menu
    await channelsPage.openChannelMenu();

    // * Verify the shortcut does not open the emoji picker
    await assertPickerStaysClosed(page, channelsPage);
    await page.keyboard.press('Escape');

    // # Team menu
    await channelsPage.sidebarLeft.teamMenuButton.click();
    await channelsPage.teamMenu.toBeVisible();
    await assertPickerStaysClosed(page, channelsPage);
    await expect(channelsPage.reactionEmojiPicker.container).not.toBeVisible();
});

/**
 * @objective Verify Ctrl+Shift+\ does not open the emoji picker while saved messages are fully expanded.
 */
test(
    'MM-T4059_5 does not open the emoji picker while saved messages are expanded',
    {tag: '@keyboard_shortcuts'},
    async ({pw}) => {
        const {user, team} = await pw.initSetup();
        const {channelsPage, page} = await pw.testBrowser.login(user);
        await channelsPage.goto(team.name, 'off-topic');
        await channelsPage.toBeVisible();
        await channelsPage.postMessage('hello');

        // # Open saved messages and expand the sidebar
        await channelsPage.globalHeader.openSavedMessages();
        await channelsPage.sidebarRight.toBeVisible();
        await channelsPage.sidebarRight.expand();
        await page.keyboard.press(reactKey);

        // * Verify the picker stays closed
        await expect(channelsPage.reactionEmojiPicker.container).not.toBeVisible();

        // # Collapse, expand again, and press the shortcut once more
        await channelsPage.sidebarRight.collapse();
        await channelsPage.sidebarRight.expand();
        await page.keyboard.press(reactKey);
        await expect(channelsPage.reactionEmojiPicker.container).not.toBeVisible();
        await channelsPage.sidebarRight.collapse();
    },
);

/**
 * @objective Verify Ctrl+Shift+\ does not open the emoji picker for a system message, an empty channel, or an archived channel.
 */
test(
    'MM-T4059_6 does not open the emoji picker for a system message or an archived channel',
    {tag: '@keyboard_shortcuts'},
    async ({pw}) => {
        const {adminClient, adminUser, team} = await pw.initSetup();
        const channel = await adminClient.createPublicChannel(team.id, 'System Only');

        // # Open a new channel whose only post is the join message
        const {channelsPage, page} = await pw.testBrowser.login(adminUser);
        await channelsPage.goto(team.name, channel.name);
        await channelsPage.toBeVisible();
        await expect(channelsPage.centerView.postViews).toHaveCount(1);
        await page.keyboard.press(reactKey);

        // * Verify the picker stays closed for the system message
        await expect(channelsPage.reactionEmojiPicker.container).not.toBeVisible();

        // # Delete the system message and press the shortcut in the empty channel
        const systemPost = await channelsPage.getLastPost();
        await systemPost.hover();
        await systemPost.postMenu.openDotMenu();
        await channelsPage.postDotMenu.deleteMenuItem.click();
        await channelsPage.deletePostModal.confirm();
        await page.keyboard.press(reactKey);
        await expect(channelsPage.reactionEmojiPicker.container).not.toBeVisible();

        // # Post, archive the channel, and press the shortcut
        await channelsPage.postMessage('one message');
        await adminClient.deleteChannel(channel.id);
        await channelsPage.goto(team.name, channel.name);
        await page.keyboard.press(reactKey);

        // * Verify the picker stays closed
        await expect(channelsPage.reactionEmojiPicker.container).not.toBeVisible();
    },
);

async function assertPickerStaysClosed(page: Page, channelsPage: ChannelsPage) {
    await page.keyboard.press(reactKey);
    await expect(channelsPage.reactionEmojiPicker.container).not.toBeVisible();
}
