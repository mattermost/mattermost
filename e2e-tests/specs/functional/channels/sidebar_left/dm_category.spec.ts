// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import {expect, test} from '@mattermost/playwright-lib';
import type {PlaywrightExtended} from '@mattermost/playwright-lib';

import {categoryChannelLinks, keyboardDragDown, menuItem, openCategoryMenu, settleAnimations} from './sidebar_helpers';

/**
 * Creates a user with direct messages from 8 users, whose usernames are in alphabetical order, and logs the user in.
 * The messages are posted in alphabetical order, so the most recent conversation is the last one.
 */
async function setup(pw: PlaywrightExtended) {
    const {adminClient, team, user} = await pw.initSetup();

    const usernames: string[] = [];
    for (const prefix of ['a', 'c', 'd', 'j', 'p', 'u', 'x', 'z']) {
        const newUser = await pw.createNewUserProfile(adminClient, {prefix});
        const dmChannel = await adminClient.createDirectChannel([user.id, newUser.id]);
        await adminClient.createPost({channel_id: dmChannel.id, user_id: newUser.id, message: 'test'});
        usernames.push(newUser.username);
    }

    const {channelsPage} = await pw.testBrowser.login(user);
    await channelsPage.goto(team.name, 'town-square');
    await channelsPage.toBeVisible();

    return {channelsPage, usernames};
}

/**
 * @objective Verify the + button in the Direct Messages category header opens the direct messages modal.
 */
test('MM-T3156_1 Should open DM modal on click of + in category header', {tag: '@channel_sidebar'}, async ({pw}) => {
    const {channelsPage} = await setup(pw);

    // # Click the + button in the DIRECT MESSAGES category header
    await channelsPage.sidebarLeft.openDirectMessageButton.click();

    // * Verify the direct messages modal is visible, then close it
    await channelsPage.directChannelsModal.toBeVisible();
    await channelsPage.directChannelsModal.container.getByRole('button', {name: 'Close'}).click();
    await expect(channelsPage.directChannelsModal.container).not.toBeVisible();
});

/**
 * @objective Verify direct messages are ordered by recent interaction by default.
 */
test('MM-T3156_2 should order DMs based on recent interactions', {tag: '@channel_sidebar'}, async ({pw}) => {
    const {channelsPage, usernames} = await setup(pw);
    const usernamesReversed = [...usernames].reverse();

    // # Open the DIRECT MESSAGES category with the default recency sorting
    await expect(categoryChannelLinks(channelsPage, 'DIRECT MESSAGES')).toHaveCount(usernames.length);

    // * Verify the usernames are in reverse order, i.e. ordered by recent activity
    const links = categoryChannelLinks(channelsPage, 'DIRECT MESSAGES');
    await expect(links).toHaveCount(usernames.length);
    for (const [index, username] of usernamesReversed.entries()) {
        await expect(links.nth(index).locator('.SidebarChannelLinkLabel')).toContainText(username);
    }
});

/**
 * @objective Verify direct messages can be ordered alphabetically from the category menu.
 */
test('MM-T3156_3 should order DMs alphabetically', {tag: '@channel_sidebar'}, async ({pw}) => {
    const {channelsPage, usernames} = await setup(pw);

    // # Open the DIRECT MESSAGES category menu and change the sorting to alphabetical
    const menu = await openCategoryMenu(channelsPage, 'DIRECT MESSAGES', 'Direct Messages');
    await menu.getByRole('menuitem', {name: /^Sort/}).hover();
    await menuItem(channelsPage.page.locator('body'), 'Alphabetically').click();

    // * Verify the usernames are in alphabetical order
    const links = categoryChannelLinks(channelsPage, 'DIRECT MESSAGES');
    await expect(links).toHaveCount(usernames.length);
    for (const [index, username] of usernames.entries()) {
        await expect(links.nth(index).locator('.SidebarChannelLinkLabel')).toContainText(username);
    }
});

/**
 * @objective Verify direct messages cannot be rearranged with drag and drop.
 */
test('MM-T3156_4 should not be able to rearrange DMs', {tag: '@channel_sidebar'}, async ({pw}) => {
    const {channelsPage, usernames} = await setup(pw);

    // # Order the direct messages alphabetically
    const menu = await openCategoryMenu(channelsPage, 'DIRECT MESSAGES', 'Direct Messages');
    await menu.getByRole('menuitem', {name: /^Sort/}).hover();
    await menuItem(channelsPage.page.locator('body'), 'Alphabetically').click();
    const links = categoryChannelLinks(channelsPage, 'DIRECT MESSAGES');
    await expect(links.first().locator('.SidebarChannelLinkLabel')).toContainText(usernames[0]);

    // # Try to rearrange the first DM to be below the second one using the keyboard
    await keyboardDragDown(channelsPage, links.first());
    await settleAnimations(channelsPage);

    // * Verify the usernames are still in alphabetical order
    await expect(links).toHaveCount(usernames.length);
    for (const [index, username] of usernames.entries()) {
        await expect(links.nth(index).locator('.SidebarChannelLinkLabel')).toContainText(username);
    }
});
