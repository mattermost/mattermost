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
        const {channelsPage} = await pw.testBrowser.login(user);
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
        await expect(channelsPage.accessibility.rhsExpandButton).toHaveAttribute('aria-label', 'Expand Sidebar Icon');
        await expect(channelsPage.accessibility.rhsCloseButton).toHaveAttribute('aria-label', 'Close');

        // # Close the sidebar
        await channelsPage.accessibility.rhsCloseButton.click();
        await expect(rhs.container).toHaveCount(0);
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
        await channelsPage.postDotMenu.pinToChannelMenuItem.click();

        const favoriteButton = channelsPage.centerView.header.favoriteToggle;
        const pinButton = channelsPage.centerView.header.pinnedMessagesButton;

        // * The header shows the pinned message before the keyboard moves through it, so it does not re-render midway
        await expect(pinButton).toContainText('1');

        // # Focus the favorite button via keyboard navigation, trying again if a re-render takes the focus away
        await expect(async () => {
            await favoriteButton.focus();
            await page.keyboard.press('Shift+Tab');
            await page.keyboard.press('Tab');
            await expect(favoriteButton).toBeFocused({timeout: 1000});
        }).toPass();

        // * The favorite button is labelled
        await expect(favoriteButton).toHaveAttribute('aria-label', 'add to favorites');

        // # Add the channel to favorites
        await favoriteButton.click();

        // * The label reflects that the channel is a favorite
        await expect(favoriteButton).toHaveAttribute('aria-label', 'remove from favorites');

        // # Tab from the favorite button towards the pinned messages button
        await expect(async () => {
            await favoriteButton.focus();
            await page.keyboard.press('Shift+Tab');
            await page.keyboard.press('Tab');
            await page.keyboard.press('Tab');
            await page.keyboard.press('Tab');
            await page.keyboard.press('Tab');
            await expect(pinButton).toBeFocused({timeout: 1000});
        }).toPass();

        // * The pinned messages button is labelled
        await expect(pinButton).toHaveAttribute('aria-label', 'Pinned messages');
    },
);
