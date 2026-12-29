// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import {CollapsedThreads} from '@mattermost/types/config';

import {expect, test} from '@mattermost/playwright-lib';
import type {ChannelsPage, PlaywrightExtended} from '@mattermost/playwright-lib';

import {categoryHeaderButton, expectChannelMuted, menuItem, openSidebarChannelMenu} from './sidebar_helpers';

/**
 * Sets up Collapsed Reply Threads as user-selectable and off by default, then logs a new user in.
 */
async function setup(pw: PlaywrightExtended) {
    const {adminClient, userClient, team, user} = await pw.initSetup();
    await adminClient.patchConfig({
        ServiceSettings: {ThreadAutoFollow: true, CollapsedThreads: CollapsedThreads.DEFAULT_OFF},
    });

    const {channelsPage, page} = await pw.testBrowser.login(user);
    await channelsPage.goto(team.name, 'town-square');
    await channelsPage.toBeVisible();

    return {adminClient, userClient, team, user, channelsPage, page};
}

/**
 * Has the user create a public channel and, if a message is given, another user post it.
 */
async function createChannel(
    pw: PlaywrightExtended,
    context: Awaited<ReturnType<typeof setup>>,
    channelName: string,
    message?: string,
) {
    const {adminClient, userClient, team, channelsPage} = context;
    const channel = await userClient.createChannel(
        pw.random.channel({teamId: team.id, name: channelName, displayName: channelName, type: 'O', unique: false}),
    );

    // Wait for the channel to show up before posting, so that the post makes it unread
    await expect(channelsPage.sidebarLeft.item(channel.name)).toBeVisible();
    if (message) {
        await adminClient.createPost({channel_id: channel.id, message});
    }

    return channel;
}

async function expectAllCategoriesState(channelsPage: ChannelsPage, filtered: boolean) {
    const region = channelsPage.page.getByRole('application', {name: 'channel sidebar region'});
    if (filtered) {
        await expect(region.getByText('UNREADS', {exact: true})).toBeVisible();
        await expect(region.getByRole('button', {name: 'CHANNELS', exact: true})).toHaveCount(0);
        await expect(region.getByRole('button', {name: 'DIRECT MESSAGES', exact: true})).toHaveCount(0);
    } else {
        await expect(region.getByText('UNREADS', {exact: true})).toHaveCount(0);
        await expect(region.getByRole('button', {name: 'CHANNELS', exact: true})).toBeVisible();
        await expect(region.getByRole('button', {name: 'DIRECT MESSAGES', exact: true})).toBeVisible();
    }
}

async function enableUnreadFilter(channelsPage: ChannelsPage) {
    await channelsPage.sidebarLeft.toggleUnreadsFilter();
    await expect(categoryHeaderButton(channelsPage, 'UNREADS')).toBeVisible();
}

async function disableUnreadFilter(channelsPage: ChannelsPage) {
    await channelsPage.sidebarLeft.toggleUnreadsFilter();
    await expect(categoryHeaderButton(channelsPage, 'UNREADS')).toHaveCount(0);
}

/**
 * @objective Verify the sidebar shows all categories or only unreads depending on the state of the unread filter.
 */
test(
    'MM-T3441 should change the filter label when the unread filter changes state',
    {tag: '@channel_sidebar'},
    async ({pw}) => {
        const {channelsPage} = await setup(pw);

        // * Verify the unread filter is in the all channels state
        await expectAllCategoriesState(channelsPage, false);

        // # Enable the unread filter
        await enableUnreadFilter(channelsPage);

        // * Verify the unread filter is in the filter by unread state
        await expectAllCategoriesState(channelsPage, true);

        // # Disable the unread filter
        await disableUnreadFilter(channelsPage);

        // * Verify the unread filter is back in the all channels state
        await expectAllCategoriesState(channelsPage, false);
    },
);

/**
 * @objective Verify the state of the unread filter is not persisted on reload.
 */
test(
    'MM-T3442 should not persist the state of the unread filter on reload',
    {tag: '@channel_sidebar'},
    async ({pw}) => {
        const {channelsPage, page} = await setup(pw);

        // * Verify all categories are visible
        await expect(categoryHeaderButton(channelsPage, 'CHANNELS')).toBeVisible();
        await expect(categoryHeaderButton(channelsPage, 'DIRECT MESSAGES')).toBeVisible();

        // # Enable the unread filter and reload the page
        await enableUnreadFilter(channelsPage);
        await page.reload();
        await channelsPage.toBeVisible();

        // * Verify all categories are visible again
        await expect(categoryHeaderButton(channelsPage, 'CHANNELS')).toBeVisible();
        await expect(categoryHeaderButton(channelsPage, 'DIRECT MESSAGES')).toBeVisible();
    },
);

/**
 * @objective Verify only unread channels are shown while the unread filter is enabled.
 */
test('MM-T3443 should only show unread channels with filter enabled', {tag: '@channel_sidebar'}, async ({pw}) => {
    const context = await setup(pw);
    const {channelsPage} = context;
    const sidebar = channelsPage.sidebarLeft;
    const id = pw.random.id();

    // # Create a read channel and an unread channel
    const readChannel = await createChannel(pw, context, `read${id}`);
    const unreadChannel = await createChannel(pw, context, `unread${id}`, 'test');

    // * Verify the channels are correctly read and unread
    await sidebar.assertItemRead(readChannel.name);
    await sidebar.assertItemUnread(unreadChannel.name);

    // # Enable the unread filter
    await enableUnreadFilter(channelsPage);

    // * Verify the read channel has been hidden and the unread channel is still visible
    await expect(sidebar.container.locator(`#sidebarItem_${readChannel.name}`)).toHaveCount(0);
    await expect(sidebar.item(unreadChannel.name)).toBeVisible();
    await sidebar.assertItemUnread(unreadChannel.name);

    // # Disable the unread filter
    await disableUnreadFilter(channelsPage);

    // * Verify the read channel has reappeared
    await expect(sidebar.item(readChannel.name)).toBeVisible();
    await sidebar.assertItemRead(readChannel.name);
});

/**
 * @objective Verify the current channel is always shown while the unread filter is enabled, even if it is not unread.
 */
test(
    'MM-T3444 should always show the current channel, even if it is not unread',
    {tag: '@channel_sidebar'},
    async ({pw}) => {
        const {channelsPage} = await setup(pw);
        const sidebar = channelsPage.sidebarLeft;

        // # Switch to Town Square
        await sidebar.goToItem('town-square');
        await channelsPage.centerView.header.toHaveTitle('Town Square');

        // * Verify Town Square is visible and not unread
        await expect(sidebar.item('town-square')).toBeVisible();
        await sidebar.assertItemRead('town-square');

        // # Enable the unread filter
        await enableUnreadFilter(channelsPage);

        // * Verify Town Square is still visible
        await expect(sidebar.item('town-square')).toBeVisible();
        await sidebar.assertItemRead('town-square');

        // # Disable the unread filter
        await disableUnreadFilter(channelsPage);
    },
);

/**
 * @objective Verify channels are hidden by the unread filter once they have been read.
 */
test('MM-T3445 should hide channels once they have been read', {tag: '@channel_sidebar'}, async ({pw}) => {
    const context = await setup(pw);
    const {channelsPage} = context;
    const sidebar = channelsPage.sidebarLeft;
    const id = pw.random.id();

    // # Create two unread channels
    const channel1 = await createChannel(pw, context, `channel1${id}`, 'test');
    const channel2 = await createChannel(pw, context, `channel2${id}`, 'test');

    // # Enable the unread filter
    await enableUnreadFilter(channelsPage);

    // * Verify both channels are visible and unread
    await expect(sidebar.item(channel1.name)).toBeVisible();
    await sidebar.assertItemUnread(channel1.name);
    await expect(sidebar.item(channel2.name)).toBeVisible();
    await sidebar.assertItemUnread(channel2.name);

    // # Visit the first channel
    await sidebar.goToItem(channel1.name);

    // * Verify both channels are still visible, the first one now read
    await expect(sidebar.item(channel1.name)).toBeVisible();
    await sidebar.assertItemRead(channel1.name);
    await sidebar.assertItemUnread(channel2.name);

    // # Visit the second channel
    await sidebar.goToItem(channel2.name);

    // * Verify the first channel has disappeared
    await expect(sidebar.container.locator(`#sidebarItem_${channel1.name}`)).toHaveCount(0);
    await expect(sidebar.item(channel2.name)).toBeVisible();
    await sidebar.assertItemRead(channel2.name);

    // # Disable the unread filter
    await disableUnreadFilter(channelsPage);
});

/**
 * @objective Verify muted channels are only shown by the unread filter when they have a mention.
 */
test('MM-T3446 should only show unread channels with filter enabled', {tag: '@channel_sidebar'}, async ({pw}) => {
    const context = await setup(pw);
    const {adminClient, user, channelsPage} = context;
    const sidebar = channelsPage.sidebarLeft;
    const id = pw.random.id();

    // # Create two channels, mute them and have another user post in them
    const mentionedChannel = await createChannel(pw, context, `mentioned${id}`);
    const unreadChannel = await createChannel(pw, context, `muted${id}`);

    for (const [channel, message] of [
        [mentionedChannel, `@${user.username}`],
        [unreadChannel, 'test'],
    ] as const) {
        // # Open the channel menu and mute the channel
        const menu = await openSidebarChannelMenu(channelsPage, channel.name);
        await menuItem(menu, 'Mute Channel').click();
        await expectChannelMuted(channelsPage, channel.name, true);

        // # Go to Town Square and have another user post in the channel
        await sidebar.goToItem('town-square');
        await adminClient.createPost({channel_id: channel.id, message});
    }

    // * Verify the first channel has a mention and is muted
    await sidebar.assertItemUnread(mentionedChannel.name);
    await expectChannelMuted(channelsPage, mentionedChannel.name, true);
    await expect(sidebar.item(mentionedChannel.name).locator('.badge')).toBeVisible();

    // * Verify the second channel does not have a mention and is muted
    await sidebar.assertItemRead(unreadChannel.name);
    await expectChannelMuted(channelsPage, unreadChannel.name, true);
    await expect(sidebar.item(unreadChannel.name).locator('.badge')).toHaveCount(0);

    // # Enable the unread filter
    await enableUnreadFilter(channelsPage);

    // * Verify the muted channel with a mention is still visible
    await expect(sidebar.item(mentionedChannel.name)).toBeVisible();

    // * Verify the muted channel without a mention has been hidden
    await expect(sidebar.container.locator(`#sidebarItem_${unreadChannel.name}`)).toHaveCount(0);

    // # Disable the unread filter
    await disableUnreadFilter(channelsPage);

    // * Verify the muted channel without a mention has reappeared
    await expect(sidebar.item(unreadChannel.name)).toBeVisible();
});

/**
 * @objective Verify the unread filter can be toggled with the keyboard shortcut.
 */
test(
    'MM-T5192 should toggle between unreads and all channels with shortcut usage',
    {tag: '@channel_sidebar'},
    async ({pw}) => {
        const context = await setup(pw);
        const {channelsPage, page} = context;
        const sidebar = channelsPage.sidebarLeft;
        const id = pw.random.id();

        // # Create a read channel and an unread channel
        const readChannel = await createChannel(pw, context, `shortcutread${id}`);
        const unreadChannel = await createChannel(pw, context, `shortcutunread${id}`, 'test');

        // * Verify the channels are correctly read and unread
        await sidebar.assertItemRead(readChannel.name);
        await sidebar.assertItemUnread(unreadChannel.name);

        // # Enable the unread filter with the shortcut
        await page.keyboard.press('ControlOrMeta+Shift+U');
        await expect(categoryHeaderButton(channelsPage, 'UNREADS')).toBeVisible();

        // * Verify the read channel has been hidden and the unread channel is still visible
        await expect(sidebar.container.locator(`#sidebarItem_${readChannel.name}`)).toHaveCount(0);
        await expect(sidebar.item(unreadChannel.name)).toBeVisible();
        await sidebar.assertItemUnread(unreadChannel.name);

        // # Disable the unread filter with the shortcut
        await page.keyboard.press('ControlOrMeta+Shift+U');
        await expect(categoryHeaderButton(channelsPage, 'UNREADS')).toHaveCount(0);

        // * Verify the read channel has reappeared
        await expect(sidebar.item(readChannel.name)).toBeVisible();
        await sidebar.assertItemRead(readChannel.name);
    },
);

/**
 * @objective Verify the global Threads item stays in the sidebar while the unread filter is enabled.
 */
test(
    'MM-T5208 continue to show global Threads item when unread filter is enabled',
    {tag: '@channel_sidebar'},
    async ({pw}) => {
        const context = await setup(pw);
        const {userClient, user, channelsPage, page} = context;
        const sidebar = channelsPage.sidebarLeft;
        const id = pw.random.id();

        // * Verify there is no Unreads category and the unread filter is in the all channels state
        await expect(categoryHeaderButton(channelsPage, 'UNREADS')).toHaveCount(0);
        await expectAllCategoriesState(channelsPage, false);

        // # Turn Collapsed Reply Threads on for the user
        await userClient.savePreferences(user.id, [
            {user_id: user.id, category: 'display_settings', name: 'collapsed_reply_threads', value: 'on'},
        ]);

        // * Verify the Threads global item is present in the sidebar, without an unread threads indicator
        await expect(sidebar.container.locator('#sidebarItem_threads')).toBeVisible();
        await expect(page.locator('#threads-list-unread-button .dot')).toHaveCount(0);

        // # Create a read channel and an unread channel
        const readChannel = await createChannel(pw, context, `globalthreadread${id}`);
        const unreadChannel = await createChannel(pw, context, `globalthreadunread${id}`, 'test in unread channel');

        // * Verify the channels are correctly read and unread
        await sidebar.assertItemRead(readChannel.name);
        await sidebar.assertItemUnread(unreadChannel.name);

        // # Enable the unread filter
        await enableUnreadFilter(channelsPage);

        // * Verify the unread filter is in the filter by unread state
        await expectAllCategoriesState(channelsPage, true);

        // * Verify the read channel has been hidden and the unread channel is still visible
        await expect(sidebar.container.locator(`#sidebarItem_${readChannel.name}`)).toHaveCount(0);
        await expect(sidebar.item(unreadChannel.name)).toBeVisible();
        await sidebar.assertItemUnread(unreadChannel.name);

        // * Verify the Threads item is still visible despite not having any unread threads
        await expect(sidebar.container.locator('#sidebarItem_threads')).toBeVisible();

        // # Disable the unread filter
        await disableUnreadFilter(channelsPage);

        // * Verify the read channel has reappeared
        await expect(sidebar.item(readChannel.name)).toBeVisible();
        await sidebar.assertItemRead(readChannel.name);

        // * Verify the unread filter is back in the all channels state
        await expectAllCategoriesState(channelsPage, false);
    },
);
