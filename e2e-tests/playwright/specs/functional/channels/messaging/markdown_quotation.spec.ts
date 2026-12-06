// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import {expect, test} from '@mattermost/playwright-lib';

/**
 * @objective Verify quote lines separated by blank lines render as one blockquote with three aligned paragraphs.
 */
test('MM-T189 Markdown quotation paragraphs', {tag: '@messaging'}, async ({pw}) => {
    const {user, team} = await pw.initSetup();
    const parts = ['this is', 'really', 'three quote lines'];

    // # Post three quote paragraphs separated by blank lines
    const {channelsPage} = await pw.testBrowser.login(user);
    await channelsPage.goto(team.name, 'off-topic');
    await channelsPage.toBeVisible();
    await channelsPage.postMessage(parts.map((part) => `>${part}`).join('\n\n'));

    const post = await channelsPage.getLastPost();
    const quotes = post.container.locator('.post-message__text > blockquote');
    const paragraphs = quotes.locator('> p');

    // * One blockquote holds three paragraphs with the typed text
    await expect(quotes).toHaveCount(1);
    await expect(paragraphs).toHaveCount(3);
    for (let i = 0; i < parts.length; i++) {
        await expect(paragraphs.nth(i)).toHaveText(parts[i]);
    }

    // * The paragraphs share a left edge
    const leftEdges = await paragraphs.evaluateAll((elements: HTMLElement[]) => {
        return elements.map((element) => element.getBoundingClientRect().left);
    });
    expect(leftEdges[1]).toBe(leftEdges[0]);
    expect(leftEdges[2]).toBe(leftEdges[0]);
});
