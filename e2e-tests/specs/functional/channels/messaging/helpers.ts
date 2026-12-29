// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import type {Locator, Page} from '@playwright/test';

import {expect} from '@mattermost/playwright-lib';
import type {PlaywrightExtended} from '@mattermost/playwright-lib';

/**
 * Returns the post time element's datetime, or its text when it renders no <time>.
 */
export async function stamp(page: Page, id: string) {
    const time = page.locator(`#${id} time`);
    if ((await time.count()) > 0) {
        return (await time.first().getAttribute('datetime')) ?? '';
    }
    return ((await page.locator(`#${id}`).textContent()) ?? '').trim();
}

/**
 * Rounds a bounding box height, failing when the element has no box.
 */
export function roundedHeight(box: {height: number} | null) {
    expect(box).not.toBeNull();
    return Math.round(box!.height);
}

/**
 * Presses Shift+Enter in the textbox until its height stops growing and returns that maximum height.
 */
export async function growUntilMax(input: Locator) {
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

/**
 * Scrolls the post list up until the target is visible.
 */
export async function reveal(page: Page, target: Locator) {
    await page.locator('#post-list').hover();
    for (let i = 0; i < 12 && !(await target.isVisible()); i++) {
        await page.mouse.wheel(0, -600);
    }
    await expect(target).toBeVisible();
}

/**
 * Creates a uniquely named public channel the user belongs to and opens it.
 */
export async function openFreshChannel(pw: PlaywrightExtended, name: string) {
    const {adminClient, team, user} = await pw.initSetup();
    const channel = await adminClient.createPublicChannel(team.id, `${name} ${pw.random.id()}`);
    await adminClient.addToChannel(user.id, channel.id);
    const {channelsPage} = await pw.testBrowser.login(user);
    await channelsPage.goto(team.name, channel.name);
    await channelsPage.toBeVisible();
    return {adminClient, channelsPage, channel};
}
