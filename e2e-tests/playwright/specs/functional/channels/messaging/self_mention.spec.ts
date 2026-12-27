// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import {expect, test} from '@mattermost/playwright-lib';

/**
 * @objective Verify a mention of the current user stays highlighted when it is followed by punctuation.
 */
test('highlights a self mention followed by punctuation', {tag: '@messaging'}, async ({pw}) => {
    const {user, team} = await pw.initSetup();

    // # Log in and open Off-Topic
    const {channelsPage} = await pw.testBrowser.login(user);
    await channelsPage.goto(team.name, 'off-topic');
    await channelsPage.toBeVisible();

    const suffixes = [' ', '.', '_', '-', ','];
    for (const suffix of suffixes) {
        const message = `@${user.username}${suffix}`;

        // # Post a self mention with this trailing character
        await channelsPage.postMessage(message);

        // * Verify this mention, not the previous post, is highlighted
        const post = await channelsPage.centerView.getPostByText(message);
        await expect(post.container.locator('.mention--highlight').getByText(`@${user.username}`)).toBeVisible();
    }
});

/**
 * @objective Verify a hashtag in a self-mention message can be opened from recent mentions and stays in the search results.
 */
test('opens a hashtag from a self-mention in recent mentions', {tag: '@messaging'}, async ({pw}) => {
    const {user, team} = await pw.initSetup();
    const token = pw.random.id();
    const message = `Hey @${user.username} check out #tryAI ${token}`;

    // # Post a self mention that also contains the hashtag, then open recent mentions
    const {channelsPage} = await pw.testBrowser.login(user);
    await channelsPage.goto(team.name, 'off-topic');
    await channelsPage.toBeVisible();
    await channelsPage.postMessage(message);
    await channelsPage.globalHeader.recentMentionsButton.click();
    await channelsPage.searchResultsPanel.toBeVisible();

    // * Verify recent mentions returns the message
    const result = channelsPage.searchResultsPanel.getResultByText(message);
    await expect(result).toBeVisible();

    // # Click the hashtag inside that result
    await result.getByRole('link', {name: '#tryAI'}).click();

    // * Verify the right-hand side switches to search results and still shows the message
    await expect(channelsPage.searchResultsPanel.container).toContainText('Search Results');
    await expect(channelsPage.searchResultsPanel.getResultByText(message)).toBeVisible();
});
