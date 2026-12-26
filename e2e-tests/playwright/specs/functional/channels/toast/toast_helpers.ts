// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import type {Locator, Page} from '@playwright/test';
import type {Post} from '@mattermost/types/posts';
import type {GlobalState} from '@mattermost/types/store';

import {expect} from '@mattermost/playwright-lib';
import type {ChannelsPage, PlaywrightClient4, PlaywrightExtended} from '@mattermost/playwright-lib';

export function postList(page: Page) {
    return page.locator('#postListScrollContainer');
}

/** Wide enough that the post list is past the toast's 768px jump-label breakpoint. */
export async function useWideViewport(page: Page) {
    await page.setViewportSize({width: 1600, height: 900});
}

export async function scrollPostListToBottom(page: Page) {
    const list = postList(page);
    await expect(list).toBeVisible();
    await list.evaluate((element) => {
        element.scrollTop = element.scrollHeight;
    });
    await expect
        .poll(async () => list.evaluate((element) => element.scrollHeight - element.clientHeight - element.scrollTop))
        .toBeLessThanOrEqual(100);
}

// The webapp stamps when the list left the bottom only once it handles the scroll, and treats posts created before that
// stamp as read. It has handled the scroll by the second animation frame, so these helpers return after that frame.
export async function scrollPostListAwayFromBottom(page: Page) {
    const list = postList(page);
    await expect(list).toBeVisible();
    await list.evaluate(async (element) => {
        element.scrollTop = 0;
        await new Promise((resolve) => requestAnimationFrame(() => requestAnimationFrame(resolve)));
    });
    await expect
        .poll(async () => list.evaluate((element) => element.scrollHeight - element.clientHeight - element.scrollTop))
        .toBeGreaterThan(100);
}

/** Leave the bottom, but keep the latest posts rendered. */
export async function scrollPostListSlightlyUp(page: Page) {
    const list = postList(page);
    await expect(list).toBeVisible();
    await list.evaluate(async (element) => {
        const max = element.scrollHeight - element.clientHeight;
        element.scrollTop = Math.max(0, max - 350);
        await new Promise((resolve) => requestAnimationFrame(() => requestAnimationFrame(resolve)));
    });
    await expect
        .poll(async () => list.evaluate((element) => element.scrollHeight - element.clientHeight - element.scrollTop))
        .toBeGreaterThan(100);
}

export async function scrollUntilNotificationSeparator(page: Page) {
    const list = postList(page);
    const separator = page.locator('.NotificationSeparator');
    await expect(list).toBeVisible();
    for (let attempt = 0; attempt < 10; attempt++) {
        if (await separator.count()) {
            await separator.scrollIntoViewIfNeeded();
            await expect(separator).toBeVisible();
            return;
        }
        await list.evaluate((element) => {
            element.scrollTop = Math.max(0, element.scrollTop - element.clientHeight);
        });
    }
    await separator.scrollIntoViewIfNeeded();
    await expect(separator).toBeVisible();
}

export async function scrollUntilChannelIntro(page: Page) {
    const list = postList(page);
    const intro = page.locator('#channelIntro');
    await expect(list).toBeVisible();
    for (let attempt = 0; attempt < 6; attempt++) {
        await list.evaluate((element) => {
            element.scrollTop = 0;
        });
        if (await intro.isVisible()) {
            break;
        }
    }
    await expect(intro).toBeVisible();
}

export async function markPostUnread(channelsPage: ChannelsPage, postId: string) {
    const post = await channelsPage.centerView.getPostById(postId);
    await post.container.scrollIntoViewIfNeeded();
    await expect(post.container).toBeVisible();
    await post.hover();
    await post.container.click({modifiers: ['Alt']});
}

export async function waitForUnreadPosts(
    client: PlaywrightClient4,
    channelId: string,
    userId: string,
    minimum: number,
) {
    await expect
        .poll(async () => {
            const [channel, member] = await Promise.all([
                client.getChannel(channelId),
                client.getChannelMember(channelId, userId),
            ]);
            return channel.total_msg_count - member.msg_count;
        })
        .toBeGreaterThanOrEqual(minimum);
}

/**
 * After the first five posts of a burst, the webapp batches `posted` websocket events until 100ms after the last one,
 * so the webapp stores them after the API calls return. Opening the channel before then renders the list without them.
 */
export async function waitForPostsInClient(page: Page, posts: Post[]) {
    const postIds = posts.map((post) => post.id);
    await expect
        .poll(() =>
            page.evaluate((ids) => {
                const received = (window as unknown as {store: {getState(): GlobalState}}).store.getState().entities
                    .posts.posts;
                return ids.filter((id) => !received[id]).length;
            }, postIds),
        )
        .toBe(0);
}

export async function seedPosts(
    client: PlaywrightClient4,
    channelId: string,
    count: number,
    prefix: string,
    extra = '',
) {
    const posts = [];
    for (let i = 0; i < count; i++) {
        const message = extra
            ? `${prefix}-${String(i).padStart(2, '0')}\n${extra}`
            : `${prefix}-${String(i).padStart(2, '0')}`;
        posts.push(await client.createPost({channel_id: channelId, message}));
    }
    return posts;
}

export async function toastCount(container: Locator) {
    const text = await container.innerText();
    const match = text.match(/(\d+)\s+new\s+message/);
    if (!match) {
        throw new Error(`Toast did not include a new-message count: ${text}`);
    }
    return Number(match[1]);
}

export async function setupToastChannel(pw: PlaywrightExtended, namePrefix = 'toast') {
    const {user, team, adminClient, userClient} = await pw.initSetup();
    const token = pw.random.id();
    const channel = await adminClient.createChannel(
        pw.random.channel({
            teamId: team.id,
            name: `${namePrefix}-${token}`,
            displayName: `${namePrefix} ${token}`,
            type: 'O',
        }),
    );
    await adminClient.addToChannel(user.id, channel.id);

    const other = await pw.createNewUserProfile(adminClient, {prefix: namePrefix});
    await adminClient.addToTeam(team.id, other.id);
    await adminClient.addToChannel(other.id, channel.id);
    const {client: otherClient} = await pw.makeClient(other);

    return {user, team, adminClient, userClient, channel, other, otherClient, token};
}

export async function expectSeparatorAbove(page: Page, message: string) {
    const separator = page.locator('.NotificationSeparator');
    const post = page.getByTestId('postView').filter({hasText: message}).last();
    await post.scrollIntoViewIfNeeded();
    await expect(separator).toBeVisible();
    await expect(post).toBeVisible();
    const separatorBox = await separator.boundingBox();
    const postBox = await post.boundingBox();
    if (!separatorBox || !postBox) {
        throw new Error(`Missing bounds for the new-messages line or "${message}"`);
    }
    expect(separatorBox.y).toBeLessThan(postBox.y);
}

export async function expectSeparatorBetween(page: Page, earlier: string, later: string) {
    const separator = page.locator('.NotificationSeparator');
    const earlierPost = page.getByTestId('postView').filter({hasText: earlier}).last();
    const laterPost = page.getByTestId('postView').filter({hasText: later}).last();
    await separator.scrollIntoViewIfNeeded();
    await expect(separator).toBeVisible();
    await expect(earlierPost).toBeVisible();
    await expect(laterPost).toBeVisible();
    const separatorBox = await separator.boundingBox();
    const earlierBox = await earlierPost.boundingBox();
    const laterBox = await laterPost.boundingBox();
    if (!separatorBox || !earlierBox || !laterBox) {
        throw new Error('Missing bounds for the new-messages line');
    }
    expect(earlierBox.y).toBeLessThan(separatorBox.y);
    expect(separatorBox.y).toBeLessThan(laterBox.y);
}
