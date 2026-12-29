// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import {expect, test} from '@mattermost/playwright-lib';

/**
 * @objective Verify Tab moves focus through the channels in the Direct Messages section of the sidebar.
 */
test('MM-T1472 Verify Tab Support in Direct Messages section', {tag: ['@accessibility', '@smoke']}, async ({pw}) => {
    const {adminClient, team, user} = await pw.initSetup();

    // # Create DMs with users whose names sort alphabetically, each with a message
    for (const prefix of ['a', 'c', 'd']) {
        const newUser = await pw.createNewUserProfile(adminClient, {prefix});
        await adminClient.addToTeam(team.id, newUser.id);
        const {client} = await pw.makeClient(newUser, {useCache: false});
        const dm = await client.createDirectChannel([user.id, newUser.id]);
        await client.createPost({channel_id: dm.id, message: 'test'});
    }

    const {channelsPage, page} = await pw.testBrowser.login(user);
    await channelsPage.goto(team.name, 'off-topic');
    await channelsPage.toBeVisible();

    // # Press Shift+Tab from the Create DM button once all the DMs are listed
    const dmSection = page
        .locator('.SidebarChannelGroup')
        .filter({has: page.getByRole('button', {name: 'DIRECT MESSAGES', exact: true})});
    await expect(dmSection.locator('.SidebarChannel .SidebarLink')).toHaveCount(3);
    const addDirectMessage = channelsPage.sidebarLeft.openDirectMessageButton;
    const header = dmSection.getByRole('button', {name: 'DIRECT MESSAGES', exact: true});
    await addDirectMessage.focus();
    await expect(addDirectMessage).toBeFocused();
    await page.keyboard.press('Shift+Tab');

    // * The Direct Messages section header has focus
    await expect(header).toBeFocused();

    // * Tab moves focus to the category options, then to the Create DM button
    await page.keyboard.press('Tab');
    await expect(dmSection.getByRole('button', {name: 'Direct Messages category options'})).toBeFocused();
    await page.keyboard.press('Tab');
    await expect(addDirectMessage).toBeFocused();
    await page.keyboard.press('Shift+Tab');
    await page.keyboard.press('Shift+Tab');
    await expect(header).toBeFocused();

    // * Focus moves through the channels in the Direct Messages section
    const links = dmSection.locator('.SidebarChannel .SidebarLink');
    const linkCount = await links.count();
    expect(linkCount).toBeGreaterThanOrEqual(3);
    for (let index = 0; index < 3; index++) {
        await page.keyboard.press('Tab');
    }
    for (let index = 0; index < linkCount; index++) {
        await expect(links.nth(index)).toBeFocused();

        // # Tab past the channel options button to the next channel
        for (let tab = 0; tab < 2; tab++) {
            await page.keyboard.press('Tab');
        }
    }
});
