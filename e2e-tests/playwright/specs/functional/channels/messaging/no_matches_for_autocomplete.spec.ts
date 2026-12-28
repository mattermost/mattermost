// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import {expect, test} from '@mattermost/playwright-lib';

/**
 * @objective Verify an @mention with no matching user posts as plain text instead of a mention link.
 */
test('MM-T270 No matches for user autocomplete', {tag: '@messaging'}, async ({pw}) => {
    const {user, team} = await pw.initSetup();
    const missing = `nonexistent${pw.random.id()}`;

    // # Type an @mention that matches nobody
    const {channelsPage} = await pw.testBrowser.login(user);
    await channelsPage.goto(team.name, 'town-square');
    await channelsPage.toBeVisible();
    await channelsPage.centerView.postCreate.typeMessage(`@${missing}`);

    // * Verify no suggestion list is offered
    await expect(channelsPage.centerView.postCreate.suggestionList).toBeHidden();

    // # Send the message with the Send button: the composer ignores Enter for 500 ms after the channel opens
    await channelsPage.centerView.postCreate.sendMessage();
    const post = await channelsPage.getLastPost();

    // * Verify the name is posted and is not a mention link
    await expect(post.container.locator(`[data-mention="${missing}"]`)).toContainText(`@${missing}`);
    await expect(post.container.locator('.mention-link')).toHaveCount(0);
});

/**
 * @objective Verify a ~channel mention with no matching channel posts as plain text instead of a channel link.
 */
test('MM-T269 No matches for channel autocomplete', {tag: '@messaging'}, async ({pw}) => {
    const {user, team} = await pw.initSetup();
    const missing = `nonexistent${pw.random.id()}`;

    // # Type a channel mention that matches nobody
    const {channelsPage} = await pw.testBrowser.login(user);
    await channelsPage.goto(team.name, 'town-square');
    await channelsPage.toBeVisible();
    await channelsPage.centerView.postCreate.typeMessage(`~${missing}`);

    // * Verify no suggestion list is offered
    await expect(channelsPage.centerView.postCreate.suggestionList).toBeHidden();

    // # Send the message
    await channelsPage.centerView.postCreate.input.press('Enter');
    const post = await channelsPage.getLastPost();

    // * Verify the name is posted and is not a channel link
    await expect(post.container).toContainText(`~${missing}`);
    await expect(post.container.locator(`[data-channel-mention="${missing}"]`)).toHaveCount(0);
    await expect(post.container.locator('.mention-link')).toHaveCount(0);
});
