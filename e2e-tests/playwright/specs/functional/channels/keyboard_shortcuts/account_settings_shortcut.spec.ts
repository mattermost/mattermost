// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import {expect, test} from '@mattermost/playwright-lib';

/**
 * @objective Verify Ctrl+Shift+A opens Settings and pressing it again closes Settings.
 */
test('MM-T1252 opens and closes Settings with Ctrl+Shift+A', {tag: '@keyboard_shortcuts'}, async ({pw}) => {
    const {user, team} = await pw.initSetup();

    // # Focus the message box and open Settings
    const {channelsPage, page} = await pw.testBrowser.login(user);
    await channelsPage.goto(team.name, 'town-square');
    await channelsPage.toBeVisible();
    await channelsPage.centerView.postCreate.input.focus();
    await page.keyboard.press('Control+Shift+A');

    // * Verify Settings is open
    await channelsPage.settingsModal.toBeVisible();

    // # Press the shortcut again
    await page.keyboard.press('Control+Shift+A');

    // * Verify Settings closes
    await expect(channelsPage.settingsModal.container).not.toBeVisible();
});

/**
 * @objective Verify Ctrl+Shift+A opens Settings in the desktop layout.
 */
test('MM-T4441_1 opens Settings from the desktop layout', {tag: '@keyboard_shortcuts'}, async ({pw}) => {
    const {user, team} = await pw.initSetup();

    // # Focus the message box and open Settings
    const {channelsPage, page} = await pw.testBrowser.login(user);
    await channelsPage.goto(team.name, 'town-square');
    await channelsPage.toBeVisible();
    await channelsPage.centerView.postCreate.input.focus();
    await page.keyboard.press('Control+Shift+A');

    // * Verify Settings is open
    await channelsPage.settingsModal.toBeVisible();
    await channelsPage.settingsModal.close();
});

/**
 * @objective Verify Ctrl+Shift+A opens Settings in a narrow mobile layout.
 */
test('MM-T4441_2 opens Settings from the mobile layout', {tag: '@keyboard_shortcuts'}, async ({pw}) => {
    const {user, team} = await pw.initSetup();

    // # Use a phone-sized viewport and open Settings with the shortcut
    const {channelsPage, page} = await pw.testBrowser.login(user);
    await channelsPage.goto(team.name, 'town-square');
    await channelsPage.toBeVisible();
    await page.setViewportSize({width: 375, height: 667});
    await page.keyboard.press('Control+Shift+A');

    // * Verify Settings is open
    await channelsPage.settingsModal.toBeVisible();
    await channelsPage.settingsModal.close();
});

/**
 * @objective Verify Ctrl+A selects the message text and does not open Settings.
 */
test('Ctrl+A selects the message text and does not open Settings', {tag: '@keyboard_shortcuts'}, async ({pw}) => {
    const {user, team} = await pw.initSetup();
    const message = 'select me';

    // # Type a message and select it with Ctrl+A
    const {channelsPage, page} = await pw.testBrowser.login(user);
    await channelsPage.goto(team.name, 'town-square');
    await channelsPage.toBeVisible();
    const input = channelsPage.centerView.postCreate.input;
    await input.fill(message);
    await page.keyboard.press('Control+A');

    // * Verify Settings stays closed and the message text is selected
    await expect(channelsPage.settingsModal.container).not.toBeVisible();
    const selected = await input.evaluate((element: HTMLTextAreaElement) => {
        return element.value.substring(element.selectionStart, element.selectionEnd);
    });
    expect(selected).toBe(message);
});
