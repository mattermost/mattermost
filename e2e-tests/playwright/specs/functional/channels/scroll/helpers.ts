// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import type {Locator, Page} from '@playwright/test';

import {expect} from '@mattermost/playwright-lib';

export function scrollContainer(page: Page, channelId: string) {
    return page.locator(`#postListContent[data-channel-id="${channelId}"] #postListScrollContainer`);
}

export function exactMessage(root: Locator, text: string) {
    return root.locator('.post-message__text').getByText(text, {exact: true});
}

/**
 * A post the virtual list has unmounted is off screen. A mounted post is off screen when it
 * does not intersect the post list.
 */
export async function expectNotInView(locator: Locator) {
    if ((await locator.count()) === 0) {
        return;
    }
    await expect(locator.first()).not.toBeInViewport();
}

export function watchWebsocket(page: Page) {
    const frames: string[] = [];
    page.on('websocket', (socket) => {
        socket.on('framereceived', (frame) => {
            frames.push(typeof frame.payload === 'string' ? frame.payload : frame.payload.toString('utf8'));
        });
    });
    return frames;
}

export async function waitForWebsocketFrame(frames: string[], parts: string[]) {
    await expect.poll(() => frames.some((frame) => parts.every((part) => frame.includes(part)))).toBe(true);
}

export async function settleScroll(page: Page, channelId: string) {
    const container = scrollContainer(page, channelId);
    let previous = -1;
    await expect
        .poll(async () => {
            const current = await container.evaluate((element) => element.scrollTop);
            const stable = current === previous;
            previous = current;
            return stable;
        })
        .toBe(true);
}

/** Scroll to a fraction of the post list height. 0 is the top and 1 is the bottom. */
export async function scrollPostList(page: Page, channelId: string, ratio: number) {
    const container = scrollContainer(page, channelId);
    await expect(container).toBeVisible();
    await container.evaluate((element, scrollRatio) => {
        element.scrollTop = element.scrollHeight * scrollRatio;
    }, ratio);
    await settleScroll(page, channelId);
}

export async function scrollUntilTextOffscreen(
    page: Page,
    channelId: string,
    text: string,
    direction: 'above' | 'below',
) {
    const container = scrollContainer(page, channelId);
    await expect(container).toBeVisible();
    const target = page.locator('.post-message__text').filter({hasText: text}).last();

    for (let attempt = 0; attempt < 12; attempt++) {
        const onScreen = await target.count().then(async (count) => {
            if (count === 0) {
                return false;
            }
            return target.evaluate((element) => {
                const scroller = element.closest('#postListScrollContainer');
                if (!scroller) {
                    return false;
                }
                const bounds = scroller.getBoundingClientRect();
                const post = element.closest('[data-testid="postView"]') ?? element;
                const rect = post.getBoundingClientRect();
                return rect.bottom > bounds.top + 2 && rect.top < bounds.bottom - 2;
            });
        });
        if (!onScreen) {
            await settleScroll(page, channelId);
            return;
        }

        await container.evaluate((element, dir) => {
            const delta = Math.max(240, element.clientHeight * 0.7);
            element.scrollTop += dir === 'above' ? delta : -delta;
        }, direction);
    }

    throw new Error(`Post "${text}" stayed on screen`);
}

export async function visibleMessageEnds(page: Page, channelId: string) {
    const texts = await scrollContainer(page, channelId).evaluate((root) => {
        const bounds = root.getBoundingClientRect();
        return Array.from(root.querySelectorAll('.post-message__text'))
            .filter((element) => {
                const rect = element.getBoundingClientRect();
                return rect.height > 0 && rect.bottom > bounds.top + 1 && rect.top < bounds.bottom - 1;
            })
            .map((element) => ({
                text: (element.textContent || '').replace(/\s+/g, ' ').trim(),
                top: element.getBoundingClientRect().top - bounds.top,
            }))
            .filter((item) => item.text.length > 0);
    });

    return {
        first: texts[0]?.text ?? '',
        last: texts[texts.length - 1]?.text ?? '',
        firstTop: texts[0]?.top ?? 0,
        lastTop: texts[texts.length - 1]?.top ?? 0,
    };
}

/** Visible posts should stay put after an off-screen post changes, including once the websocket lands. */
export async function expectVisibleEndsStay(
    page: Page,
    channelId: string,
    before: {first: string; last: string; firstTop?: number; lastTop?: number},
) {
    const started = Date.now();
    await expect
        .poll(
            async () => {
                const ends = await visibleMessageEnds(page, channelId);
                const sameText = ends.first === before.first && ends.last === before.last;
                const firstTop = before.firstTop;
                const lastTop = before.lastTop;
                const samePlace =
                    firstTop === undefined ||
                    lastTop === undefined ||
                    (Math.abs(ends.firstTop - firstTop) <= 2 && Math.abs(ends.lastTop - lastTop) <= 2);
                return sameText && samePlace && Date.now() - started >= 1000;
            },
            {timeout: 5000},
        )
        .toBe(true);
}
