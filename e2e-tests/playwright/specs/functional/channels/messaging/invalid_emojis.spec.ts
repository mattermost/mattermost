// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import {expect, test} from '@mattermost/playwright-lib';

/**
 * @objective Verify words that are not emoji shortcodes, including a timestamp, stay plain text.
 */
test('MM-T167 Terms that are not valid emojis render as plain text', {tag: '@messaging'}, async ({pw}) => {
    const {user, team} = await pw.initSetup();
    const timestamp = 'on Mon Jun 03 16:15:11 +0000 2019';

    // # Post a fake emoji and a timestamp
    const {channelsPage} = await pw.testBrowser.login(user);
    await channelsPage.goto(team.name, 'off-topic');
    await channelsPage.toBeVisible();
    await channelsPage.postMessage(':pickle:');

    // * The unknown shortcode is plain text, not an emoticon
    let post = await channelsPage.getLastPost();
    await post.toContainText(':pickle:');
    await expect(post.emoticon).toHaveCount(0);

    // # Post a timestamp that must not be rewritten
    await channelsPage.postMessage(timestamp);

    // * The timestamp is unchanged
    post = await channelsPage.getLastPost();
    await post.toContainText(timestamp);
    await expect(post.emoticon).toHaveCount(0);
});
