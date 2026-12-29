// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import type {Locator} from '@playwright/test';

import {expect} from '@mattermost/playwright-lib';
import type {ChannelsPage, PlaywrightExtended} from '@mattermost/playwright-lib';

/**
 * The header of a category as a locator that is not anchored to the sidebar container. Playwright resolves the
 * locator of a `has` filter relative to the element it filters, so it can only be used there when it does not
 * start at an ancestor such as the sidebar container.
 */
function categoryHeaderInGroup(channelsPage: ChannelsPage, headerName: string): Locator {
    if (headerName === 'UNREADS') {
        return channelsPage.page.locator('.SidebarChannelGroupHeader--static').filter({hasText: headerName});
    }

    return channelsPage.page.getByRole('button', {name: headerName, exact: true});
}

/**
 * The header of a sidebar category, e.g. "CHANNELS" or a custom category's name. The "UNREADS" category's header is
 * static text rather than a button, since that category cannot be collapsed.
 */
export function categoryHeaderButton(channelsPage: ChannelsPage, headerName: string): Locator {
    const {container} = channelsPage.sidebarLeft;
    if (headerName === 'UNREADS') {
        return container.locator('.SidebarChannelGroupHeader--static').filter({hasText: headerName});
    }

    return container.getByRole('button', {name: headerName, exact: true});
}

/**
 * The sidebar category group (header and channel list) with the given header name.
 */
export function categoryGroup(channelsPage: ChannelsPage, headerName: string): Locator {
    return channelsPage.sidebarLeft.container
        .locator('.SidebarChannelGroup')
        .filter({has: categoryHeaderInGroup(channelsPage, headerName)});
}

/**
 * Locates the channel links of a category, in the order they are displayed.
 */
export function categoryChannelLinks(channelsPage: ChannelsPage, headerName: string): Locator {
    return categoryGroup(channelsPage, headerName).locator('.NavGroupContent li a[id^="sidebarItem_"]');
}

/**
 * Opens the "category options" menu of a sidebar category and returns the opened menu.
 * @param headerName The category's header text, e.g. "CHANNELS".
 * @param menuButtonName The name used in the category options button label, e.g. "Channels".
 */
export async function openCategoryMenu(channelsPage: ChannelsPage, headerName: string, menuButtonName = headerName) {
    const header = categoryHeaderButton(channelsPage, headerName);
    await expect(header).toBeVisible();

    // The options button is revealed on hover of the category header
    await header.hover();
    await channelsPage.sidebarLeft.container
        .getByRole('button', {name: `${menuButtonName} category options`, exact: true})
        .click();

    const menu = channelsPage.page.getByRole('menu', {name: 'Edit category menu'});
    await expect(menu).toBeVisible();

    return menu;
}

/**
 * Finds a menu item in a (sub)menu, whether it is exposed as a plain or as a radio menu item.
 */
export function menuItem(menu: Locator, name: string): Locator {
    return menu.getByRole('menuitem', {name, exact: true}).or(menu.getByRole('menuitemradio', {name, exact: true}));
}

/**
 * Opens a category's options menu and clicks one of its items.
 */
export async function clickCategoryMenuItem(
    channelsPage: ChannelsPage,
    {
        headerName,
        itemName,
        menuButtonName = headerName,
    }: {headerName: string; itemName: string; menuButtonName?: string},
) {
    const menu = await openCategoryMenu(channelsPage, headerName, menuButtonName);
    await menuItem(menu, itemName).click();
}

/**
 * Opens a category's options menu and picks a sorting option from its "Sort" submenu.
 */
export async function clickSortCategoryMenuItem(
    channelsPage: ChannelsPage,
    headerName: string,
    sortName: 'Alphabetically' | 'Recent activity' | 'Manually',
    menuButtonName = headerName,
) {
    const menu = await openCategoryMenu(channelsPage, headerName, menuButtonName);
    // The item's name includes the current sort, for example "Sort Manually"
    await menu.getByRole('menuitem', {name: /^Sort\b/}).hover();

    const submenu = channelsPage.page.getByRole('menu', {name: 'Sort submenu'});
    await expect(submenu).toBeVisible();
    await menuItem(submenu, sortName).click();
}

/**
 * Creates a category from the "Create new category" item of the sidebar's "+" menu.
 */
export async function createCategoryFromSidebarMenu(
    pw: PlaywrightExtended,
    channelsPage: ChannelsPage,
    categoryName = `category-${pw.random.id()}`,
) {
    await channelsPage.sidebarLeft.browseOrCreateChannelButton.click();
    await channelsPage.page.getByRole('menuitem', {name: 'Create new category'}).click();

    await fillCategoryModal(channelsPage, categoryName);

    return categoryName;
}

/**
 * Types a name in the open create/rename category modal and submits it with Enter.
 */
export async function fillCategoryModal(channelsPage: ChannelsPage, name: string) {
    const modal = channelsPage.page.locator('#editCategoryModal');
    await expect(modal).toBeVisible();

    const input = modal.getByPlaceholder('Name your category');
    await input.fill(name);
    await input.press('Enter');
    await expect(modal).not.toBeVisible();
}

/**
 * Opens the channel options menu of a sidebar channel (by its URL name) and returns the opened menu.
 */
export async function openSidebarChannelMenu(channelsPage: ChannelsPage, channelName: string) {
    await channelsPage.sidebarLeft.openChannelMenu(channelName);

    const menu = channelsPage.page.getByRole('menu', {name: 'Edit channel menu'});
    await expect(menu).toBeVisible();

    return menu;
}

/**
 * Moves a sidebar channel to a category from the channel menu's "Move to..." submenu.
 * @param channelName The channel's URL name.
 * @param categoryName The destination category, or the name of the new category when `newCategory` is set.
 */
export async function moveChannelToCategory(
    channelsPage: ChannelsPage,
    channelName: string,
    categoryName: string,
    newCategory = false,
) {
    const menu = await openSidebarChannelMenu(channelsPage, channelName);
    await menu.getByRole('menuitem', {name: 'Move to...'}).hover();

    const submenu = channelsPage.page.getByRole('menu', {name: 'Move to submenu'});
    await expect(submenu).toBeVisible();

    if (newCategory) {
        await menuItem(submenu, 'New Category').click();
        await fillCategoryModal(channelsPage, categoryName);
    } else {
        await menuItem(submenu, categoryName).click();
    }
}

/**
 * Opens Settings > Sidebar and sets "Group unread channels separately" to the given value.
 */
export async function setGroupUnreadsSeparately(channelsPage: ChannelsPage, enabled: boolean) {
    const settingsModal = await channelsPage.openSettings();
    const sidebarSettings = await settingsModal.openSidebarTab();
    await sidebarSettings.groupUnreadEditButton.click();
    await sidebarSettings.container.getByTestId(enabled ? 'showUnreadsCategoryOn' : 'showUnreadsCategoryOff').check();
    await sidebarSettings.container.getByRole('button', {name: 'Save', exact: true}).click();
    await expect(sidebarSettings.container.locator('#showUnreadsCategoryDesc')).toHaveText(enabled ? 'On' : 'Off');
    await settingsModal.closeButton.click();
}

/**
 * Whether a sidebar channel link is muted.
 */
export async function expectChannelMuted(channelsPage: ChannelsPage, channelName: string, muted: boolean) {
    const item = channelsPage.sidebarLeft.container.locator(`#sidebarItem_${channelName}`);
    if (muted) {
        await expect(item).toHaveClass(/muted/);
    } else {
        await expect(item).not.toHaveClass(/muted/);
    }
}

/**
 * The header row (not just the button) of a sidebar category, which carries the "muted" class.
 */
export function categoryHeaderRow(channelsPage: ChannelsPage, headerName: string): Locator {
    return channelsPage.sidebarLeft.container
        .locator('.SidebarChannelGroupHeader')
        .filter({has: categoryHeaderInGroup(channelsPage, headerName)});
}

/**
 * Lets the page process pending drag and drop animations. Dropping a dragged sidebar item has no observable
 * signal in the DOM, so this waits for a few animation frames before a test asserts that nothing moved.
 */
export async function settleAnimations(channelsPage: ChannelsPage, frames = 60) {
    await channelsPage.page.evaluate(async (count) => {
        for (let i = 0; i < count; i++) {
            await new Promise((resolve) => requestAnimationFrame(resolve));
        }
    }, frames);
}

/**
 * Moves a focused draggable sidebar element one position down with the keyboard (Space, ArrowDown, Space).
 */
export async function keyboardDragDown(channelsPage: ChannelsPage, handle: Locator) {
    const {keyboard} = channelsPage.page;
    await handle.focus();
    await keyboard.press('Space');
    await keyboard.press('ArrowDown');
    await settleAnimations(channelsPage, 30);
    await keyboard.press('Space');
}
