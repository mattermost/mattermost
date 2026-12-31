// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import {expect, test} from '@mattermost/playwright-lib';
import type {PlaywrightExtended} from '@mattermost/playwright-lib';

async function setup(pw: PlaywrightExtended) {
    const {team, user} = await pw.initSetup();
    const {channelsPage, page} = await pw.testBrowser.login(user);
    await channelsPage.goto(team.name, 'town-square');
    await channelsPage.toBeVisible();

    return {channelsPage, page};
}

/**
 * @objective Verify a new category can be created from the sidebar menu.
 */
test('MM-T3161_1 should create a new category from sidebar menu', {tag: '@channel_sidebar'}, async ({pw}) => {
    const {channelsPage} = await setup(pw);

    // # Create a category from the sidebar menu
    const categoryName = await channelsPage.sidebarLeft.createCategoryFromSidebarMenu(`category-${pw.random.id()}`);

    // * Verify the category exists
    await expect(channelsPage.sidebarLeft.categoryHeader(categoryName)).toBeVisible();
});

/**
 * @objective Verify a new category can be created from a category's menu.
 */
test('MM-T3161_2 should create a new category from category menu', {tag: '@channel_sidebar'}, async ({pw}) => {
    const {channelsPage} = await setup(pw);
    const categoryName = await channelsPage.sidebarLeft.createCategoryFromSidebarMenu(`category-${pw.random.id()}`);

    // # Create a new category from the category menu
    await channelsPage.sidebarLeft.clickCategoryMenuItem({headerName: categoryName, itemName: 'Create New Category'});
    const newCategoryName = `category-${pw.random.id()}`;
    await channelsPage.sidebarLeft.categoryModal.fillAndSubmit(newCategoryName);

    // * Verify the newly created category exists
    await expect(channelsPage.sidebarLeft.categoryHeader(newCategoryName)).toBeVisible();
});

/**
 * @objective Verify an existing channel can be moved to a new category.
 */
test('MM-T3161_3 move an existing channel to a new category', {tag: '@channel_sidebar'}, async ({pw}) => {
    const {channelsPage} = await setup(pw);
    const newCategoryName = `category-${pw.random.id()}`;

    // # Move Off-Topic to a new category
    await channelsPage.sidebarLeft.moveChannelToCategory('off-topic', newCategoryName, true);

    // * Verify the newly created category exists
    await expect(channelsPage.sidebarLeft.categoryHeader(newCategoryName)).toBeVisible();
});

/**
 * @objective Verify a category can be renamed from its menu.
 */
test('MM-T3163 Rename a category', {tag: '@channel_sidebar'}, async ({pw}) => {
    const {channelsPage} = await setup(pw);
    const categoryName = await channelsPage.sidebarLeft.createCategoryFromSidebarMenu(`category-${pw.random.id()}`);

    // # Rename the category from the category menu
    await channelsPage.sidebarLeft.clickCategoryMenuItem({headerName: categoryName, itemName: 'Rename Category'});
    const renamedCategory = `category-${pw.random.id()}`;
    await channelsPage.sidebarLeft.categoryModal.fillAndSubmit(renamedCategory);

    // * Verify the previous category no longer exists
    await expect(channelsPage.sidebarLeft.categoryHeader(categoryName)).toHaveCount(0);

    // * Verify the renamed category exists
    await expect(channelsPage.sidebarLeft.categoryHeader(renamedCategory)).toBeVisible();
});

/**
 * @objective Verify a category can be deleted from its menu.
 */
test('MM-T3165 Delete a category', {tag: '@channel_sidebar'}, async ({pw}) => {
    const {channelsPage} = await setup(pw);
    const categoryName = await channelsPage.sidebarLeft.createCategoryFromSidebarMenu(`category-${pw.random.id()}`);
    await expect(channelsPage.sidebarLeft.categoryHeader(categoryName)).toBeVisible();

    // # Delete the category from the category menu and confirm
    await channelsPage.sidebarLeft.clickCategoryMenuItem({headerName: categoryName, itemName: 'Delete Category'});
    await channelsPage.sidebarLeft.confirmDeleteCategory();

    // * Verify the deleted category no longer exists
    await expect(channelsPage.sidebarLeft.categoryHeader(categoryName)).toHaveCount(0);
});
