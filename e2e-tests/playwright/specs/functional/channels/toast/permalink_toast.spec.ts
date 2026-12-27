// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import {expect, test, testConfig} from '@mattermost/playwright-lib';

/**
 * @objective Verify Jump on a search result opens the post, highlights it, then returns to the channel URL.
 */
test("MM-T1791 Permalink 'Jump to' in Search", {tag: '@toast'}, async ({pw}) => {
    const message = `toast-search-${pw.random.id()}`;

    // # Post a message and search for it
    const {user, team} = await pw.initSetup();
    const {channelsPage, page} = await pw.testBrowser.login(user);
    await channelsPage.goto(team.name, 'town-square');
    await channelsPage.toBeVisible();
    await channelsPage.postMessage(message);
    const postId = await (await channelsPage.getLastPost()).getId();
    await channelsPage.globalHeader.openSearch();
    await channelsPage.searchBox.search(message);
    await channelsPage.searchResultsPanel.toBeVisible();

    // # Jump to the result
    await channelsPage.searchResultsPanel.jumpToResultWithText(message);

    // * Verify the post URL, highlight, then the channel URL after the highlight fades
    await expect(page).toHaveURL(new RegExp(`/${team.name}/channels/town-square/${postId}`));
    const post = await channelsPage.centerView.getPostById(postId);
    await expect(post.container).toHaveClass(/post--highlight/);
    await expect(post.container).not.toHaveClass(/post--highlight/);
    await expect(page).toHaveURL(new RegExp(`/${team.name}/channels/town-square(?:\\?|#|$)`));
});

/**
 * @objective Verify clicking a posted permalink highlights that post and then drops the post id from the URL.
 */
test('MM-T1792 Permalink post', {tag: '@toast'}, async ({pw}) => {
    const message = `toast-permalink-${pw.random.id()}`;

    // # Post a message, then post its permalink
    const {user, team} = await pw.initSetup();
    const {channelsPage, page} = await pw.testBrowser.login(user);
    await channelsPage.goto(team.name, 'off-topic');
    await channelsPage.toBeVisible();
    await channelsPage.postMessage(message);
    const postId = await (await channelsPage.getLastPost()).getId();
    const permalink = `${testConfig.baseURL}/${team.name}/pl/${postId}`;
    await channelsPage.postMessage(permalink);

    // # Click the permalink
    const permalinkPost = await channelsPage.getLastPost();
    await permalinkPost.body.getByRole('link', {name: permalink}).click();

    // * Verify the target post is highlighted and the URL returns to the channel
    await expect(page).toHaveURL(new RegExp(`/${team.name}/channels/off-topic/${postId}`));
    const post = await channelsPage.centerView.getPostById(postId);
    await expect(post.container).toHaveClass(/post--highlight/);
    await expect(post.container).not.toHaveClass(/post--highlight/);
    await expect(page).toHaveURL(new RegExp(`/${team.name}/channels/off-topic(?:\\?|#|$)`));
});
