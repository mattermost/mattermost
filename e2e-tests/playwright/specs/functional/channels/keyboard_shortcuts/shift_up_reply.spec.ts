// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import {expect, test} from '@mattermost/playwright-lib';

/**
 * @objective Verify Shift+Up opens the latest thread, focuses the reply box, and does so again after the thread is closed.
 */
test('MM-T1277 opens the latest thread with Shift+Up', {tag: '@keyboard_shortcuts'}, async ({pw}) => {
    const {user, team} = await pw.initSetup();

    // # Post a message and press Shift+Up from the center message box
    const {channelsPage, page} = await pw.testBrowser.login(user);
    await channelsPage.goto(team.name, 'off-topic');
    await channelsPage.toBeVisible();
    await channelsPage.postMessage('Hello World');
    await channelsPage.centerView.postCreate.input.focus();
    await page.keyboard.press('Shift+ArrowUp');

    // * Verify the thread opens and the reply box is focused
    await channelsPage.sidebarRight.toBeVisible();
    await expect(channelsPage.sidebarRight.postCreate.input).toBeFocused();

    // # Return to the center box and press Shift+Up again
    await channelsPage.centerView.postCreate.input.click();
    await page.keyboard.press('Shift+ArrowUp');

    // * Verify the reply box is focused again
    await expect(channelsPage.sidebarRight.postCreate.input).toBeFocused();

    // # Reply, close the thread, and press Shift+Up from the center box
    await channelsPage.sidebarRight.postCreate.typeMessage('This is a reply');
    await channelsPage.sidebarRight.postCreate.sendMessage();
    await channelsPage.sidebarRight.close();
    await expect(channelsPage.sidebarRight.container).not.toBeVisible();
    await channelsPage.centerView.postCreate.input.click();
    await page.keyboard.press('Shift+ArrowUp');

    // * Verify the thread with the reply opens and the reply box is focused
    await channelsPage.sidebarRight.toBeVisible();
    await channelsPage.sidebarRight.toContainText('This is a reply');
    await expect(channelsPage.sidebarRight.postCreate.input).toBeFocused();
});
