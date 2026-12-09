// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import {expect, test} from '@mattermost/playwright-lib';

/**
 * @objective Verify Ctrl+Shift+L moves focus to the center message box from search and from an open reply thread.
 */
test(
    'MM-T1248 focuses the center message box from search and from a reply',
    {tag: '@keyboard_shortcuts'},
    async ({pw}) => {
        const {user, team} = await pw.initSetup();

        // # Open search so focus leaves the message box
        const {channelsPage, page} = await pw.testBrowser.login(user);
        await channelsPage.goto(team.name, 'town-square');
        await channelsPage.toBeVisible();
        await channelsPage.globalHeader.openSearch();
        await expect(channelsPage.searchBox.searchInput).toBeFocused();

        // # Press the focus shortcut
        await page.keyboard.press('Control+Shift+L');

        // * Verify the center message box is focused
        await expect(channelsPage.centerView.postCreate.input).toBeFocused();
        await page.keyboard.press('Escape');

        // # Open a reply thread and focus its textbox
        await channelsPage.postMessage(`hello${pw.random.id()}`);
        const post = await channelsPage.getLastPost();
        await post.reply();
        await channelsPage.sidebarRight.postCreate.input.focus();
        await expect(channelsPage.sidebarRight.postCreate.input).toBeFocused();

        // # Press the focus shortcut again
        await page.keyboard.press('Control+Shift+L');

        // * Verify focus returns to the center message box
        await expect(channelsPage.centerView.postCreate.input).toBeFocused();
    },
);

/**
 * @objective Verify Ctrl+Shift+L focuses the center message box while a reply thread is open.
 */
test(
    'MM-T1249 focuses the center message box while a reply thread is open',
    {tag: '@keyboard_shortcuts'},
    async ({pw}) => {
        const {user, team} = await pw.initSetup();

        // # Post a message and open its reply thread
        const {channelsPage, page} = await pw.testBrowser.login(user);
        await channelsPage.goto(team.name, 'town-square');
        await channelsPage.toBeVisible();
        await channelsPage.postMessage('Hello World!');
        const post = await channelsPage.getLastPost();
        await post.hover();
        await post.postMenu.openDotMenu();
        await channelsPage.postDotMenu.replyMenuItem.click();

        // * Verify the reply box is focused and the right sidebar is open
        await expect(channelsPage.sidebarRight.postCreate.input).toBeFocused();
        await channelsPage.sidebarRight.toBeVisible();

        // # Press the focus shortcut
        await page.keyboard.press('Control+Shift+L');

        // * Verify the center message box is focused
        await expect(channelsPage.centerView.postCreate.input).toBeFocused();
    },
);

/**
 * @objective Verify Ctrl+Shift+L focuses the center message box while search results are open.
 */
test(
    'MM-T1250 focuses the center message box while search results are open',
    {tag: '@keyboard_shortcuts'},
    async ({pw}) => {
        const {user, team} = await pw.initSetup();

        // # Run a search so the results sidebar is open
        const {channelsPage, page} = await pw.testBrowser.login(user);
        await channelsPage.goto(team.name, 'town-square');
        await channelsPage.toBeVisible();
        await channelsPage.searchFor('test');
        await expect(channelsPage.sidebarRight.container).toContainText('Search Results');

        // # Press the focus shortcut
        await page.keyboard.press('Control+Shift+L');

        // * Verify the center message box is focused
        await expect(channelsPage.centerView.postCreate.input).toBeFocused();
    },
);

/**
 * @objective Verify Ctrl+Shift+L does not move focus to the center message box while Settings or the invite dialog is open.
 */
test(
    'MM-T1251 does not focus the center message box while Settings or invite is open',
    {tag: '@keyboard_shortcuts'},
    async ({pw}) => {
        const {user, team} = await pw.initSetup();
        const {channelsPage, page} = await pw.testBrowser.login(user);
        await channelsPage.goto(team.name, 'town-square');
        await channelsPage.toBeVisible();

        // # Open Settings and press the focus shortcut
        await channelsPage.centerView.postCreate.input.focus();
        const settings = await channelsPage.openSettings();
        await page.keyboard.press('Control+Shift+L');

        // * Verify the center message box is not focused
        await expect(channelsPage.centerView.postCreate.input).not.toBeFocused();
        await settings.close();

        // # Open the invite dialog and press the focus shortcut
        await channelsPage.sidebarLeft.teamMenuButton.click();
        await channelsPage.teamMenu.clickInvitePeople();
        const invite = await channelsPage.getInvitePeopleModal(team.display_name);
        await invite.toBeVisible();
        await page.keyboard.press('Control+Shift+L');

        // * Verify the center message box is still not focused
        await expect(channelsPage.centerView.postCreate.input).not.toBeFocused();
        await invite.close();
    },
);
