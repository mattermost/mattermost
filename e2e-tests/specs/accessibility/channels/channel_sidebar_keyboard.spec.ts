// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import type {Page} from '@playwright/test';

import {expect, test} from '@mattermost/playwright-lib';
import type {PlaywrightExtended} from '@mattermost/playwright-lib';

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
    await expect(page.locator('#postListContent')).toBeVisible();

    return {adminClient, channel, channelsPage, page, team, user};
}

function section(page: Page, name: string) {
    return page
        .locator('.SidebarChannelGroup')
        .filter({has: page.getByRole('button', {name, exact: true})})
        .first();
}

function unreadsSection(page: Page) {
    return page
        .locator('.SidebarChannelGroup')
        .filter({has: page.getByText('UNREADS', {exact: true})})
        .first();
}

async function pressTab(page: Page, times: number) {
    for (let index = 0; index < times; index++) {
        await page.keyboard.press('Tab');
    }
}

async function markAsFavorite(page: Page, channelName: string) {
    // # Visit the channel
    await page.locator(`#sidebarItem_${channelName}`).click();
    await expect(page.locator('#postListContent')).toBeVisible();

    // # Mark it as a Favorite unless it already is one (the button label reflects the state)
    const favoriteButton = page.locator('#toggleFavorite');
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
        const {adminClient, page, team} = await setup(pw);

        // # Create some public channels
        for (let index = 0; index < 2; index++) {
            await adminClient.createChannel(
                pw.random.channel({teamId: team.id, name: 'public', displayName: 'public', unique: true}),
            );
        }
        await page.reload();
        await expect(page.locator('.SidebarChannel.unread').first()).toBeVisible();

        // # Move the focus from the Add channel button
        const addChannelButton = page.locator('#browseOrAddChannelMenuButton');
        await addChannelButton.focus();
        await pressTab(page, 1);
        await page.keyboard.press('Shift+Tab');

        // * The Plus button has focus
        await expect(addChannelButton).toBeFocused();
        await pressTab(page, 1);

        // * The Find Channels button has focus
        await expect(page.getByRole('button', {name: 'Find Channels'})).toBeFocused();

        // # Tab past the Threads link
        await pressTab(page, 2);

        // * Focus moves through the channels in the Unreads section
        const unreadCount = await page.locator('.SidebarChannel.unread').count();
        expect(unreadCount).toBeGreaterThan(0);
        for (let index = 0; index < unreadCount; index++) {
            await expect(page.locator('.SidebarChannel.unread').nth(index).locator('.unread-title')).toBeFocused();
            await pressTab(page, 2);
        }

        // * Focus moves through the channels in the Channels section
        await expect(section(page, 'CHANNELS').getByRole('button', {name: 'CHANNELS', exact: true})).toBeFocused();
        const channelLinks = section(page, 'CHANNELS').locator('.SidebarChannel .SidebarLink');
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
        const {page} = await setup(pw);

        // # Press tab from the Add channel button past the Find Channels button and the Threads link
        await page.locator('#browseOrAddChannelMenuButton').focus();
        await pressTab(page, 3);

        // * Focus moves through the channels in the Unreads section
        const unreadCount = await page.locator('.SidebarChannel.unread').count();
        expect(unreadCount).toBeGreaterThan(0);
        for (let index = 0; index < unreadCount; index++) {
            await expect(page.locator('.SidebarChannel.unread').nth(index).locator('.unread-title')).toBeFocused();
            await pressTab(page, 2);
        }
    });

    /**
     * @objective Verify Tab moves focus through the channels in the Favorites section.
     */
    test('MM-T1474 Verify Tab Support in Favorites section', {tag: ['@accessibility', '@smoke']}, async ({pw}) => {
        const {channel, page} = await setup(pw);

        // # Mark a few channels as Favorites
        await markAsFavorite(page, 'off-topic');
        await markAsFavorite(page, channel.name);

        // # Press tab from the Add channel button down past all unread channels
        await page.locator('#browseOrAddChannelMenuButton').focus();
        await pressTab(page, 3);
        // (the current channel stays listed in Unreads after being read, so count the section's channels)
        const unreadCount = await unreadsSection(page).locator('.SidebarChannel').count();
        expect(unreadCount).toBeGreaterThan(0);
        for (let index = 0; index < unreadCount; index++) {
            await pressTab(page, 2);
        }

        // * The Favorites section header gets focus, then each favorite channel in turn
        const favorites = section(page, 'FAVORITES');
        await expect(favorites.getByRole('button', {name: 'FAVORITES', exact: true})).toBeFocused();
        const links = favorites.locator('.SidebarChannel .SidebarLink');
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
            const {adminClient, channel, page, team} = await setup(pw);

            // # Create a public and a private channel and mark a few channels as Favorites
            await adminClient.createChannel(
                pw.random.channel({teamId: team.id, name: 'public', displayName: 'Public', type: 'O', unique: true}),
            );
            await adminClient.createChannel(
                pw.random.channel({teamId: team.id, name: 'private', displayName: 'Private', type: 'P', unique: true}),
            );
            await page.reload();
            await markAsFavorite(page, 'off-topic');
            await markAsFavorite(page, channel.name);

            // # Press tab from the Add channel button, then Down and Up arrows
            await page.locator('#browseOrAddChannelMenuButton').focus();
            await pressTab(page, 3);
            await page.keyboard.press('ArrowDown');
            await page.keyboard.press('ArrowUp');

            // * The Unreads section has focus
            await expect(unreadsSection(page)).toBeFocused();

            // * Each Down arrow moves focus to the next section
            for (const name of ['FAVORITES', 'CHANNELS', 'DIRECT MESSAGES']) {
                await page.keyboard.press('ArrowDown');
                await expect(section(page, name)).toBeFocused();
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
        await expect(page.locator('#postListContent')).toBeVisible();
        await expect(page.locator('#sidebar-right')).toHaveCount(0);
        return {page};
    }

    /**
     * @objective Verify focus moves into the RHS when Recent Mentions is opened with the keyboard.
     */
    test('Focus should be on RHS when opening Recent Mentions', {tag: ['@accessibility', '@rhs']}, async ({pw}) => {
        const {page} = await openTownSquare(pw);

        // # Press Enter on the Recent Mentions button
        await page.getByRole('button', {name: /Recent mentions/i}).focus();
        await page.keyboard.press('Enter');

        // * The RHS is open and its first control, Filters, is focused
        await expect(page.locator('#sidebar-right')).toBeVisible();
        await expect(page.getByRole('button', {name: 'Filters'})).toBeFocused();
    });

    /**
     * @objective Verify focus moves into the RHS when Saved Messages is opened with the keyboard.
     */
    test('Focus should be on RHS when opening Saved Messages', {tag: ['@accessibility', '@rhs']}, async ({pw}) => {
        const {page} = await openTownSquare(pw);

        // # Press Enter on the Saved Messages button
        await page.getByRole('button', {name: /Saved messages/i}).focus();
        await page.keyboard.press('Enter');

        // * The RHS is open and focused
        await expect(page.locator('#sidebar-right')).toBeVisible();
        await expect(page.getByLabel('Expand Sidebar Icon')).toBeFocused();
    });

    /**
     * @objective Verify focus moves into the RHS when Members is opened with the keyboard.
     */
    test('Focus should be on RHS when opening Members', {tag: ['@accessibility', '@rhs']}, async ({pw}) => {
        const {page} = await openTownSquare(pw);
        await expect(page.locator('#channelHeaderInfo')).toBeVisible();

        // # Press Enter on the Members button
        await page.locator('#member_rhs').focus();
        await page.keyboard.press('Enter');

        // * The RHS is open and focused
        await expect(page.locator('#sidebar-right')).toBeVisible();
        await expect(page.locator('.sidebar-right-container').locator('#rhsCloseButton')).toBeFocused();
    });

    /**
     * @objective Verify focus moves into the RHS when Channel files is opened with the keyboard.
     */
    test('Focus should be on RHS when opening Channel files', {tag: ['@accessibility', '@rhs']}, async ({pw}) => {
        const {page} = await openTownSquare(pw);

        // # Press Enter on the Channel files button
        await page.getByRole('button', {name: /Channel files/i}).focus();
        await page.keyboard.press('Enter');

        // * The RHS is open and focused
        await expect(page.locator('#sidebar-right')).toBeVisible();
        await expect(page.getByLabel('Expand Sidebar Icon')).toBeFocused();
    });
});
