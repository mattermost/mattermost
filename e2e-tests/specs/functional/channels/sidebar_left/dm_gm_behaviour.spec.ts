// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import fs from 'node:fs';
import path from 'node:path';

import {assetPath, expect, test} from '@mattermost/playwright-lib';
import type {PlaywrightExtended} from '@mattermost/playwright-lib';

import {categoryGroup, moveChannelToCategory} from './sidebar_helpers';

/**
 * Creates a user with admin rights and logs them in on Town Square.
 */
async function setup(pw: PlaywrightExtended) {
    const {adminClient, userClient, team, user} = await pw.initSetup();
    await adminClient.updateUserRoles(user.id, 'system_user system_admin');

    const {channelsPage, page} = await pw.testBrowser.login(user);
    await channelsPage.goto(team.name, 'town-square');
    await channelsPage.toBeVisible();

    return {adminClient, userClient, team, user, channelsPage, page};
}

/**
 * @objective Verify opening a new DM from the Direct Messages category makes the DM appear in the sidebar.
 */
test(
    'MM-T2016_1 Opening a new DM should make sure the DM appears in the sidebar',
    {tag: '@channel_sidebar'},
    async ({pw}) => {
        const {adminClient, channelsPage} = await setup(pw);
        const newUser = await pw.createNewUserProfile(adminClient);

        // # Click the + button next to the DM category and select the new user
        const modal = await channelsPage.openDirectChannelsModal();
        await modal.selectUser(newUser);

        // # Click Go
        await modal.goToChannel();

        // * Verify a DM channel shows up in the sidebar
        await expect(channelsPage.sidebarLeft.item(newUser.username)).toBeVisible();
    },
);

/**
 * @objective Verify a DM with a bot appears in the sidebar and shows the default bot avatar.
 */
test(
    'MM-T2016_2 Opening a new DM with a bot should make sure the DM appears in the sidebar, and the bot icon should be present',
    {tag: '@channel_sidebar'},
    async ({pw}) => {
        const {userClient, channelsPage, page} = await setup(pw);

        // # Create a bot, which sends its creator a direct message
        const bot = await userClient.createBot({username: `bot${pw.random.id()}`, display_name: 'Test Bot'});

        // * Verify a DM channel with the bot shows up in the sidebar
        const botItem = channelsPage.sidebarLeft.item(bot.username);
        await expect(botItem).toBeVisible();

        // * Verify the bot icon appears and matches the default bot avatar
        const avatar = botItem.locator('.Avatar');
        await expect(avatar).toBeVisible();
        const src = await avatar.getAttribute('src');
        expect(src).toBeTruthy();
        const response = await page.request.get(src ?? '');
        expect(response.ok()).toBe(true);
        expect(await response.body()).toEqual(fs.readFileSync(path.join(assetPath, 'bot-default-avatar.png')));
    },
);

/**
 * @objective Verify receiving a DM from a user shows the DM in the sidebar, and closing and receiving another message
 * re-opens it.
 */
test(
    'MM-T2016_3 Receiving a DM from a user should show the DM in the sidebar',
    {tag: '@channel_sidebar'},
    async ({pw}) => {
        const {adminClient, user, channelsPage} = await setup(pw);
        const newUser = await pw.createNewUserProfile(adminClient);
        const dmChannel = await adminClient.createDirectChannel([user.id, newUser.id]);

        // # Post a message as the new user
        await adminClient.createPost({channel_id: dmChannel.id, user_id: newUser.id, message: `Hey ${user.username}`});

        // * Verify a DM channel shows up in the sidebar
        await expect(channelsPage.sidebarLeft.item(newUser.username)).toBeVisible();
        await channelsPage.sidebarLeft.item(newUser.username).click();

        // # Close the new DM
        await channelsPage.closeGroupMessage();

        // * Verify the DM channel disappears
        await expect(channelsPage.sidebarLeft.item(newUser.username)).not.toBeVisible();

        // # Post a message as the new user again
        await adminClient.createPost({
            channel_id: dmChannel.id,
            user_id: newUser.id,
            message: `Hello ${user.username}`,
        });

        // * Verify the DM channel re-appears in the sidebar
        await expect(channelsPage.sidebarLeft.item(newUser.username)).toBeVisible();
    },
);

/**
 * @objective Verify opening a new GM from the Direct Messages category makes the GM appear in the sidebar.
 */
test(
    'MM-T2017_1 Opening a new GM should make sure the GM appears in the sidebar',
    {tag: '@channel_sidebar'},
    async ({pw}) => {
        const {adminClient, channelsPage} = await setup(pw);
        const user1 = await pw.createNewUserProfile(adminClient);
        const user2 = await pw.createNewUserProfile(adminClient);

        // # Click the + button next to the DM category and select both users
        const modal = await channelsPage.openDirectChannelsModal();
        await modal.selectUser(user1);
        await modal.selectUser(user2);

        // # Click Go
        await modal.goToChannel();

        // * Verify a GM channel shows up in the sidebar
        const gmItem = channelsPage.sidebarLeft.container.locator('.SidebarLink').filter({hasText: user1.username});
        await expect(gmItem).toBeVisible();
        await expect(gmItem).toContainText(user2.username);
    },
);

/**
 * @objective Verify receiving a message in a GM shows the GM in the sidebar, and closing and receiving another message
 * re-opens it.
 */
test(
    'MM-T2017_2 Receiving a DM from a user should show the DM in the sidebar',
    {tag: '@channel_sidebar'},
    async ({pw}) => {
        const {adminClient, user, channelsPage} = await setup(pw);
        const user1 = await pw.createNewUserProfile(adminClient);
        const user2 = await pw.createNewUserProfile(adminClient);
        const gmChannel = await adminClient.createGroupChannel([user.id, user1.id, user2.id]);

        // # Post a message as one of the users
        await adminClient.createPost({channel_id: gmChannel.id, user_id: user1.id, message: `Hey ${user.username}`});

        // * Verify a GM channel shows up in the sidebar
        await expect(channelsPage.sidebarLeft.item(gmChannel.name)).toBeVisible();
        await channelsPage.sidebarLeft.item(gmChannel.name).click();

        // # Close the new GM
        await channelsPage.closeGroupMessage();

        // * Verify the GM channel disappears
        await expect(channelsPage.sidebarLeft.container.locator(`#sidebarItem_${gmChannel.name}`)).not.toBeVisible();

        // # Post a message as the user again
        await adminClient.createPost({channel_id: gmChannel.id, user_id: user1.id, message: `Hello ${user.username}`});

        // * Verify the GM channel re-appears in the sidebar
        await expect(channelsPage.sidebarLeft.container.locator(`#sidebarItem_${gmChannel.name}`)).toBeVisible();
    },
);

/**
 * @objective Verify opening a GM that already lives in a custom category does not duplicate it in the Direct Messages
 * category.
 */
test('MM-T2017_3 Should not double already open GMs in a custom category', {tag: '@channel_sidebar'}, async ({pw}) => {
    const {adminClient, userClient, user, channelsPage, page} = await setup(pw);
    const user1 = await pw.createNewUserProfile(adminClient);
    const user2 = await pw.createNewUserProfile(adminClient);
    // The user creates the GM, so that it has the same three members as the one the DM modal opens: a GM created by
    // the admin client would have the admin as a member as well
    const gmChannel = await userClient.createGroupChannel([user1.id, user2.id]);

    // # Post a message as one of the users
    await adminClient.createPost({channel_id: gmChannel.id, user_id: user1.id, message: `Hey ${user.username}`});

    // * Verify a GM channel shows up in the sidebar
    await expect(channelsPage.sidebarLeft.item(gmChannel.name)).toBeVisible();
    await channelsPage.sidebarLeft.item(gmChannel.name).click();

    // # Move the GM to a new custom category
    const categoryName = `Category ${user1.username}`;
    await moveChannelToCategory(channelsPage, gmChannel.name, categoryName, true);

    // * Verify the GM has moved to the new category
    const customGroup = categoryGroup(channelsPage, categoryName);
    await expect(customGroup.locator(`#sidebarItem_${gmChannel.name}`)).toBeVisible();

    // # Go to Town Square
    await channelsPage.sidebarLeft.goToItem('town-square');
    await expect(page).toHaveURL(/\/channels\/town-square/);

    // # Open the GM again with the same users from the DM modal
    const modal = await channelsPage.openDirectChannelsModal();
    await modal.selectUser(user1);
    await modal.selectUser(user2);
    await modal.goToChannel();

    // * Verify we switched to the GM
    await expect(page).toHaveURL(new RegExp(`/messages/${gmChannel.name}`));

    // * Verify the GM is in the original category and was not duplicated in the DM category
    await expect(customGroup.locator(`#sidebarItem_${gmChannel.name}`)).toBeVisible();
    await expect(categoryGroup(channelsPage, 'DIRECT MESSAGES').locator(`#sidebarItem_${gmChannel.name}`)).toHaveCount(
        0,
    );
});
