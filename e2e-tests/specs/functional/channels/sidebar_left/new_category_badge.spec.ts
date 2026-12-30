// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import {expect, test} from '@mattermost/playwright-lib';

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
        const categoryName = await channelsPage.sidebarLeft.createCategoryFromSidebarMenu(`new-${pw.random.id()}`);
        const newBadge = channelsPage.sidebarLeft.categoryNewLabel(categoryName);
        const dropTarget = channelsPage.sidebarLeft.categoryNewDropBox(categoryName);

        // * Verify the new category has the required badge and drop target
        await expect(newBadge).toBeVisible();
        await expect(dropTarget).toBeVisible();

        // # Move Town Square into the new category
        await channelsPage.sidebarLeft.moveChannelToCategory('town-square', categoryName);

        // * Verify the new category badge and drop target have been removed
        await expect(channelsPage.sidebarLeft.categoryItem(categoryName, 'town-square')).toBeVisible();
        await expect(newBadge).toHaveCount(0);
        await expect(dropTarget).toHaveCount(0);

        // # Move Town Square out of the new category
        await channelsPage.sidebarLeft.moveChannelToCategory('town-square', 'Channels');

        // * Verify Town Square has moved out of the new category
        await expect(channelsPage.sidebarLeft.categoryItem(categoryName, 'town-square')).toHaveCount(0);

        // * Verify the new category badge and drop target did not reappear
        await expect(newBadge).toHaveCount(0);
        await expect(dropTarget).toHaveCount(0);
    },
);
