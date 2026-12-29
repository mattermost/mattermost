// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import {expect, test} from '@mattermost/playwright-lib';

/**
 * @objective Verify the "More Unreads" pills in the channel sidebar appear and scroll the list to the top and bottom.
 */
test('MM-T888 Channel sidebar: More unreads', {tag: ['@channel', '@channel_settings']}, async ({pw}) => {
    const {adminClient, team, user} = await pw.initSetup();
    const [otherUser] = await adminClient.createUsers(team.id, 1);

    // # Create 20 channels, alphabetically sorted, so the channel list is scrollable
    const channelNames = Array.from({length: 20}, (_, index) => `scroll${String(index).padStart(2, '0')}`);
    const channelSlugs: string[] = [];
    const {client: otherUserClient} = await pw.makeClient(otherUser);
    for (const name of channelNames) {
        const channel = await adminClient.createPublicChannel(team.id, `channel-${name}`, name);
        channelSlugs.push(channel.name);
        await adminClient.addToChannel(user.id, channel.id);
        await adminClient.addToChannel(otherUser.id, channel.id);

        // # The other user posts so each channel is unread for the main user
        await otherUserClient.createPost({channel_id: channel.id, message: `unread in ${name}`});
    }

    const {channelsPage, page} = await pw.testBrowser.login(user);

    // # Use a short viewport, so the 20 channels overflow the sidebar and it scrolls
    await page.setViewportSize({width: 1280, height: 600});
    await channelsPage.goto(team.name, 'off-topic');
    await channelsPage.toBeVisible();

    const sidebar = channelsPage.sidebarLeft.container;
    const scroller = sidebar.locator('.simplebar-content-wrapper');
    const first = page.locator(`#sidebarItem_${channelSlugs[0]}`);
    const last = page.locator(`#sidebarItem_${channelSlugs[channelSlugs.length - 1]}`);
    const topPill = page.locator('#unreadIndicatorTop');
    const bottomPill = page.locator('#unreadIndicatorBottom');

    // # Wait for the channels to load
    await expect(first).toBeVisible();

    // # Nudge the scrollbar slightly to make the "More Unreads" pills appear
    await scroller.evaluate((element: HTMLElement) => element.scrollTo(0, 1));

    // * The bottom "More Unreads" pill is visible and the top one is not
    await expect(topPill).not.toBeVisible();
    await expect(bottomPill).toBeVisible();

    // # Click the bottom pill to scroll to the bottom
    await bottomPill.click();

    // * The list scrolled to the bottom
    await expect(first).not.toBeInViewport();
    await expect(last).toBeInViewport();

    // * The top pill is visible and the bottom one is not
    await expect(topPill).toBeVisible();
    await expect(bottomPill).not.toBeVisible();

    // # Click the top pill to scroll to the top
    await topPill.click();

    // * The list scrolled to the top
    await expect(first).toBeInViewport();
    await expect(last).not.toBeInViewport();

    // # Scroll to the middle of the list
    await scroller.evaluate((element: HTMLElement) => element.scrollTo(0, 200));

    // * Both pills are visible
    await expect(topPill).toBeVisible();
    await expect(bottomPill).toBeVisible();
});
