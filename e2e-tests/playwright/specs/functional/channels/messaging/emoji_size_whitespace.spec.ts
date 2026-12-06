// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import {expect, test} from '@mattermost/playwright-lib';
import type {ChannelsPost} from '@mattermost/playwright-lib';

const JUMBO = 30;
const INLINE = 24;

/**
 * @objective Verify a leading newline or leading spaces do not stop an emoji-only message from rendering jumbo.
 */
test('MM-T164 Whitespace does not change emoji size', {tag: '@messaging'}, async ({pw}) => {
    const {user, team} = await pw.initSetup();
    const {channelsPage} = await pw.testBrowser.login(user);
    await channelsPage.goto(team.name, 'off-topic');
    await channelsPage.toBeVisible();
    const input = channelsPage.centerView.postCreate.input;

    // # Post emoji on the line after a leading newline
    await input.click();
    await input.press('Shift+Enter');
    await input.pressSequentially(':book: :key: :gem:');
    await input.press('Enter');

    // * Verify the message text has no newline character and the emoji are jumbo
    let post = await channelsPage.getLastPost();
    const text = await post.container
        .locator('.post-message__text')
        .evaluate((element: HTMLElement) => element.textContent ?? '');
    expect(text).not.toContain('\n');
    await expectJumbo(post);

    // # Post the same emoji after three spaces
    await channelsPage.postMessage('   :book: :key: :gem:');
    post = await channelsPage.getLastPost();

    // * Verify the spaces are kept and the emoji are still jumbo
    const html = await post.container.locator('span.all-emoji p').innerHTML();
    expect(html.startsWith('   ')).toBe(true);
    await expectJumbo(post);
});

/**
 * @objective Verify emoji posted together with text stay at the inline size.
 */
test('MM-T163 Emoji with text are not jumbo', {tag: '@messaging'}, async ({pw}) => {
    const {user, team} = await pw.initSetup();

    // # Post text and emoji together
    const {channelsPage} = await pw.testBrowser.login(user);
    await channelsPage.goto(team.name, 'off-topic');
    await channelsPage.toBeVisible();
    await channelsPage.postMessage('This is a message from the future :book: :key: :gem:');

    // * Verify the emoji stay at the inline size
    const post = await channelsPage.getLastPost();
    await post.toContainText('This is a message from the future');
    await expectInline(post);
});

/**
 * @objective Verify several emoji with no text, including a unicode emoji, render jumbo.
 */
test('MM-T160 Several emoji with no text render jumbo', {tag: '@messaging'}, async ({pw}) => {
    const {user, team} = await pw.initSetup();

    // # Post emoji shortcodes and a unicode emoji with no other text
    const {channelsPage} = await pw.testBrowser.login(user);
    await channelsPage.goto(team.name, 'off-topic');
    await channelsPage.toBeVisible();
    await channelsPage.postMessage(':smiley::thumbsup:🤟');

    // * Verify every emoji is jumbo
    const post = await channelsPage.getLastPost();
    await expect(post.emoticon).toHaveCount(3);
    await expectJumbo(post);
});

async function heights(post: ChannelsPost) {
    return post.emoticon.evaluateAll((elements) => {
        return elements.map((element) => element.getBoundingClientRect().height);
    });
}

async function expectJumbo(post: ChannelsPost) {
    const sizes = await heights(post);
    expect(sizes.length).toBeGreaterThan(0);
    for (const size of sizes) {
        expect(size).toBeGreaterThanOrEqual(JUMBO);
    }
}

async function expectInline(post: ChannelsPost) {
    const sizes = await heights(post);
    expect(sizes.length).toBeGreaterThan(0);
    for (const size of sizes) {
        expect(size).toBeLessThanOrEqual(INLINE);
    }
}
