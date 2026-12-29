// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import {expect, test} from '@mattermost/playwright-lib';
import type {PlaywrightExtended} from '@mattermost/playwright-lib';

import {categoryChannelLinks, keyboardDragDown} from './sidebar_helpers';

/**
 * Creates a team with a "Channel" channel the user belongs to and logs the user in on Town Square.
 */
async function setup(pw: PlaywrightExtended) {
    const {adminClient, team, user} = await pw.initSetup();
    const channel = await adminClient.createChannel(
        pw.random.channel({teamId: team.id, name: 'channel', displayName: 'Channel', type: 'O'}),
    );
    await adminClient.addToChannel(user.id, channel.id);

    const {channelsPage} = await pw.testBrowser.login(user);
    await channelsPage.goto(team.name, 'town-square');
    await channelsPage.toBeVisible();
    await expect(channelsPage.sidebarLeft.teamMenuButton).toContainText(team.display_name);

    return {channel, channelsPage};
}

/**
 * @objective Verify a channel moves to the correct place when dragged within its category using the keyboard.
 */
test(
    'should move channel to correct place when dragging channel within category',
    {tag: '@channel_sidebar'},
    async ({pw}) => {
        const {channel, channelsPage} = await setup(pw);
        const links = categoryChannelLinks(channelsPage, 'CHANNELS');

        // * Verify the order is correct to begin with
        await expect(links).toHaveCount(3);
        await expect(links.nth(0)).toContainText(channel.display_name);
        await expect(links.nth(1)).toContainText('Off-Topic');
        await expect(links.nth(2)).toContainText('Town Square');

        // # Perform the drag using the keyboard
        await keyboardDragDown(channelsPage, channelsPage.sidebarLeft.item('off-topic'));

        // * Verify the elements have been re-ordered
        await expect(links.nth(0)).toContainText(channel.display_name);
        await expect(links.nth(1)).toContainText('Town Square');
        await expect(links.nth(2)).toContainText('Off-Topic');
    },
);

/**
 * @objective Verify a category moves to the correct place when dragged using the keyboard.
 */
test('should move category to correct place', {tag: '@channel_sidebar'}, async ({pw}) => {
    const {channelsPage} = await setup(pw);
    const dragHandles = channelsPage.sidebarLeft.container.locator(
        '.SidebarChannelGroupHeader_groupButton > .SidebarChannelGroupHeader_text',
    );

    // * Verify the order is correct to begin with
    await expect(dragHandles.nth(0)).toContainText('CHANNELS');
    await expect(dragHandles.nth(1)).toContainText('DIRECT MESSAGES');

    // # Perform the drag using the keyboard
    await keyboardDragDown(channelsPage, dragHandles.nth(0));

    // * Verify the elements have been re-ordered
    await expect(dragHandles.nth(0)).toContainText('DIRECT MESSAGES');
    await expect(dragHandles.nth(1)).toContainText('CHANNELS');
});

/**
 * @objective Verify focus stays on the dragged channel within the channel sidebar after dragging and dropping with the
 * keyboard.
 */
test(
    'should retain focus within the channel sidebar after dragging and dropping with the keyboard',
    {tag: '@channel_sidebar'},
    async ({pw}) => {
        const {channelsPage} = await setup(pw);
        const offTopic = channelsPage.sidebarLeft.item('off-topic');

        // # Perform the drag using the keyboard
        await offTopic.click();
        await keyboardDragDown(channelsPage, offTopic);

        // * Verify the focused element is the channel
        await expect(offTopic).toBeFocused();
        await expect(offTopic).toContainText('Off-Topic');
    },
);
