// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import type {Locator, Page} from '@playwright/test';

import {expect, test} from '@mattermost/playwright-lib';

/**
 * @objective Verify the main composer still grows to a maximum while a reply thread is open, without hiding the post in view.
 */
test('MM-T208 Input box on main thread can expand with RHS open', {tag: '@messaging'}, async ({pw}) => {
    test.setTimeout(120000);
    const {adminClient, user, team} = await pw.initSetup();
    const channel = await adminClient.createPublicChannel(team.id, `Expand RHS ${pw.random.id()}`);
    await adminClient.addToChannel(user.id, channel.id);
    for (let i = 0; i < 30; i++) {
        await adminClient.createPost({channel_id: channel.id, message: `marker ${i}`});
    }

    // # Open the channel and a reply thread
    const {channelsPage, page} = await pw.testBrowser.login(user);
    await channelsPage.goto(team.name, 'off-topic');
    await channelsPage.toBeVisible();
    await channelsPage.sidebarLeft.goToItem(channel.name);
    await channelsPage.toBeVisible();
    await (await channelsPage.getLastPost()).reply();

    // * The right-hand side is open
    await channelsPage.sidebarRight.toBeVisible();
    await expect(channelsPage.sidebarRight.closeButton).toBeVisible();

    const input = channelsPage.centerView.postCreate.input;
    await input.fill('');
    const latest = channelsPage.centerView.container.getByText('marker 29', {exact: true});
    await latest.scrollIntoViewIfNeeded();

    // # Grow the main composer until it stops
    const maxHeight = await growUntilMax(input);
    await input.press('Shift+Enter');
    expect(roundedHeight(await input.boundingBox())).toBe(maxHeight);

    // * The latest post stays visible
    await expect(latest).toBeVisible();

    // # Clear the composer, scroll to an older post, and grow it again
    await input.fill('');
    const oldest = channelsPage.centerView.container.getByText('marker 0', {exact: true});
    await reveal(page, oldest);
    await growUntilMax(input);

    // * The older post stays visible
    await expect(oldest).toBeVisible();
});

async function growUntilMax(input: Locator) {
    let previous = roundedHeight(await input.boundingBox());
    let grew = false;
    for (let i = 0; i < 40; i++) {
        await input.press('Shift+Enter');
        const height = roundedHeight(await input.boundingBox());
        expect(height).toBeGreaterThanOrEqual(previous);
        if (grew && height <= previous) {
            return previous;
        }
        grew = true;
        previous = height;
    }
    throw new Error('textbox height did not stop growing');
}

function roundedHeight(box: {height: number} | null) {
    expect(box).not.toBeNull();
    return Math.round(box!.height);
}

async function reveal(page: Page, target: Locator) {
    await page.locator('#post-list').hover();
    for (let i = 0; i < 12 && !(await target.isVisible()); i++) {
        await page.mouse.wheel(0, -600);
    }
    await expect(target).toBeVisible();
}
