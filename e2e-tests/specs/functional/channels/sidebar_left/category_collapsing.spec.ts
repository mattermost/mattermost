// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import {expect, test} from '@mattermost/playwright-lib';
import type {PlaywrightExtended} from '@mattermost/playwright-lib';

import {categoryHeaderButton} from './sidebar_helpers';

async function setup(pw: PlaywrightExtended) {
    const {adminClient, team, user} = await pw.initSetup();
    const {channelsPage, page} = await pw.testBrowser.login(user);
    await channelsPage.goto(team.name, 'town-square');
    await channelsPage.toBeVisible();

    return {adminClient, team, user, channelsPage, page};
}

/**
 * @objective Verify the Channels category shows a collapsed state after clicking its header.
 */
test('should display collapsed state when collapsed', {tag: '@channel_sidebar'}, async ({pw}) => {
    const {channelsPage} = await setup(pw);
    const channelsGroup = categoryHeaderButton(channelsPage, 'CHANNELS');

    // * Verify the category does not appear collapsed currently
    await expect(channelsGroup).toBeVisible();
    await expect(channelsGroup).toHaveAttribute('aria-expanded', 'true');

    // # Click on CHANNELS
    await channelsGroup.click();

    // * Verify the category now appears collapsed
    await expect(channelsGroup).toHaveAttribute('aria-expanded', 'false');
});

/**
 * @objective Verify collapsing the Channels category hides the channels that are not the currently viewed channel.
 */
test('should collapse channels that are not the currently viewed channel', {tag: '@channel_sidebar'}, async ({pw}) => {
    const {channelsPage} = await setup(pw);
    const sidebar = channelsPage.sidebarLeft;

    // * Verify both channels are visible when not collapsed
    await expect(sidebar.item('town-square')).toBeVisible();
    await expect(sidebar.item('off-topic')).toBeVisible();

    // # Click on CHANNELS
    await categoryHeaderButton(channelsPage, 'CHANNELS').click();

    // * Verify only the current channel remains visible
    await expect(sidebar.item('town-square')).toBeVisible();
    await expect(sidebar.item('off-topic')).not.toBeVisible();
});

/**
 * @objective Verify collapsing the Channels category keeps unread channels visible.
 */
test('should collapse channels that are not unread channels', {tag: '@channel_sidebar'}, async ({pw}) => {
    const {adminClient, team, user, channelsPage, page} = await setup(pw);
    const sidebar = channelsPage.sidebarLeft;

    // # Create a channel with an unread message
    const unreadChannel = await adminClient.createChannel(
        pw.random.channel({teamId: team.id, name: 'channel-test', displayName: 'Tiny channel', type: 'O'}),
    );
    await adminClient.addToChannel(user.id, unreadChannel.id);
    await adminClient.createPost({channel_id: unreadChannel.id, message: 'A new unread message'});

    // # Reload to ensure the unread message displays
    await page.reload();
    await channelsPage.toBeVisible();

    // * Verify all channels are visible
    await expect(sidebar.item('off-topic')).toBeVisible();
    await expect(sidebar.item(unreadChannel.name)).toBeVisible();

    // # Click on CHANNELS
    await categoryHeaderButton(channelsPage, 'CHANNELS').click();

    // * Verify Off-Topic is no longer visible but the unread channel still is
    await expect(sidebar.item('off-topic')).not.toBeVisible();
    await expect(sidebar.item(unreadChannel.name)).toBeVisible();
});

/**
 * @objective Verify the collapsed state of a category is saved and restored after reloading the page.
 */
test('should save collapsed state and remember the state on refresh', {tag: '@channel_sidebar'}, async ({pw}) => {
    const {channelsPage, page} = await setup(pw);
    const channelsGroup = categoryHeaderButton(channelsPage, 'CHANNELS');

    // * Verify the category does not appear collapsed currently
    await expect(channelsGroup).toHaveAttribute('aria-expanded', 'true');

    // # Click on CHANNELS and wait for the collapsed state to be saved
    const saved = page.waitForResponse(
        (response) =>
            response.url().includes('/channels/categories') && response.request().method() === 'PUT' && response.ok(),
    );
    await channelsGroup.click();
    await saved;

    // * Verify the category appears collapsed
    await expect(channelsGroup).toHaveAttribute('aria-expanded', 'false');

    // # Reload the page
    await page.reload();
    await channelsPage.toBeVisible();

    // * Verify the category still appears collapsed after refresh
    await expect(channelsGroup).toHaveAttribute('aria-expanded', 'false');

    // # Expand CHANNELS and wait for the expanded state to be saved
    const savedExpanded = page.waitForResponse(
        (response) =>
            response.url().includes('/channels/categories') && response.request().method() === 'PUT' && response.ok(),
    );
    await channelsGroup.click();
    await savedExpanded;

    // * Verify the category appears not collapsed
    await expect(channelsGroup).toHaveAttribute('aria-expanded', 'true');

    // # Reload the page
    await page.reload();
    await channelsPage.toBeVisible();

    // * Verify the category still appears not collapsed after refresh
    await expect(channelsGroup).toHaveAttribute('aria-expanded', 'true');
});

/**
 * @objective Verify the collapsed state of categories is retained when the unread filter is enabled and disabled.
 */
test(
    'should retain the collapsed state of categories when unread filter is enabled/disabled',
    {tag: '@channel_sidebar'},
    async ({pw}) => {
        const {adminClient, team, user, channelsPage} = await setup(pw);

        // # Create a channel with an unread message
        const channel = await adminClient.createChannel(
            pw.random.channel({teamId: team.id, name: 'channel-test', displayName: 'Channel Test', type: 'O'}),
        );
        await adminClient.addToChannel(user.id, channel.id);
        await adminClient.createPost({channel_id: channel.id, message: 'Test'});

        const channelsHeader = categoryHeaderButton(channelsPage, 'CHANNELS');
        const dmHeader = categoryHeaderButton(channelsPage, 'DIRECT MESSAGES');

        // * Verify all categories are visible and CHANNELS starts expanded
        await expect(channelsHeader).toHaveAttribute('aria-expanded', 'true');
        await expect(dmHeader).toBeVisible();
        await expect(dmHeader).toHaveAttribute('aria-expanded', 'true');

        // # Collapse CHANNELS
        await channelsHeader.click();

        // * Verify CHANNELS is collapsed
        await expect(channelsHeader).toHaveAttribute('aria-expanded', 'false');

        // # Enable the unread filter
        await channelsPage.sidebarLeft.toggleUnreadsFilter();

        // * Verify the unread filter is enabled
        await expect(categoryHeaderButton(channelsPage, 'UNREADS')).toBeVisible();

        // # Disable the unread filter
        await channelsPage.sidebarLeft.toggleUnreadsFilter();

        // * Verify DIRECT MESSAGES is not collapsed but CHANNELS still is
        await expect(channelsHeader).toHaveAttribute('aria-expanded', 'false');
        await expect(dmHeader).toHaveAttribute('aria-expanded', 'true');
    },
);
