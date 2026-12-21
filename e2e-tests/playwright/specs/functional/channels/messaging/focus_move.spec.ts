// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import {CollapsedThreads} from '@mattermost/types/config';

import {expect, test} from '@mattermost/playwright-lib';

/**
 * @objective Verify a character key moves focus back to the main composer after it was moved to Saved or Mentions.
 */
test('MM-T200 Focus move to main input box when a character key is selected', {tag: '@messaging'}, async ({pw}) => {
    const {user, team} = await pw.initSetup();

    // # Post a message so the composer can lose focus
    const {channelsPage, page} = await pw.testBrowser.login(user);
    await channelsPage.goto(team.name, 'off-topic');
    await channelsPage.toBeVisible();
    await channelsPage.postMessage('Hello');
    const input = channelsPage.centerView.postCreate.input;

    // # Open Saved messages, then type a character
    await channelsPage.globalHeader.savedMessagesButton.click();
    await expect(input).not.toBeFocused();
    await page.keyboard.type('A');

    // * Focus and the character land in the main composer
    await expect(input).toBeFocused();
    await expect(input).toHaveValue('A');

    // # Open Recent mentions, then type another character
    await channelsPage.globalHeader.recentMentionsButton.click();
    await expect(input).not.toBeFocused();
    await page.keyboard.type('B');

    // * Focus returns to the main composer and the second character is entered
    await expect(input).toBeFocused();
    await expect(input).toHaveValue(/B/);
});

/**
 * @objective Verify opening a channel from the channel switcher moves focus to the main composer.
 */
test(
    'MM-T204 Focus will move to main input box after a new channel has been opened',
    {tag: '@messaging'},
    async ({pw}) => {
        const {adminClient, user, team} = await pw.initSetup();
        const channel = await adminClient.createPublicChannel(team.id, `Focus ${pw.random.id()}`);
        await adminClient.addToChannel(user.id, channel.id);

        // # Post, open a reply, and focus the reply composer
        const {channelsPage, page} = await pw.testBrowser.login(user);
        await channelsPage.goto(team.name, 'off-topic');
        await channelsPage.toBeVisible();
        await channelsPage.postMessage('new post');
        await (await channelsPage.getLastPost()).reply();
        await channelsPage.sidebarRight.toBeVisible();
        await channelsPage.sidebarRight.postCreate.input.focus();
        await expect(channelsPage.sidebarRight.postCreate.input).toBeFocused();

        // # Open the channel switcher and choose the other channel
        await page.keyboard.press('Control+k');
        await channelsPage.findChannelsModal.toBeVisible();
        await channelsPage.findChannelsModal.input.fill(channel.display_name);
        await expect(channelsPage.findChannelsModal.getResult(channel.name)).toBeVisible();
        await channelsPage.findChannelsModal.input.press('Enter');

        // * The channel opens and the main composer is focused
        await channelsPage.centerView.header.toHaveTitle(channel.display_name);
        await expect(channelsPage.centerView.postCreate.input).toBeFocused();
    },
);

/**
 * @objective Verify the reply composer is focused each time the reply arrow is used, including when the thread is already open.
 */
test('MM-T205 Focus to remain in RHS textbox each time Reply arrow is clicked', {tag: '@messaging'}, async ({pw}) => {
    const {user, team} = await pw.initSetup();

    // # Post and open the reply thread
    const {channelsPage, page} = await pw.testBrowser.login(user);
    await channelsPage.goto(team.name, 'off-topic');
    await channelsPage.toBeVisible();
    await channelsPage.postMessage('new post');
    const post = await channelsPage.getLastPost();
    await post.reply();

    // * The reply composer is focused
    await expect(channelsPage.sidebarRight.postCreate.input).toBeFocused();

    // # Move focus into the thread, then click reply again
    await page.locator('#rhsContainer .post-right__content').click();
    await expect(channelsPage.sidebarRight.postCreate.input).not.toBeFocused();
    await post.reply();

    // * The reply composer is focused again
    await expect(channelsPage.sidebarRight.postCreate.input).toBeFocused();
});

/**
 * @objective Verify the reply composer stays focused when replying to a reply shown in the channel with collapsed threads off.
 */
test(
    'MM-T205 Focus to remain in RHS textbox when replying to reply post in center channel (CRT disabled)',
    {tag: '@messaging'},
    async ({pw}) => {
        const {adminClient, user, team} = await pw.initSetup();
        const patched = await adminClient.patchConfig({ServiceSettings: {CollapsedThreads: CollapsedThreads.DISABLED}});

        try {
            // # Post a root and a reply with collapsed threads disabled
            const {channelsPage, page} = await pw.testBrowser.login(user);
            await channelsPage.goto(team.name, 'off-topic');
            await channelsPage.toBeVisible();
            await channelsPage.postMessage('Thread root message');
            await (await channelsPage.getLastPost()).reply();
            await channelsPage.sidebarRight.postCreate.writeMessage('First reply');
            await channelsPage.sidebarRight.postCreate.sendMessage();
            await channelsPage.sidebarRight.close();

            // * The reply is in the channel
            const reply = await channelsPage.getLastPost();
            await reply.toContainText('First reply');

            // # Reply to that reply, move focus away, and click reply again
            await reply.reply();
            await expect(channelsPage.sidebarRight.postCreate.input).toBeFocused();
            await page.locator('#rhsContainer .post-right__content').click();
            await expect(channelsPage.sidebarRight.postCreate.input).not.toBeFocused();
            await reply.reply();

            // * The reply composer is focused again
            await expect(channelsPage.sidebarRight.postCreate.input).toBeFocused();
        } finally {
            await patched.restore();
        }
    },
);

/**
 * @objective Verify a character key stays in the add-members search after that search has been blurred, and does not focus the composer.
 */
test('MM-T203 Focus does not move when it has already been set elsewhere', {tag: '@messaging'}, async ({pw}) => {
    const {user, team} = await pw.initSetup();

    // # Open Add people for Off-Topic
    const {channelsPage, page} = await pw.testBrowser.login(user);
    await channelsPage.goto(team.name, 'off-topic');
    await channelsPage.toBeVisible();
    await channelsPage.centerView.header.openChannelMenu();
    await page.locator('#channelMembers').click();
    await channelsPage.sidebarRight.addMembersButton.click();
    const modal = channelsPage.getAddPeopleToChannelModal();
    await modal.toBeVisible();
    const search = modal.container.getByRole('combobox', {name: 'Search for people or groups'});

    // * The search box is focused, and a character is typed into it
    await expect(search).toBeFocused();
    await page.keyboard.type('A');
    await expect(search).toHaveValue('A');

    // # Blur the search box and type the character again
    await search.blur();
    await expect(search).not.toBeFocused();
    await page.keyboard.type('A');

    // * Neither the search box nor the main composer takes focus, and the search text is unchanged
    await expect(search).not.toBeFocused();
    await expect(search).toHaveValue('A');
    await expect(channelsPage.centerView.postCreate.input).not.toBeFocused();
});

/**
 * @objective Verify keys that are not characters do not move focus to the main composer.
 */
test('MM-T202 Focus does not move for non-character keys', {tag: '@messaging'}, async ({pw}) => {
    const {user, team} = await pw.initSetup();

    // # Post a message and move focus to Saved messages
    const {channelsPage, page} = await pw.testBrowser.login(user);
    await channelsPage.goto(team.name, 'off-topic');
    await channelsPage.toBeVisible();
    await channelsPage.postMessage('Hello');
    await channelsPage.globalHeader.savedMessagesButton.click();
    const input = channelsPage.centerView.postCreate.input;
    await expect(input).not.toBeFocused();

    // * Non-character keys leave the main composer unfocused
    for (const key of ['NumLock', 'F7', 'Meta', 'ArrowDown', 'PageDown', 'Shift', 'PageUp', 'Enter']) {
        await page.keyboard.press(key);
        await expect(input).not.toBeFocused();
    }
});
