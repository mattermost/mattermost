// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import type {Page} from '@playwright/test';

import {expect, test} from '@mattermost/playwright-lib';

/**
 * @objective Verify the floating timestamp in a phone-sized channel shows Today, Yesterday, the weekday, and a full date while scrolling older messages.
 */
test('MM-T127 Floating timestamp in mobile view', {tag: '@messaging'}, async ({pw}) => {
    const now = new Date();
    const yearAgo = new Date(now);
    yearAgo.setFullYear(now.getFullYear() - 1);
    yearAgo.setHours(12, 0, 0, 0);
    const twoDaysAgo = new Date(now);
    twoDaysAgo.setDate(now.getDate() - 2);
    twoDaysAgo.setHours(12, 0, 0, 0);
    const yesterday = new Date(now);
    yesterday.setDate(now.getDate() - 1);
    yesterday.setHours(12, 0, 0, 0);
    const today = new Date(now);
    today.setHours(12, 0, 0, 0);

    const {adminClient, adminUser, team, user} = await pw.initSetup();
    const channel = await adminClient.createPublicChannel(team.id, 'Floating Time');
    await adminClient.addToChannel(user.id, channel.id);
    await adminClient.addToChannel(adminUser.id, channel.id);

    // # Post several tall messages from a year ago, two days ago, yesterday, and today
    const groups = [
        {createAt: yearAgo.getTime(), label: 'last year'},
        {createAt: twoDaysAgo.getTime(), label: 'two days'},
        {createAt: yesterday.getTime(), label: 'yesterday'},
        {createAt: today.getTime(), label: 'today'},
    ];
    for (const group of groups) {
        for (let i = 0; i < 5; i++) {
            await adminClient.createPost({
                channel_id: channel.id,
                message: `Hello \n from \n other \n day \n - ${group.label} ${i}`,
                create_at: group.createAt,
            });
        }
    }

    const {channelsPage, page} = await pw.testBrowser.login(user);
    await page.setViewportSize({width: 375, height: 667});
    await channelsPage.goto(team.name, channel.name);
    await channelsPage.toBeVisible();

    const stamp = page.getByTestId('floatingTimestamp');
    const yearLabel = yearAgo.toLocaleDateString('en-US', {month: 'long', day: '2-digit', year: 'numeric'});
    const weekday = twoDaysAgo.toLocaleDateString('en-US', {weekday: 'long'});

    // * Verify scrolling to each group shows that group's date
    await reveal(page, 'today 4');
    await expect(stamp).toHaveText('Today');
    await reveal(page, 'yesterday 4');
    await expect(stamp).toHaveText('Yesterday');
    await reveal(page, 'two days 4');
    await expect(stamp).toHaveText(weekday);
    await reveal(page, 'last year 0');
    await expect(stamp).toHaveText(yearLabel);
});

async function reveal(page: Page, text: string) {
    const scroller = page.locator('#postListScrollContainer');
    for (let i = 0; i < 40; i++) {
        const aligned = await scroller.evaluate((element, needle) => {
            const posts = [...element.querySelectorAll('[data-testid="postView"]')];
            const match = posts.find((post) => (post.textContent || '').includes(needle));
            if (!match) {
                return false;
            }
            const delta = match.getBoundingClientRect().top - element.getBoundingClientRect().top;
            element.scrollTop += delta;
            return true;
        }, text);
        if (aligned) {
            return;
        }
        await scroller.evaluate((element) => {
            element.scrollTop = Math.max(0, element.scrollTop - 400);
        });
    }
    throw new Error(`Could not scroll ${text} to the top of the channel`);
}
