// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import {expect, test} from '@mattermost/playwright-lib';

test.describe('Mobile Search', () => {
    // iPhone 6 viewport
    test.use({viewport: {width: 375, height: 667}});

    /**
     * @objective Verify opening Recent Mentions from the mobile sidebar menu eventually finishes loading.
     */
    test('Opening the Recent Mentions eventually loads the results', {tag: '@search'}, async ({pw}) => {
        const {team, user} = await pw.initSetup();
        const {channelsPage, page} = await pw.testBrowser.login(user);
        await channelsPage.goto(team.name, 'town-square');
        await channelsPage.toBeVisible();

        // # Open the sidebar menu
        await page.locator('button.menu-toggle').click();
        await expect(page.locator('#sidebar-menu')).toBeVisible();

        // # Click the Recent Mentions button
        await page.locator('#recentMentions').click();

        // * The RHS is open and the loading spinner eventually goes away
        await expect(channelsPage.sidebarRight.container).toBeVisible();
        await expect(channelsPage.sidebarRight.container.locator('#loadingSpinner')).toHaveCount(0);
    });

    /**
     * @objective Verify opening Saved messages from the mobile sidebar menu eventually finishes loading.
     */
    test('Opening the Saved Posts eventually loads the results', {tag: '@search'}, async ({pw}) => {
        const {team, user} = await pw.initSetup();
        const {channelsPage, page} = await pw.testBrowser.login(user);
        await channelsPage.goto(team.name, 'town-square');
        await channelsPage.toBeVisible();

        // # Open the sidebar menu
        await page.locator('button.menu-toggle').click();
        await expect(page.locator('#sidebar-menu')).toBeVisible();

        // # Click the Saved messages button
        await page.locator('#flaggedPosts').click();

        // * The RHS is open and the loading spinner eventually goes away
        await expect(channelsPage.sidebarRight.container).toBeVisible();
        await expect(channelsPage.sidebarRight.container.locator('#loadingSpinner')).toHaveCount(0);
    });

    /**
     * @objective Verify searching from the mobile search box eventually finishes loading results.
     */
    test('Searching eventually loads the results', {tag: '@search'}, async ({pw}) => {
        const {team, user} = await pw.initSetup();
        const {channelsPage} = await pw.testBrowser.login(user);
        await channelsPage.goto(team.name, 'town-square');
        await channelsPage.toBeVisible();

        // # Open the mobile search box
        await channelsPage.mobileNavbar.openSearch();
        const searchInput = channelsPage.sidebarRight.mobileSearchInput;
        await expect(searchInput).toBeVisible();

        // # Type any string and hit Enter
        await searchInput.fill('test');
        await searchInput.press('Enter');

        // * The loading spinner eventually goes away
        await expect(channelsPage.sidebarRight.container).toBeVisible();
        await expect(channelsPage.sidebarRight.container.locator('#loadingSpinner')).toHaveCount(0);
    });

    /**
     * @objective Verify user (from:) and channel (in:) autocomplete work in the mobile search box.
     */
    test('should be able to autocomplete users and channels in mobile view', {tag: '@search'}, async ({pw}) => {
        const {team, user} = await pw.initSetup();
        const {channelsPage, page} = await pw.testBrowser.login(user);
        await channelsPage.goto(team.name, 'town-square');
        await channelsPage.toBeVisible();

        // # Open the mobile search box
        await channelsPage.mobileNavbar.openSearch();
        const searchInput = channelsPage.sidebarRight.mobileSearchInput;
        await expect(searchInput).toBeVisible();

        // # Trigger the user autocomplete
        await searchInput.pressSequentially('from:');

        // * The autocomplete is visible and lists the user
        const listbox = page.getByRole('listbox');
        const userOption = listbox.getByRole('option').filter({hasText: user.username});
        await expect(userOption).toBeVisible();

        // # Select the user
        await userOption.click();

        // * The autocomplete closed and the username was added to the query
        await expect(listbox).not.toBeVisible();
        await expect(searchInput).toHaveValue(`from:${user.username} `);

        // # Trigger the channel autocomplete
        await searchInput.pressSequentially('in:');

        // * The autocomplete is visible and lists channels
        const channelOption = listbox.getByRole('option').filter({hasText: 'Off-Topic'});
        await expect(channelOption).toBeVisible();

        // # Select the Off-Topic channel
        await channelOption.click();

        // * The autocomplete closed and the channel was added to the query
        await expect(listbox).not.toBeVisible();
        await expect(searchInput).toHaveValue(`from:${user.username} in:off-topic `);
    });
});
