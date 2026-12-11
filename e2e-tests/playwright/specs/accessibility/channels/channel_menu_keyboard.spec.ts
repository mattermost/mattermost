// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import {expect, test} from '@mattermost/playwright-lib';

/**
 * @objective Verify that typing a letter in a menu moves focus to the matching item without
 * the message box taking focus, so Enter then activates that item.
 */
test(
    'jumps to a channel menu item by its first letter and opens it with Enter',
    {tag: ['@accessibility', '@channel_menu', '@keyboard_navigation']},
    async ({pw}) => {
        // # Create and sign in a new user
        const {user, team} = await pw.initSetup();
        const {page, channelsPage} = await pw.testBrowser.login(user);

        // # Visit a default channel page
        await channelsPage.goto(team.name, 'town-square');
        await channelsPage.toBeVisible();

        // # Open the channel menu
        const channelMenu = await channelsPage.openChannelMenu();

        // # Type the first letter of "Notification Preferences"
        await page.keyboard.press('n');

        // * Verify focus is on that item, not the message box
        await expect(channelMenu.notificationPreferences).toBeFocused();

        // # Press Enter once
        await page.keyboard.press('Enter');

        // * Verify the first Enter opens Notification Preferences
        await channelsPage.channelNotificationPreferencesModal.toBeVisible();
    },
);
