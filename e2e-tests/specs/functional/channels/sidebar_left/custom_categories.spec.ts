// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import {expect, test} from '@mattermost/playwright-lib';
import type {PlaywrightExtended} from '@mattermost/playwright-lib';

import {
    categoryHeaderButton,
    clickCategoryMenuItem,
    createCategoryFromSidebarMenu,
    fillCategoryModal,
    moveChannelToCategory,
} from './sidebar_helpers';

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
    const categoryName = await createCategoryFromSidebarMenu(pw, channelsPage);

    // * Verify the category exists
    await expect(categoryHeaderButton(channelsPage, categoryName)).toBeVisible();
});

/**
 * @objective Verify a new category can be created from a category's menu.
 */
test('MM-T3161_2 should create a new category from category menu', {tag: '@channel_sidebar'}, async ({pw}) => {
    const {channelsPage} = await setup(pw);
    const categoryName = await createCategoryFromSidebarMenu(pw, channelsPage);

    // # Create a new category from the category menu
    await clickCategoryMenuItem(channelsPage, {headerName: categoryName, itemName: 'Create New Category'});
    const newCategoryName = `category-${pw.random.id()}`;
    await fillCategoryModal(channelsPage, newCategoryName);

    // * Verify the newly created category exists
    await expect(categoryHeaderButton(channelsPage, newCategoryName)).toBeVisible();
});

/**
 * @objective Verify an existing channel can be moved to a new category.
 */
test('MM-T3161_3 move an existing channel to a new category', {tag: '@channel_sidebar'}, async ({pw}) => {
    const {channelsPage} = await setup(pw);
    const newCategoryName = `category-${pw.random.id()}`;

    // # Move Off-Topic to a new category
    await moveChannelToCategory(channelsPage, 'off-topic', newCategoryName, true);

    // * Verify the newly created category exists
    await expect(categoryHeaderButton(channelsPage, newCategoryName)).toBeVisible();
});

/**
 * @objective Verify a category can be renamed from its menu.
 */
test('MM-T3163 Rename a category', {tag: '@channel_sidebar'}, async ({pw}) => {
    const {channelsPage} = await setup(pw);
    const categoryName = await createCategoryFromSidebarMenu(pw, channelsPage);

    // # Rename the category from the category menu
    await clickCategoryMenuItem(channelsPage, {headerName: categoryName, itemName: 'Rename Category'});
    const renamedCategory = `category-${pw.random.id()}`;
    await fillCategoryModal(channelsPage, renamedCategory);

    // * Verify the previous category no longer exists
    await expect(categoryHeaderButton(channelsPage, categoryName)).toHaveCount(0);

    // * Verify the renamed category exists
    await expect(categoryHeaderButton(channelsPage, renamedCategory)).toBeVisible();
});

/**
 * @objective Verify a category can be deleted from its menu.
 */
test('MM-T3165 Delete a category', {tag: '@channel_sidebar'}, async ({pw}) => {
    const {channelsPage, page} = await setup(pw);
    const categoryName = await createCategoryFromSidebarMenu(pw, channelsPage);
    await expect(categoryHeaderButton(channelsPage, categoryName)).toBeVisible();

    // # Delete the category from the category menu and confirm
    await clickCategoryMenuItem(channelsPage, {headerName: categoryName, itemName: 'Delete Category'});
    await page.getByRole('dialog').getByRole('button', {name: 'Delete', exact: true}).click();

    // * Verify the deleted category no longer exists
    await expect(categoryHeaderButton(channelsPage, categoryName)).toHaveCount(0);
});
