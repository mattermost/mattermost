// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import {expect, test} from '@mattermost/playwright-lib';

import {categoryGroup, createCategoryFromSidebarMenu, moveChannelToCategory} from './sidebar_helpers';

/**
 * @objective Verify the "new" badge and drop target of a new category are shown until a channel is added to it.
 */
test(
    'MM-T3312 should show the new badge until a channel is added to the category',
    {tag: '@channel_sidebar'},
    async ({pw}) => {
        const {team, user} = await pw.initSetup();
        const {channelsPage} = await pw.testBrowser.login(user);
        await channelsPage.goto(team.name, 'town-square');
        await channelsPage.toBeVisible();

        // # Create a new category
        const categoryName = await createCategoryFromSidebarMenu(pw, channelsPage, `new-${pw.random.id()}`);
        const group = categoryGroup(channelsPage, categoryName);
        const newBadge = group.locator('.SidebarCategory_newLabel');
        const dropTarget = group.locator('.SidebarCategory_newDropBox');

        // * Verify the new category has the required badge and drop target
        await expect(newBadge).toBeVisible();
        await expect(dropTarget).toBeVisible();

        // # Move Town Square into the new category
        await moveChannelToCategory(channelsPage, 'town-square', categoryName);

        // * Verify the new category badge and drop target have been removed
        await expect(group.locator('#sidebarItem_town-square')).toBeVisible();
        await expect(newBadge).toHaveCount(0);
        await expect(dropTarget).toHaveCount(0);

        // # Move Town Square out of the new category
        await moveChannelToCategory(channelsPage, 'town-square', 'Channels');

        // * Verify Town Square has moved out of the new category
        await expect(group.locator('#sidebarItem_town-square')).toHaveCount(0);

        // * Verify the new category badge and drop target did not reappear
        await expect(newBadge).toHaveCount(0);
        await expect(dropTarget).toHaveCount(0);
    },
);
