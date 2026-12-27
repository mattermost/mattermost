// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import {expect, test} from '@mattermost/playwright-lib';

/**
 * @objective Verify text in a numbered list, including a nested bullet, uses the same font size as the paragraphs around it.
 */
test('MM-T87 Text in bullet points is the same size as text above and below it', {tag: '@messaging'}, async ({pw}) => {
    const {user, team} = await pw.initSetup();
    const message = [
        'This is a normal sentence.',
        '',
        '1. this is point 1',
        ' - this is a bullet under 1',
        '',
        'This is more normal text.',
    ].join('\n');

    // # Post a paragraph, a numbered item with a nested bullet, and another paragraph
    const {channelsPage} = await pw.testBrowser.login(user);
    await channelsPage.goto(team.name, 'off-topic');
    await channelsPage.toBeVisible();
    await channelsPage.postMessage(message);

    const text = (await channelsPage.getLastPost()).container.locator('.post-message__text');
    const firstParagraph = text.locator('p').first();
    const lastParagraph = text.locator('p').last();
    const item = text.locator('ol li').first();
    const nested = text.locator('ol li ul li');

    // * The list text matches the surrounding paragraphs in size
    await expect(firstParagraph).toHaveText('This is a normal sentence.');
    await expect(nested).toHaveText('this is a bullet under 1');
    await expect(lastParagraph).toHaveText('This is more normal text.');
    const fontSize = (element: HTMLElement) => getComputedStyle(element).fontSize;
    const paragraphSize = await firstParagraph.evaluate(fontSize);
    const itemSize = await item.evaluate(fontSize);
    const nestedSize = await nested.evaluate(fontSize);
    const lastSize = await lastParagraph.evaluate(fontSize);
    expect(itemSize).toBe(paragraphSize);
    expect(nestedSize).toBe(paragraphSize);
    expect(lastSize).toBe(paragraphSize);
});

/**
 * @objective Verify a numbered list that starts above 1 keeps that start number instead of restarting at 1.
 */
test('MM-T1321 WebApp: Truncated Numbered List on Chat History Panel', {tag: '@messaging'}, async ({pw}) => {
    const {user, team} = await pw.initSetup();
    const {channelsPage} = await pw.testBrowser.login(user);
    await channelsPage.goto(team.name, 'off-topic');
    await channelsPage.toBeVisible();

    for (const start of [9, 9999, 999999]) {
        // # Post a numbered list that starts at this number
        await channelsPage.postMessage(`${start}. firstBullet\n${start + 1}. secondBullet\n${start + 2}. thirdBullet`);
        const post = await channelsPage.getLastPost();
        const list = post.container.locator('ol.markdown__list');

        // * Each item is in the ordered list, which starts at the typed number
        await expect(post.container.getByText('firstBullet')).toBeVisible();
        await expect(post.container.getByText('secondBullet')).toBeVisible();
        await expect(post.container.getByText('thirdBullet')).toBeVisible();
        await expect(list).toBeVisible();
        await expect(list).toHaveCSS('counter-reset', `list ${start - 1}`);
    }
});
