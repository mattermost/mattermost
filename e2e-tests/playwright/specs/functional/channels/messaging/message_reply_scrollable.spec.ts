// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import type {Page} from '@playwright/test';

import {expect, test} from '@mattermost/playwright-lib';
import type {PlaywrightExtended} from '@mattermost/playwright-lib';

const replyCount = 25;

/**
 * @objective Verify opening a thread scrolls the reply list to the latest reply.
 */
test('MM-T4083_1 correctly scrolls to the bottom when a thread is opened', {tag: '@messaging'}, async ({pw}) => {
    const {channelsPage, page, rootId, newest} = await openLongThread(pw);

    // # Scroll the thread away from the latest reply and close it
    await scrollThreadAwayFrom(page, newest);
    await expect.poll(() => replyIntersectsScroller(page, newest)).toBe(false);
    await channelsPage.sidebarRight.close();

    // # Open the thread again
    await (await channelsPage.centerView.getPostById(rootId)).reply();
    await channelsPage.sidebarRight.toBeVisible();

    // * Verify the thread opens scrolled to the latest reply
    await expect(channelsPage.sidebarRight.postCreate.sendMessageButton).toBeVisible();
    await expect.poll(() => replyIntersectsScroller(page, newest)).toBe(true);
});

/**
 * @objective Verify typing in the reply box scrolls a thread that was scrolled upward back to the latest reply.
 */
test(
    'MM-T4083_2 correctly scrolls to the bottom when the user types in the comment box',
    {tag: '@messaging'},
    async ({pw}) => {
        const {channelsPage, page, newest} = await openLongThread(pw);

        // # Scroll the thread away from the latest reply
        await scrollThreadAwayFrom(page, newest);
        await expect.poll(() => replyIntersectsScroller(page, newest)).toBe(false);

        // # Type into the reply box
        await channelsPage.sidebarRight.postCreate.input.pressSequentially('foo');

        // * Verify the thread scrolled back to the latest reply
        await expect(channelsPage.sidebarRight.postCreate.sendMessageButton).toBeVisible();
        await expect.poll(() => replyIntersectsScroller(page, newest)).toBe(true);
    },
);

async function openLongThread(pw: PlaywrightExtended) {
    const {adminClient, userClient, user, team} = await pw.initSetup();
    const offTopic = await adminClient.getChannelByName(team.id, 'off-topic');
    const root = await userClient.createPost({channel_id: offTopic.id, message: `Hello ${pw.random.id()}`});
    let newest = '';
    for (let i = 1; i <= replyCount; i++) {
        newest = `scroll-post ${i} ${root.id}`;
        await userClient.createPost({channel_id: offTopic.id, message: newest, root_id: root.id});
    }

    // # Open the thread that already contains the replies
    const {channelsPage, page} = await pw.testBrowser.login(user);
    await channelsPage.goto(team.name, offTopic.name);
    await channelsPage.toBeVisible();
    await (await channelsPage.centerView.getPostById(root.id)).reply();
    await channelsPage.sidebarRight.toBeVisible();
    await expect.poll(() => replyIntersectsScroller(page, newest)).toBe(true);
    return {channelsPage, page, rootId: root.id, newest};
}

async function replyIntersectsScroller(page: Page, text: string) {
    return page.evaluate((needle) => {
        const scroller = document.getElementById('threadViewerScrollContainer');
        if (!scroller) {
            return false;
        }
        const posts = Array.from(scroller.querySelectorAll('[data-testid="rhsPostView"]'));
        const post = posts.reverse().find((node) => node.textContent?.includes(needle));
        if (!post) {
            return false;
        }
        const postRect = post.getBoundingClientRect();
        const box = scroller.getBoundingClientRect();
        return postRect.bottom > box.top + 1 && postRect.top < box.bottom - 1;
    }, text);
}

async function scrollThreadAwayFrom(page: Page, text: string) {
    const scroller = page.locator('#threadViewerScrollContainer');
    await scroller.evaluate((el) => {
        el.scrollTop = 0;
    });
    if (await replyIntersectsScroller(page, text)) {
        await scroller.evaluate((el) => {
            el.scrollTop = el.scrollHeight;
        });
    }
}
