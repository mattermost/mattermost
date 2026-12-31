// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import {expect, test} from '@mattermost/playwright-lib';

/**
 * @objective Verify Ctrl+Shift+M opens Recent Mentions for username mentions and not for @here, @all, or @channel.
 */
test('MM-T1253 opens Recent Mentions with Ctrl+Shift+M', {tag: '@keyboard_shortcuts'}, async ({pw}) => {
    const {adminClient, user, team} = await pw.initSetup();
    const [other] = await adminClient.createUsers(team.id, 1, 'other');
    const channel = await adminClient.createPublicChannel(team.id, 'Mentions');
    await adminClient.addToChannel(user.id, channel.id);
    await adminClient.addToChannel(other.id, channel.id);
    const dm = await adminClient.createDirectChannel([user.id, other.id]);
    const mention = `mention @${user.username}`;

    // # Mention the user from a direct message and from the channel, then post channel-wide mentions
    await adminClient.createPost({channel_id: dm.id, user_id: user.id, message: `${mention} from DM channel`});
    await adminClient.createPost({channel_id: channel.id, user_id: user.id, message: `${mention} from channel`});
    await adminClient.createPost({channel_id: channel.id, user_id: user.id, message: `${mention} using suggestion`});
    await adminClient.createPost({channel_id: channel.id, user_id: user.id, message: 'mention @here'});
    await adminClient.createPost({channel_id: channel.id, user_id: user.id, message: 'mention @all'});
    await adminClient.createPost({channel_id: channel.id, user_id: user.id, message: 'mention @channel'});

    // # Open Recent Mentions with the shortcut
    const {channelsPage, page} = await pw.testBrowser.login(user);
    await channelsPage.goto(team.name, channel.name);
    await channelsPage.toBeVisible();
    await page.keyboard.press('Control+Shift+M');

    // * Verify Recent Mentions lists the three username mentions
    await expect(channelsPage.sidebarRight.container).toContainText('Recent Mentions');
    await expect(channelsPage.searchResultsPanel.getResultItems()).toHaveCount(3);
    await expect(channelsPage.sidebarRight.searchItemsContainer.getByText(`@${user.username}`).first()).toBeVisible();
});

/**
 * @objective Verify Ctrl+Shift+. expands and collapses the right sidebar when a thread is already open.
 */
test(
    'MM-T4452 expands and collapses the right sidebar when a thread is open',
    {tag: '@keyboard_shortcuts'},
    async ({pw}) => {
        const {user, team} = await pw.initSetup();

        // # Open a reply thread
        const {channelsPage, page} = await pw.testBrowser.login(user);
        await channelsPage.goto(team.name, 'town-square');
        await channelsPage.toBeVisible();
        await channelsPage.postMessage('thread root');
        const post = await channelsPage.getLastPost();
        await post.reply();
        await channelsPage.sidebarRight.toBeVisible();

        // # Expand the sidebar
        await page.keyboard.press('Control+Shift+.');

        // * Verify the sidebar is expanded
        await expect(channelsPage.sidebarRight.container).toHaveClass(/sidebar--right--expanded/);

        // # Collapse the sidebar
        await page.keyboard.press('Control+Shift+.');

        // * Verify the sidebar stays open and is no longer expanded
        await channelsPage.sidebarRight.toBeVisible();
        await expect(channelsPage.sidebarRight.container).not.toHaveClass(/sidebar--right--expanded/);
    },
);

/**
 * @objective Verify Ctrl+Shift+. opens a collapsed right sidebar from a closed state, then expands and collapses it.
 */
test(
    'MM-T4452 opens, expands, and collapses the right sidebar from a closed state',
    {tag: '@keyboard_shortcuts'},
    async ({pw}) => {
        const {user, team} = await pw.initSetup();

        // # Press the shortcut with the sidebar closed
        const {channelsPage, page} = await pw.testBrowser.login(user);
        await channelsPage.goto(team.name, 'town-square');
        await channelsPage.toBeVisible();
        await channelsPage.centerView.postCreate.input.focus();
        await page.keyboard.press('Control+Shift+.');

        // * Verify the sidebar opens collapsed
        await channelsPage.sidebarRight.toBeVisible();
        await expect(channelsPage.sidebarRight.container).not.toHaveClass(/sidebar--right--expanded/);

        // # Expand, then collapse
        await page.keyboard.press('Control+Shift+.');
        await expect(channelsPage.sidebarRight.container).toHaveClass(/sidebar--right--expanded/);
        await page.keyboard.press('Control+Shift+.');

        // * Verify the sidebar is collapsed again
        await channelsPage.sidebarRight.toBeVisible();
        await expect(channelsPage.sidebarRight.container).not.toHaveClass(/sidebar--right--expanded/);
    },
);

/**
 * @objective Verify Ctrl+Alt+I toggles the channel info sidebar open and closed.
 */
test('MM-T4775 toggles channel info with Ctrl+Alt+I', {tag: '@keyboard_shortcuts'}, async ({pw}) => {
    const {user, team} = await pw.initSetup();
    const {channelsPage, page} = await pw.testBrowser.login(user);
    await channelsPage.goto(team.name, 'town-square');
    await channelsPage.toBeVisible();
    await expect(channelsPage.centerView.channelIntro).toBeVisible();

    // # Open channel info
    await page.keyboard.press('Control+Alt+I');

    // * Verify the info sidebar is shown
    await channelsPage.sidebarRight.toBeVisible();
    await expect(channelsPage.sidebarRight.container.getByText('Info', {exact: true})).toBeVisible();

    // # Press the shortcut again
    await page.keyboard.press('Control+Alt+I');

    // * Verify the info sidebar closes
    await expect(channelsPage.sidebarRight.container).not.toBeVisible();
});

/**
 * @objective Verify Ctrl+Shift+K opens the Direct Messages dialog and pressing it again closes the dialog.
 */
test('MM-T1278 opens and closes Direct Messages with Ctrl+Shift+K', {tag: '@keyboard_shortcuts'}, async ({pw}) => {
    const {user, team} = await pw.initSetup();

    // # Open Direct Messages
    const {channelsPage, page} = await pw.testBrowser.login(user);
    await channelsPage.goto(team.name, 'town-square');
    await channelsPage.toBeVisible();
    await channelsPage.centerView.postCreate.input.focus();
    await page.keyboard.press('Control+Shift+K');

    // * Verify the Direct Messages dialog is open
    await channelsPage.directChannelsModal.toBeVisible();

    // # Press the shortcut again
    await page.keyboard.press('Control+Shift+K');

    // * Verify the dialog closes
    await expect(channelsPage.directChannelsModal.container).not.toBeVisible();
});
