// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import path from 'node:path';

import type {Locator, Page} from '@playwright/test';

import {assetPath, expect, test, type ChannelsPage, type PlaywrightExtended} from '@mattermost/playwright-lib';

/**
 * @objective Verify the mention suggestion list in a reply opens above the reply composer when the thread has one message.
 */
test(
    'At-mention user autocomplete should open above the textbox in RHS when only one message is present',
    {tag: '@messaging'},
    async ({pw}) => {
        const {channelsPage} = await openOffTopic(pw);
        await channelsPage.postMessage('tiny');
        await (await channelsPage.getLastPost()).reply();
        await channelsPage.sidebarRight.toBeVisible();

        // # Type @ in the reply composer
        const reply = channelsPage.sidebarRight.postCreate.input;
        await reply.fill('@');

        // * Suggestions open above the reply composer
        await expectSuggestionsAbove(channelsPage.page, reply);
        await channelsPage.sidebarRight.close();
    },
);

/**
 * @objective Verify the mention suggestion list in a reply still opens above the composer after the thread is filled with messages.
 */
test(
    'At-mention user autocomplete should open above the textbox in RHS is filled with messages',
    {tag: '@messaging'},
    async ({pw}) => {
        const {channelsPage} = await openOffTopic(pw);
        await channelsPage.postMessage('tiny');
        await (await channelsPage.getLastPost()).reply();
        await channelsPage.sidebarRight.toBeVisible();

        // # Fill the thread with two long replies
        const huge = `${'word '.repeat(200)}\n`.repeat(8);
        await channelsPage.sidebarRight.postMessage(huge);
        await channelsPage.sidebarRight.postMessage(huge);

        // # Type @ in the reply composer
        const reply = channelsPage.sidebarRight.postCreate.input;
        await reply.fill('@');

        // * Suggestions still open above the reply composer
        await expectSuggestionsAbove(channelsPage.page, reply);
        await channelsPage.sidebarRight.close();
    },
);

/**
 * @objective Verify mention suggestions stay below the channel header while a tall draft with a file attachment is open.
 */
test(
    'MM-T70_1 At-mention user autocomplete is legible when it overlaps with channel header when drafting a long message containing a file attachment',
    {tag: '@messaging'},
    async ({pw}) => {
        // # At-mention user autocomplete is legible when it overlaps with channel header when drafting a long message containing a file attachment
        // * Verify the outcome
        const {channelsPage} = await openOffTopic(pw);
        await expectSuggestionsBelowHeader(channelsPage);
    },
);

/**
 * @objective Verify mention suggestions stay below the channel header for a tall attachment draft at 1280x900.
 */
test(
    'MM-T70_2 At-mention user autocomplete is legible when it overlaps with channel header when drafting a long message containing a file attachment (1280x900 viewport)',
    {tag: '@messaging'},
    async ({pw}) => {
        // * Verify the outcome
        const {channelsPage, page} = await openOffTopic(pw);

        // # Use the shorter viewport
        await page.setViewportSize({width: 1280, height: 900});
        await expectSuggestionsBelowHeader(channelsPage);
    },
);

async function openOffTopic(pw: PlaywrightExtended) {
    const {user, team} = await pw.initSetup();
    const {channelsPage, page} = await pw.testBrowser.login(user);
    await channelsPage.goto(team.name, 'off-topic');
    await channelsPage.toBeVisible();
    return {channelsPage, page};
}

async function expectSuggestionsAbove(page: Page, textbox: Locator) {
    const suggestions = page.locator('#suggestionList');
    await expect(suggestions).toBeVisible();
    const textBox = await textbox.boundingBox();
    const listBox = await suggestions.boundingBox();
    expect(textBox).not.toBeNull();
    expect(listBox).not.toBeNull();
    expect(textBox!.y).toBeGreaterThan(listBox!.y);
}

async function expectSuggestionsBelowHeader(channelsPage: ChannelsPage) {
    // # Attach a file and draft a tall message that ends in @
    const postCreate = channelsPage.centerView.postCreate;
    await postCreate.container.locator('input[type="file"]').setInputFiles(path.join(assetPath, 'mattermost.png'));
    await postCreate.toHaveFilePreview('mattermost.png');
    await postCreate.writeMessage(`${'h\n'.repeat(12)}h`);
    await postCreate.input.press('Shift+Enter');
    await postCreate.input.pressSequentially('@');

    // * The suggestion list starts below the channel header
    const header = channelsPage.centerView.header.container;
    const suggestions = channelsPage.page.locator('#suggestionList');
    await expect(header).toBeVisible();
    await expect(suggestions).toBeVisible();
    const headerBox = await header.boundingBox();
    const listBox = await suggestions.boundingBox();
    expect(headerBox).not.toBeNull();
    expect(listBox).not.toBeNull();
    expect(headerBox!.y).toBeLessThan(listBox!.y);
    expect(headerBox!.y + headerBox!.height).toBeLessThan(listBox!.y);
}
