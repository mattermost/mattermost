// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import type {Page} from '@playwright/test';
import {CollapsedThreads} from '@mattermost/types/config';

import {expect, test} from '@mattermost/playwright-lib';

const dayMs = 24 * 60 * 60 * 1000;

/**
 * @objective Verify replying to a day-old message cites that message and does not change its timestamp.
 */
test('MM-T90 Reply to older message', {tag: '@messaging'}, async ({pw}) => {
    const {adminClient, adminUser, user, team} = await pw.initSetup();
    const patched = await adminClient.patchConfig({ServiceSettings: {CollapsedThreads: CollapsedThreads.DISABLED}});

    try {
        const channel = await adminClient.createPublicChannel(team.id, `Older ${pw.random.id()}`);
        await adminClient.addToChannel(user.id, channel.id);
        const rootMessage = 'Hello from yesterday';
        const replyText = 'A reply to an older post with attachment';

        // # Post a day-old message, then two newer ones
        const root = await adminClient.createPost({
            channel_id: channel.id,
            message: rootMessage,
            create_at: Date.now() - dayMs,
        });
        const {channelsPage, page} = await pw.testBrowser.login(user);
        await channelsPage.goto(team.name, channel.name);
        await channelsPage.toBeVisible();
        await channelsPage.postMessage('One');
        await channelsPage.postMessage('Two');

        // # Reply to the older message
        const rootPost = await channelsPage.centerView.getPostById(root.id);
        await rootPost.container.scrollIntoViewIfNeeded();
        await rootPost.reply();
        await channelsPage.sidebarRight.toBeVisible();
        await channelsPage.sidebarRight.postMessage(replyText);
        const rhsReply = await channelsPage.sidebarRight.getLastPost();
        const replyId = await elementPostId(rhsReply.container);

        // * Verify the center reply cites the older message and the RHS reply has no such link
        const centerReply = await channelsPage.centerView.getPostById(replyId);
        await expect(centerReply.container.getByTestId('post-link')).toContainText(
            `Commented on ${adminUser.username}'s message: ${rootMessage}`,
        );
        await centerReply.toContainText(replyText);
        await expect(rhsReply.container.getByTestId('post-link')).toHaveCount(0);
        await rhsReply.toContainText(replyText);

        // * Verify the older post's timestamp matches the RHS and differs from the reply
        const originalStamp = await stamp(page, `CENTER_time_${root.id}`);
        expect(await stamp(page, `RHS_ROOT_time_${root.id}`)).toBe(originalStamp);
        expect(await stamp(page, `CENTER_time_${replyId}`)).not.toBe(originalStamp);

        // # Close the RHS
        await channelsPage.sidebarRight.close();

        // * Verify the RHS is closed
        await expect(channelsPage.sidebarRight.container).not.toBeVisible();
    } finally {
        await patched.restore();
    }
});

async function elementPostId(container: {getAttribute: (name: string) => Promise<string | null>}) {
    let id = '';
    await expect
        .poll(async () => {
            const raw = (await container.getAttribute('id')) ?? '';
            id = raw.slice(raw.indexOf('_') + 1);
            return /^[a-z0-9]{26}$/.test(id);
        })
        .toBe(true);
    return id;
}

async function stamp(page: Page, id: string) {
    const time = page.locator(`#${id} time`);
    if ((await time.count()) > 0) {
        return (await time.first().getAttribute('datetime')) ?? '';
    }
    return ((await page.locator(`#${id}`).textContent()) ?? '').trim();
}
