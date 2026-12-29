// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import {expect, test} from '@mattermost/playwright-lib';
import type {PlaywrightExtended} from '@mattermost/playwright-lib';

import {markAsUnreadFromMenu} from '../mark_as_unread/helpers';

import {categoryGroup, categoryHeaderButton, setGroupUnreadsSeparately} from './sidebar_helpers';

/**
 * Creates a test channel, logs the user in, turns on the "Group unread channels separately" setting and has another
 * user post in the test channel.
 */
async function setup(pw: PlaywrightExtended) {
    const {adminClient, team, user} = await pw.initSetup();
    const testChannel = await adminClient.createChannel(
        pw.random.channel({teamId: team.id, name: 'unread-channel', displayName: 'Unread Channel', type: 'O'}),
    );
    await adminClient.addToChannel(user.id, testChannel.id);

    const {channelsPage, page} = await pw.testBrowser.login(user);
    await channelsPage.goto(team.name, 'town-square');
    await channelsPage.toBeVisible();

    // # Turn the unreads category setting on
    await setGroupUnreadsSeparately(channelsPage, true);

    // # Receive a message in the test channel
    await adminClient.createPost({channel_id: testChannel.id, message: 'test message'});

    return {team, testChannel, channelsPage, page};
}

/**
 * @objective Verify the Unreads category only shows while there is an unread message, keeps a channel until the user
 * leaves it, and shows it in its own category again afterwards.
 */
test(
    'MM-T3719_1 Unreads category should show only if there is an unread message',
    {tag: '@channel_sidebar'},
    async ({pw}) => {
        const {team, testChannel, channelsPage, page} = await setup(pw);
        const channelItem = (group: string) =>
            categoryGroup(channelsPage, group).locator(`#sidebarItem_${testChannel.name}`);

        // * Verify the UNREADS category is shown and that the channel is in it
        await expect(categoryHeaderButton(channelsPage, 'UNREADS')).toBeVisible();
        await expect(channelItem('UNREADS')).toBeVisible();
        await expect(channelItem('UNREADS')).toHaveClass(/unread-title/);

        // # Click on the unread channel
        await channelItem('UNREADS').click();

        // * Verify we switched to the new channel
        await expect(page).toHaveURL(new RegExp(`/${team.name}/channels/${testChannel.name}`));

        // * Verify the channel is no longer unread but has not left the UNREADS category
        await expect(channelItem('UNREADS')).toBeVisible();
        await expect(channelItem('UNREADS')).not.toHaveClass(/unread-title/);

        // # Switch to another channel
        await channelsPage.sidebarLeft.goToItem('town-square');

        // * Verify the UNREADS category has disappeared
        await expect(categoryHeaderButton(channelsPage, 'UNREADS')).toHaveCount(0);

        // * Verify the channel is in the CHANNELS category
        await expect(channelItem('CHANNELS')).toBeVisible();
    },
);

/**
 * @objective Verify the Unreads category disappears when the setting is turned off.
 */
test(
    'MM-T3719_2 Unreads category should disappear when the setting is turned off',
    {tag: '@channel_sidebar'},
    async ({pw}) => {
        const {testChannel, channelsPage} = await setup(pw);

        // * Verify the UNREADS category is shown and that the channel is in it
        await expect(categoryHeaderButton(channelsPage, 'UNREADS')).toBeVisible();
        await expect(categoryGroup(channelsPage, 'UNREADS').locator(`#sidebarItem_${testChannel.name}`)).toBeVisible();

        // # Disable the unreads category
        await setGroupUnreadsSeparately(channelsPage, false);

        // * Verify the UNREADS category has disappeared
        await expect(categoryHeaderButton(channelsPage, 'UNREADS')).toHaveCount(0);

        // * Verify the channel is unread in the CHANNELS category
        const channelItem = categoryGroup(channelsPage, 'CHANNELS').locator(`#sidebarItem_${testChannel.name}`);
        await expect(channelItem).toBeVisible();
        await expect(channelItem).toHaveClass(/unread-title/);
    },
);

/**
 * @objective Verify a channel marked as unread appears in the Unreads category.
 */
test(
    'MM-T3719_3 Channels marked as unread should appear in the unreads category',
    {tag: '@channel_sidebar'},
    async ({pw}) => {
        const {testChannel, channelsPage} = await setup(pw);

        // # Click on the unread channel, then switch to another channel
        await channelsPage.sidebarLeft.goToItem(testChannel.name);
        await channelsPage.sidebarLeft.goToItem('town-square');

        // * Verify the channel is currently read and in the CHANNELS category
        const channelsItem = categoryGroup(channelsPage, 'CHANNELS').locator(`#sidebarItem_${testChannel.name}`);
        await expect(channelsItem).toBeVisible();
        await expect(channelsItem).not.toHaveClass(/unread-title/);

        // # Switch back to the test channel and mark the last message as unread
        await channelsItem.click();
        await markAsUnreadFromMenu(channelsPage, await channelsPage.centerView.getLastPostID());

        // * Verify the channel appears unread in the UNREADS category
        const unreadsItem = categoryGroup(channelsPage, 'UNREADS').locator(`#sidebarItem_${testChannel.name}`);
        await expect(unreadsItem).toBeVisible();
        await expect(unreadsItem).toHaveClass(/unread-title/);
    },
);

/**
 * @objective Verify read channels do not enter the Unreads category.
 */
test('MM-T3719_4 Read channels should not enter the unreads category', {tag: '@channel_sidebar'}, async ({pw}) => {
    const {channelsPage} = await setup(pw);

    // # Switch to a read channel
    await channelsPage.sidebarLeft.goToItem('off-topic');

    // * Verify the channel is read and not in the UNREADS category
    const channelItem = categoryGroup(channelsPage, 'CHANNELS').locator('#sidebarItem_off-topic');
    await expect(channelItem).toBeVisible();
    await expect(channelItem).not.toHaveClass(/unread-title/);
    await expect(categoryGroup(channelsPage, 'UNREADS').locator('#sidebarItem_off-topic')).toHaveCount(0);
});

/**
 * @objective Verify leaving an unread channel with the Unreads category on redirects to Town Square.
 */
test('MM-T4655 Leaving an unread channel when unread category is ON', {tag: '@channel_sidebar'}, async ({pw}) => {
    const {testChannel, channelsPage, page} = await setup(pw);

    // # Click on the unread channel and mark the last message as unread
    await channelsPage.sidebarLeft.goToItem(testChannel.name);
    await markAsUnreadFromMenu(channelsPage, await channelsPage.centerView.getLastPostID());

    // * Verify the channel appears unread in the UNREADS category
    const unreadsItem = categoryGroup(channelsPage, 'UNREADS').locator(`#sidebarItem_${testChannel.name}`);
    await expect(unreadsItem).toBeVisible();
    await expect(unreadsItem).toHaveClass(/unread-title/);

    // # Leave the channel
    const channelMenu = await channelsPage.openChannelMenu();
    await channelMenu.leaveChannel.click();

    // * Verify the user is redirected to Town Square
    await expect(page).toHaveURL(/\/channels\/town-square/);
});
