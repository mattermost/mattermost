// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import type {PlaywrightExtended} from '@mattermost/playwright-lib';
import {expect, test} from '@mattermost/playwright-lib';

import {setMessageDisplay} from './helpers';

async function verifyLineBreaksRemainIntact(pw: PlaywrightExtended, mode: 'Standard' | 'Compact') {
    const {team, user} = await pw.initSetup();
    const {channelsPage, page} = await pw.testBrowser.login(user);
    await channelsPage.goto(team.name, 'off-topic');
    await channelsPage.toBeVisible();
    await setMessageDisplay(channelsPage, mode);

    const firstLine = `First line ${pw.random.id()}`;
    const secondLine = 'Second line';
    const input = channelsPage.centerView.postCreate.input;

    // # Enter two lines separated by a blank line
    await input.fill(firstLine);
    await input.press('Shift+Enter');
    await input.press('Shift+Enter');
    await input.pressSequentially(secondLine);
    await expect(input).toHaveValue(`${firstLine}\n\n${secondLine}`);

    // # Send the message
    const createPost = page.waitForResponse(
        (response) => response.url().endsWith('/api/v4/posts') && response.request().method() === 'POST',
    );
    await channelsPage.centerView.postCreate.sendMessageButton.click();
    expect((await createPost).status()).toBe(201);

    // * The text still includes the line breaks
    const post = await channelsPage.centerView.getPostByText(firstLine);
    await expect(post.container.getByTestId('post-message-text')).toHaveText(`${firstLine}\n${secondLine}`);

    // # Edit the post and append text
    await post.hover();
    await post.postMenu.openDotMenu();
    await channelsPage.postDotMenu.editMenuItem.click();
    await channelsPage.centerView.postEdit.toBeVisible();
    const editMessage = ',edited';
    await channelsPage.centerView.postEdit.input.pressSequentially(editMessage);
    await expect(channelsPage.centerView.postEdit.input).toContainText(editMessage);
    await channelsPage.centerView.postEdit.sendMessage();

    // * The post keeps the newline, has the edit text and the Edited indicator
    await expect(post.container.getByTestId('post-message-text')).toContainText(
        `${firstLine}\n${secondLine}${editMessage}`,
    );
    await expect(post.editedIndicator).toBeVisible();
}

/**
 * @objective Verify line breaks remain intact after editing a post in compact message display.
 */
test('MM-T103_1 Compact view: Line breaks remain intact after editing', {tag: '@account_setting'}, async ({pw}) => {
    // # Post a multi-line message and edit it in the chosen message display mode
    // * Verify the line breaks remain intact after editing
    await verifyLineBreaksRemainIntact(pw, 'Compact');
});

/**
 * @objective Verify line breaks remain intact after editing a post in standard message display.
 */
test('MM-T103_2 Standard view: Line breaks remain intact after editing', {tag: '@account_setting'}, async ({pw}) => {
    // # Post a multi-line message and edit it in the chosen message display mode
    // * Verify the line breaks remain intact after editing
    await verifyLineBreaksRemainIntact(pw, 'Standard');
});
