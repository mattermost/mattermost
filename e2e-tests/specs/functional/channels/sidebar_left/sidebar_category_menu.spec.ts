// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import {expect, test} from '@mattermost/playwright-lib';
import type {PlaywrightExtended} from '@mattermost/playwright-lib';

import {categoryGroup, clickCategoryMenuItem, openSidebarChannelMenu} from './sidebar_helpers';

async function setup(pw: PlaywrightExtended) {
    const {team, user} = await pw.initSetup();
    const {channelsPage, page} = await pw.testBrowser.login(user);
    await channelsPage.goto(team.name, 'town-square');
    await channelsPage.toBeVisible();

    return {channelsPage, page};
}

/**
 * @objective Verify the category menu of the Channels category has a "Create New Category" option that opens the
 * Create New Category modal.
 */
test(
    'MM-T3171_1 Verify that the 3-dot menu on the Channels Category contains an option to Create New Category',
    {tag: '@channel_sidebar'},
    async ({pw}) => {
        const {channelsPage, page} = await setup(pw);

        // # Choose "Create New Category" from the Channels category menu
        await clickCategoryMenuItem(channelsPage, {
            headerName: 'CHANNELS',
            itemName: 'Create New Category',
            menuButtonName: 'Channels',
        });

        // * Verify the Create New Category modal is shown
        const modal = page.locator('#editCategoryModal');
        await expect(modal).toBeVisible();
        await expect(modal.getByText('Create New Category', {exact: true})).toBeVisible();

        // # Close the modal
        await page.keyboard.press('Escape');
        await expect(modal).not.toBeVisible();
    },
);

/**
 * @objective Verify the category menu of the Favorites category has a "Create New Category" option that opens the
 * Create New Category modal.
 */
test(
    'MM-T3171_2 Verify that the 3-dot menu on the Favourites Category contains an option to Create New Category, and that the Create New Category modal shows',
    {tag: '@channel_sidebar'},
    async ({pw}) => {
        const {channelsPage, page} = await setup(pw);

        // * Verify the channel starts in the CHANNELS category
        await expect(categoryGroup(channelsPage, 'CHANNELS').locator('#sidebarItem_town-square')).toBeVisible();

        // # Open the channel menu and select the Favorite option
        const channelMenu = await openSidebarChannelMenu(channelsPage, 'town-square');
        await channelMenu.getByRole('menuitem', {name: 'Favorite', exact: true}).click();

        // * Verify the channel has moved to the FAVORITES category
        await expect(categoryGroup(channelsPage, 'FAVORITES').locator('#sidebarItem_town-square')).toBeVisible();

        // # Choose "Create New Category" from the Favorites category menu
        await clickCategoryMenuItem(channelsPage, {
            headerName: 'FAVORITES',
            itemName: 'Create New Category',
            menuButtonName: 'Favorites',
        });

        // * Verify the Create New Category modal is shown
        const modal = page.locator('#editCategoryModal');
        await expect(modal).toBeVisible();

        // # Close the modal
        await page.keyboard.press('Escape');
        await expect(modal).not.toBeVisible();
    },
);
