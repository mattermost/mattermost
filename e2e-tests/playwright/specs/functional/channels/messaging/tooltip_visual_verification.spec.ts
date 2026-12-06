// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import type {Locator, Page} from '@playwright/test';

import {expect, test} from '@mattermost/playwright-lib';

/**
 * @objective Verify the post hover menu shows tooltips for save, add reaction, and reply.
 */
test('MM-T133 Visual verification of tooltips on post hover menu', {tag: '@messaging'}, async ({pw}) => {
    const {adminClient, team, user} = await pw.initSetup();
    const [otherUser] = await adminClient.createUsers(team.id, 1, 'tooltip-dm');
    await adminClient.createDirectChannel([user.id, otherUser.id]);

    // # Open a direct message and post
    const {channelsPage, page} = await pw.testBrowser.login(user);
    await channelsPage.goto(team.name, `@${otherUser.username}`);
    await channelsPage.toBeVisible();
    await expect(channelsPage.centerView.channelIntro).toContainText(
        `This is the start of your direct message history with ${otherUser.username}.`,
    );
    await channelsPage.postMessage('Test');
    const post = await channelsPage.getLastPost();
    await post.hover();

    // * Verify each hover-menu control shows and hides its tooltip
    await expectTooltip(page, post.postMenu.saveButton, 'Save Message');
    await expectTooltip(page, post.postMenu.addReactionButton, 'Add Reaction');
    await expectTooltip(page, post.postMenu.replyButton, 'Reply');
});

async function expectTooltip(page: Page, target: Locator, label: string) {
    await target.hover();
    const tooltip = page.getByRole('tooltip').filter({hasText: label});
    await expect(tooltip).toBeVisible();
    await page.mouse.move(0, 0);
    await expect(tooltip).toHaveCount(0);
}
