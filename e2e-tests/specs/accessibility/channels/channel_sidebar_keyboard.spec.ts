// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import type {Page} from '@playwright/test';

import {expect, test} from '@mattermost/playwright-lib';
import type {ChannelsPage, PlaywrightExtended} from '@mattermost/playwright-lib';

async function setup(pw: PlaywrightExtended) {
    const {adminClient, team, user} = await pw.initSetup();
    const channel = await adminClient.createChannel(
        pw.random.channel({teamId: team.id, name: 'test-channel', displayName: 'Test Channel', unique: true}),
    );
    await adminClient.addToChannel(user.id, channel.id);

    // # Create a channel the user belongs to and another user who posts unread messages in it
    const otherChannel = await adminClient.createChannel(
        pw.random.channel({teamId: team.id, name: 'test', displayName: 'Test', unique: true}),
    );
    await adminClient.addToChannel(user.id, otherChannel.id);
    const otherUser = await pw.createNewUserProfile(adminClient, {prefix: 'other'});
    await adminClient.addToTeam(team.id, otherUser.id);
    await adminClient.addToChannel(otherUser.id, channel.id);
    await adminClient.addToChannel(otherUser.id, otherChannel.id);
    const {client: otherClient} = await pw.makeClient(otherUser, {useCache: false});
    for (let index = 0; index < 5; index++) {
        await otherClient.createPost({channel_id: otherChannel.id, message: 'This is an old message'});
    }

    // # Group unread channels separately, favorites and unreads at the top
    await adminClient.savePreferences(user.id, [
        {
            user_id: user.id,
            category: 'sidebar_settings',
            name: '',
            value: JSON.stringify({
                grouping: 'by_type',
                unreads_at_top: 'true',
                favorite_at_top: 'true',
                sorting: 'alpha',
            }),
        },
    ]);

    const {channelsPage, page} = await pw.testBrowser.login(user);
    await channelsPage.goto(team.name, 'off-topic');
    await channelsPage.toBeVisible();
    await expect(channelsPage.centerView.postListContent).toBeVisible();

    return {adminClient, channel, channelsPage, page, team, user};
}

async function pressTab(page: Page, times: number) {
    for (let index = 0; index < times; index++) {
        await page.keyboard.press('Tab');
    }
}

async function markAsFavorite(channelsPage: ChannelsPage, channelName: string) {
    // # Visit the channel
    await channelsPage.sidebarLeft.itemBySlug(channelName).click();
    await expect(channelsPage.centerView.postListContent).toBeVisible();

    // # Mark it as a Favorite unless it already is one (the button label reflects the state)
    const favoriteButton = channelsPage.centerView.header.favoriteToggle;
    if ((await favoriteButton.getAttribute('aria-label')) === 'add to favorites') {
        await favoriteButton.click();
    }
    await expect(favoriteButton).toHaveAttribute('aria-label', 'remove from favorites');
}

test.describe('Accessibility Support in Channel Sidebar Navigation', () => {
    /**
     * @objective Verify Tab moves focus through the unread channels and then the Channels section of the sidebar.
     */
    test('MM-T1470 Verify Tab Support in Channels section', {tag: ['@accessibility', '@smoke']}, async ({pw}) => {
        const {adminClient, channelsPage, page, team} = await setup(pw);
        const sidebar = channelsPage.sidebarLeft;

        // # Create some public channels
        for (let index = 0; index < 2; index++) {
            await adminClient.createChannel(
                pw.random.channel({teamId: team.id, name: 'public', displayName: 'public', unique: true}),
            );
        }
        await channelsPage.reload();
        await expect(sidebar.unreadSidebarChannels.first()).toBeVisible();

        // # Move the focus from the Add channel button
        const addChannelButton = sidebar.browseOrCreateChannelButton;
        await addChannelButton.focus();
        await pressTab(page, 1);
        await page.keyboard.press('Shift+Tab');

        // * The Plus button has focus
        await expect(addChannelButton).toBeFocused();
        await pressTab(page, 1);

        // * The Find Channels button has focus
        await expect(sidebar.findChannelButton).toBeFocused();

        // # Tab past the Threads link
        await pressTab(page, 2);

        // * Focus moves through the channels in the Unreads section
        await expect(sidebar.unreadSidebarChannels.first()).toBeVisible();
        const unreadCount = await sidebar.unreadSidebarChannels.count();
        expect(unreadCount).toBeGreaterThan(0);
        for (let index = 0; index < unreadCount; index++) {
            await expect(sidebar.unreadChannelTitle(index)).toBeFocused();
            await pressTab(page, 2);
        }

        // * Focus moves through the channels in the Channels section
        await expect(sidebar.categoryGroupHeaderButton('CHANNELS')).toBeFocused();
        const channelLinks = sidebar.categorySidebarLinks('CHANNELS');
        const channelCount = await channelLinks.count();
        await pressTab(page, 2);
        for (let index = 0; index < channelCount; index++) {
            await expect(channelLinks.nth(index)).toBeFocused();
            await pressTab(page, 2);
        }
    });

    /**
     * @objective Verify Tab moves focus through the channels in the Unreads section.
     */
    test('MM-T1473 Verify Tab Support in Unreads section', {tag: ['@accessibility', '@smoke']}, async ({pw}) => {
        const {channelsPage, page} = await setup(pw);
        const sidebar = channelsPage.sidebarLeft;

        // # Press tab from the Add channel button past the Find Channels button and the Threads link
        await sidebar.browseOrCreateChannelButton.focus();
        await pressTab(page, 3);

        // * Focus moves through the channels in the Unreads section
        await expect(sidebar.unreadSidebarChannels.first()).toBeVisible();
        const unreadCount = await sidebar.unreadSidebarChannels.count();
        expect(unreadCount).toBeGreaterThan(0);
        for (let index = 0; index < unreadCount; index++) {
            await expect(sidebar.unreadChannelTitle(index)).toBeFocused();
            await pressTab(page, 2);
        }
    });

    /**
     * @objective Verify Tab moves focus through the channels in the Favorites section.
     */
    test('MM-T1474 Verify Tab Support in Favorites section', {tag: ['@accessibility', '@smoke']}, async ({pw}) => {
        const {channel, channelsPage, page} = await setup(pw);
        const sidebar = channelsPage.sidebarLeft;

        // # Mark a few channels as Favorites
        await markAsFavorite(channelsPage, 'off-topic');
        await markAsFavorite(channelsPage, channel.name);

        // # Press tab from the Add channel button down past all unread channels
        await sidebar.browseOrCreateChannelButton.focus();
        await pressTab(page, 3);
        // (the current channel stays listed in Unreads after being read, so count the section's channels)
        await expect(sidebar.unreadsGroupItems().first()).toBeVisible();
        const unreadCount = await sidebar.unreadsGroupItems().count();
        expect(unreadCount).toBeGreaterThan(0);
        for (let index = 0; index < unreadCount; index++) {
            await pressTab(page, 2);
        }

        // * The Favorites section header gets focus, then each favorite channel in turn
        await expect(sidebar.categoryGroupHeaderButton('FAVORITES')).toBeFocused();
        const links = sidebar.categorySidebarLinks('FAVORITES');
        const linkCount = await links.count();
        expect(linkCount).toBeGreaterThan(0);
        await pressTab(page, 2);
        for (let index = 0; index < linkCount; index++) {
            await expect(links.nth(index)).toBeFocused();
            await pressTab(page, 2);
        }
    });

    /**
     * @objective Verify the up and down arrow keys move focus between sidebar sections.
     */
    test(
        'MM-T1475 Verify Up & Down Arrow support in Channel Sidebar',
        {tag: ['@accessibility', '@smoke']},
        async ({pw}) => {
            const {adminClient, channel, channelsPage, page, team} = await setup(pw);
            const sidebar = channelsPage.sidebarLeft;

            // # Create a public and a private channel and mark a few channels as Favorites
            await adminClient.createChannel(
                pw.random.channel({teamId: team.id, name: 'public', displayName: 'Public', type: 'O', unique: true}),
            );
            await adminClient.createChannel(
                pw.random.channel({teamId: team.id, name: 'private', displayName: 'Private', type: 'P', unique: true}),
            );
            await channelsPage.reload();
            await markAsFavorite(channelsPage, 'off-topic');
            await markAsFavorite(channelsPage, channel.name);

            // # Press tab from the Add channel button, then Down and Up arrows
            await sidebar.browseOrCreateChannelButton.focus();
            await pressTab(page, 3);
            await page.keyboard.press('ArrowDown');
            await page.keyboard.press('ArrowUp');

            // * The Unreads section has focus
            await expect(sidebar.unreadsGroup()).toBeFocused();

            // * Each Down arrow moves focus to the next section
            for (const name of ['FAVORITES', 'CHANNELS', 'DIRECT MESSAGES']) {
                await page.keyboard.press('ArrowDown');
                await expect(sidebar.categoryGroupByHeaderButton(name)).toBeFocused();
            }
        },
    );
});

test.describe('Accessibility tests for RHS getting focus after buttons actions', () => {
    async function openTownSquare(pw: PlaywrightExtended) {
        const {team, user} = await pw.initSetup();
        const {channelsPage, page} = await pw.testBrowser.login(user);
        await channelsPage.goto(team.name, 'town-square');
        await channelsPage.toBeVisible();
        await expect(channelsPage.centerView.postListContent).toBeVisible();
        await expect(channelsPage.sidebarRight.container).toHaveCount(0);
        return {channelsPage, page};
    }

    /**
     * @objective Verify focus moves into the RHS when Recent Mentions is opened with the keyboard.
     */
    test('Focus should be on RHS when opening Recent Mentions', {tag: ['@accessibility', '@rhs']}, async ({pw}) => {
        const {channelsPage, page} = await openTownSquare(pw);

        // # Press Enter on the Recent Mentions button
        await channelsPage.globalHeader.recentMentionsButton.focus();
        await page.keyboard.press('Enter');

        // * The RHS is open and its first control, Filters, is focused
        await expect(channelsPage.sidebarRight.container).toBeVisible();
        await expect(channelsPage.accessibility.rhsFiltersButton).toBeFocused();
    });

    /**
     * @objective Verify focus moves into the RHS when Saved Messages is opened with the keyboard.
     */
    test('Focus should be on RHS when opening Saved Messages', {tag: ['@accessibility', '@rhs']}, async ({pw}) => {
        const {channelsPage, page} = await openTownSquare(pw);

        // # Press Enter on the Saved Messages button
        await channelsPage.globalHeader.savedMessagesButton.focus();
        await page.keyboard.press('Enter');

        // * The RHS is open and focused
        await expect(channelsPage.sidebarRight.container).toBeVisible();
        await expect(channelsPage.accessibility.rhsExpandButton).toBeFocused();
    });

    /**
     * @objective Verify focus moves into the RHS when Members is opened with the keyboard.
     */
    test('Focus should be on RHS when opening Members', {tag: ['@accessibility', '@rhs']}, async ({pw}) => {
        const {channelsPage, page} = await openTownSquare(pw);
        await expect(channelsPage.accessibility.channelHeaderInfo).toBeVisible();

        // # Press Enter on the Members button
        await channelsPage.centerView.header.membersButton.focus();
        await page.keyboard.press('Enter');

        // * The RHS is open and focused
        await expect(channelsPage.sidebarRight.container).toBeVisible();
        await expect(channelsPage.accessibility.rhsCloseButton).toBeFocused();
    });

    /**
     * @objective Verify focus moves into the RHS when Channel files is opened with the keyboard.
     */
    test('Focus should be on RHS when opening Channel files', {tag: ['@accessibility', '@rhs']}, async ({pw}) => {
        const {channelsPage, page} = await openTownSquare(pw);

        // # Press Enter on the Channel files button
        await channelsPage.centerView.header.filesButton.focus();
        await page.keyboard.press('Enter');

        // * The RHS is open and focused
        await expect(channelsPage.sidebarRight.container).toBeVisible();
        await expect(channelsPage.accessibility.rhsExpandButton).toBeFocused();
    });
});
