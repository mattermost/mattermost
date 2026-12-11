// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import type {Locator} from '@playwright/test';

import {expect, test} from '@mattermost/playwright-lib';

const lines = [
    'Lorem ipsum dolor sit amet,',
    'consectetur adipiscing elit.',
    'Nulla ac consectetur quam.',
    'Phasellus libero lorem,',
    'facilisis in purus sed, auctor.',
];

/**
 * @objective Verify a long main-composer draft grows the textbox, survives a channel switch, and is restored on return.
 */
test('MM-T211 Leave a long draft in the main input box', {tag: '@messaging'}, async ({pw}) => {
    test.setTimeout(120000);
    const {adminClient, user, team} = await pw.initSetup();
    const other = await adminClient.createPublicChannel(team.id, `Draft ${pw.random.id()}`);
    await adminClient.addToChannel(user.id, other.id);
    const draft = lines.join('\n');

    // # Open Off-Topic at a width where each line is its own line
    const {channelsPage, page} = await pw.testBrowser.login(user);
    await page.setViewportSize({width: 1000, height: 660});
    await channelsPage.goto(team.name, 'off-topic');
    await channelsPage.toBeVisible();
    await channelsPage.postMessage('hello');
    const input = channelsPage.centerView.postCreate.input;
    const initialHeight = roundedHeight(await input.boundingBox());

    // # Write the long draft and let it save
    const grownHeight = await writeLines(input);
    expect(grownHeight).toBeGreaterThan(initialHeight);
    await pw.wait(pw.duration.one_sec);

    // # Open another channel from the sidebar
    await channelsPage.sidebarLeft.goToItem(other.name);

    // * That channel's composer is empty and back to the short height
    await expect(input).toHaveValue('');
    expect(roundedHeight(await input.boundingBox())).toBeLessThanOrEqual(initialHeight + 2);

    // # Return to Off-Topic
    await channelsPage.sidebarLeft.goToItem('off-topic');

    // * The draft and its taller composer are restored
    await expect(input).toHaveValue(draft);
    expect(roundedHeight(await input.boundingBox())).toBeGreaterThan(initialHeight);

    // # Clear it, post, write the draft again, and open the other channel by URL
    await input.fill('');
    await channelsPage.postMessage('World!');
    await writeLines(input);
    await pw.wait(pw.duration.one_sec);
    await channelsPage.goto(team.name, other.name);
    await channelsPage.toBeVisible();

    // * The other channel is empty
    await expect(input).toHaveValue('');

    // # Return to Off-Topic from the sidebar
    await channelsPage.sidebarLeft.goToItem('off-topic');

    // * The draft is still there
    await expect(input).toHaveValue(draft);
});

async function writeLines(input: Locator) {
    await input.fill('');
    let previous = roundedHeight(await input.boundingBox());
    for (let i = 0; i < lines.length; i++) {
        await input.pressSequentially(lines[i]);
        if (i < lines.length - 1) {
            await input.press('Shift+Enter');
            const height = roundedHeight(await input.boundingBox());
            expect(height).toBeGreaterThan(previous);
            previous = height;
        }
    }
    return previous;
}

function roundedHeight(box: {height: number} | null) {
    expect(box).not.toBeNull();
    return Math.round(box!.height);
}
