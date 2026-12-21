// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import {expect, test} from '@mattermost/playwright-lib';

/**
 * @objective Verify Ctrl+Up and Ctrl+Down leave an unsent draft in place and only move the cursor.
 */
test(
    'MM-T1255 leaves an unsent draft unchanged for Ctrl+Up and Ctrl+Down',
    {tag: '@keyboard_shortcuts'},
    async ({pw}) => {
        const {user, team} = await pw.initSetup();
        const message = 'Test message from User 1';

        // # Type a draft without posting it
        const {channelsPage, page} = await pw.testBrowser.login(user);
        await channelsPage.goto(team.name, 'town-square');
        await channelsPage.toBeVisible();
        const input = channelsPage.centerView.postCreate.input;
        await input.fill(message);

        // # Press Ctrl+Down
        await page.keyboard.press('Control+ArrowDown');

        // * Verify the draft is unchanged, still focused, and the cursor is at the end
        await expect(input).toBeFocused();
        await expect(input).toHaveValue(message);
        await expect
            .poll(async () => input.evaluate((element: HTMLTextAreaElement) => element.selectionStart))
            .toBe(message.length);
        await expect
            .poll(async () => input.evaluate((element: HTMLTextAreaElement) => element.selectionEnd))
            .toBe(message.length);

        // # Press Ctrl+Up
        await page.keyboard.press('Control+ArrowUp');

        // * Verify the draft is unchanged and the cursor is at the start
        await expect(input).toBeFocused();
        await expect(input).toHaveValue(message);
        await expect.poll(async () => input.evaluate((element: HTMLTextAreaElement) => element.selectionStart)).toBe(0);
        await expect.poll(async () => input.evaluate((element: HTMLTextAreaElement) => element.selectionEnd)).toBe(0);
    },
);
