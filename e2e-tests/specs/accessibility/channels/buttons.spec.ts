// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import {expect, test} from '@mattermost/playwright-lib';

/**
 * @objective Verify the RHS expand and close buttons have accessible labels.
 */
test(
    'MM-T1459 Accessibility Support in RHS expand and close icons',
    {tag: ['@accessibility', '@rhs']},
    async ({pw}) => {
        const {team, user} = await pw.initSetup();
        const {channelsPage, page} = await pw.testBrowser.login(user);
        await channelsPage.goto(team.name, 'off-topic');
        await channelsPage.toBeVisible();
        await channelsPage.postMessage('hello');

        // # Open the thread in the RHS
        const lastPost = await channelsPage.getLastPost();
        await lastPost.hover();
        await lastPost.postMenu.reply();
        const rhs = channelsPage.sidebarRight;
        await rhs.toBeVisible();

        // * The expand and close buttons have accessible labels
        await expect(rhs.container.locator('button.sidebar--right__expand')).toHaveAttribute(
            'aria-label',
            'Expand Sidebar Icon',
        );
        await expect(rhs.container.locator('#rhsCloseButton')).toHaveAttribute('aria-label', 'Close');

        // # Close the sidebar
        await rhs.container.locator('#rhsCloseButton').click();
        await expect(page.locator('#sidebar-right')).toHaveCount(0);
    },
);

/**
 * @objective Verify the channel header favorite and pinned messages buttons are keyboard reachable and labelled.
 */
test(
    'MM-T1461 Accessibility Support in different buttons in Channel Header',
    {tag: ['@accessibility', '@channel_header']},
    async ({pw}) => {
        const {team, user} = await pw.initSetup();
        const {channelsPage, page} = await pw.testBrowser.login(user);
        await channelsPage.goto(team.name, 'off-topic');
        await channelsPage.toBeVisible();

        // # Post a message and pin it to the channel
        await channelsPage.postMessage('hello');
        const lastPost = await channelsPage.getLastPost();
        await lastPost.hover();
        await lastPost.postMenu.openDotMenu();
        await page.getByRole('menuitem', {name: 'Pin to Channel'}).click();

        const favoriteButton = page.locator('#toggleFavorite');
        const pinButton = page.locator('#channelHeaderPinButton');

        // # Focus the favorite button via keyboard navigation
        await favoriteButton.focus();
        await page.keyboard.press('Shift+Tab');
        await page.keyboard.press('Tab');

        // * The favorite button is focused and labelled
        await expect(favoriteButton).toBeFocused();
        await expect(favoriteButton).toHaveAttribute('aria-label', 'add to favorites');

        // # Add the channel to favorites
        await favoriteButton.click();

        // * The label reflects that the channel is a favorite
        await expect(favoriteButton).toHaveAttribute('aria-label', 'remove from favorites');

        // # Tab from the favorite button towards the pinned messages button
        await favoriteButton.focus();
        await page.keyboard.press('Shift+Tab');
        await page.keyboard.press('Tab');
        await page.keyboard.press('Tab');
        await page.keyboard.press('Tab');
        await page.keyboard.press('Tab');

        // * The pinned messages button is focused and labelled
        await expect(pinButton).toBeFocused();
        await expect(pinButton).toHaveAttribute('aria-label', 'Pinned messages');
    },
);
