// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import {expect, test} from '@mattermost/playwright-lib';

import {seedPosts, setupToastChannel} from './toast_helpers';

/**
 * @objective Verify a permalink to the latest post does not show the message-history toast.
 */
test('Archive toast is not shown when visiting a permalink at the bottom', {tag: '@toast'}, async ({pw}) => {
    const {user, team, channel, otherClient, token} = await setupToastChannel(pw);
    const [only] = await seedPosts(otherClient, channel.id, 1, `${token}-link`);

    // # Open a permalink to the only, latest post
    const {channelsPage, page} = await pw.testBrowser.login(user);
    await page.goto(`/${team.name}/pl/${only.id}`);
    await channelsPage.toBeVisible();

    // * Verify the post is shown and the history toast stays hidden
    await expect(channelsPage.centerView.postViews.getByText(`${token}-link-00`)).toBeVisible();
    await channelsPage.centerView.toast.notToBeVisible();
});

/**
 * @objective Verify a permalink to a post above the latest one shows the message-history toast.
 */
test('Archive toast is shown when visiting a post which is not at the bottom', {tag: '@toast'}, async ({pw}) => {
    const {user, team, channel, otherClient, token} = await setupToastChannel(pw);
    const [target] = await seedPosts(otherClient, channel.id, 1, `${token}-link`);
    // The history toast appears only when the focused post is more than 1000px from the bottom.
    await seedPosts(otherClient, channel.id, 40, `${token}-after`, 'line '.repeat(12));

    // # Open a permalink to the older post
    const {channelsPage, page} = await pw.testBrowser.login(user);
    await page.goto(`/${team.name}/pl/${target.id}`);
    await channelsPage.toBeVisible();

    // * Verify the history toast is shown
    await expect(channelsPage.centerView.postViews.getByText(`${token}-link-00`)).toBeVisible();
    await channelsPage.centerView.toast.toBeVisible();
    await channelsPage.centerView.toast.toContainText('Viewing message history');
});
