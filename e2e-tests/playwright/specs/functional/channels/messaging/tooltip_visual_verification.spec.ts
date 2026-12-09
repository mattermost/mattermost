// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import type {Locator} from '@playwright/test';

import {expect, test} from '@mattermost/playwright-lib';

/**
 * @objective Verify the post hover menu shows tooltips for save, add reaction, and reply.
 */
test('MM-T133 Visual verification of tooltips on post hover menu', {tag: '@messaging'}, async ({pw}) => {
    const {adminClient, team, user} = await pw.initSetup();
    const [otherUser] = await adminClient.createUsers(team.id, 1, 'tooltip-dm');
    await adminClient.createDirectChannel([user.id, otherUser.id]);

    // # Open a direct message and post
    const {channelsPage} = await pw.testBrowser.login(user);
    await channelsPage.goto(team.name, `@${otherUser.username}`);
    await channelsPage.toBeVisible();
    await expect(channelsPage.centerView.channelIntro).toContainText(
        `This is the start of your direct message history with ${otherUser.username}.`,
    );
    await channelsPage.postMessage('Test');
    const post = await channelsPage.getLastPost();
    const postId = await post.getId();
    await post.hover();

    // * Verify each hover-menu control shows and hides its tooltip
    await expectTooltip(post.container, post.container.locator(`#CENTER_flagIcon_${postId}`), 'Save Message');
    await expectTooltip(post.container, post.container.locator(`#CENTER_reaction_${postId}`), 'Add Reaction');
    await expectTooltip(post.container, post.container.locator(`#CENTER_commentIcon_${postId}`), 'Reply');
});

async function expectTooltip(post: Locator, target: Locator, label: string) {
    // The hover menu, including Add Reaction, is hidden until the pointer is on the post.
    await post.hover();
    await target.hover();
    const tooltip = post.page().getByRole('tooltip').filter({hasText: label});
    await expect(tooltip).toBeVisible();
    await post.getByTestId('post-message-text').hover();
    await expect(tooltip).toHaveCount(0);
}
