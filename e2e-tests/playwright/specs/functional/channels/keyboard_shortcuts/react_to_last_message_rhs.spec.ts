// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import {expect, test} from '@mattermost/playwright-lib';

const reactKey = 'Control+Shift+\\';

/**
 * @objective Verify Ctrl+Shift+\ reacts to the root post when the reply box is focused and the thread has no replies yet.
 */
test('MM-T4058_1 reacts to the root post when the reply box is focused', {tag: '@keyboard_shortcuts'}, async ({pw}) => {
    const {user, team} = await pw.initSetup();

    // # Open a thread with no replies and press the react shortcut from the reply box
    const {channelsPage, page} = await pw.testBrowser.login(user);
    await channelsPage.goto(team.name, 'off-topic');
    await channelsPage.toBeVisible();
    await channelsPage.postMessage('tiny root');
    const root = await channelsPage.getLastPost();
    await root.reply();
    await channelsPage.sidebarRight.toBeVisible();
    await channelsPage.sidebarRight.postCreate.input.focus();
    await page.keyboard.press(reactKey);
    await channelsPage.reactionEmojiPicker.toBeVisible();
    await channelsPage.reactionEmojiPicker.clickEmoji('smile');

    // * Verify the root post has the reaction
    const reacted = await channelsPage.getLastPost();
    await reacted.toHaveReaction('smile', 1);
    await channelsPage.sidebarRight.close();
});

/**
 * @objective Verify Ctrl+Shift+\ reacts to the latest reply when the reply box is focused.
 */
test(
    'MM-T4058_2 reacts to the latest reply when the reply box is focused',
    {tag: '@keyboard_shortcuts'},
    async ({pw}) => {
        const {user, team} = await pw.initSetup();

        // # Leave two replies and press the react shortcut from the reply box
        const {channelsPage, page} = await pw.testBrowser.login(user);
        await channelsPage.goto(team.name, 'off-topic');
        await channelsPage.toBeVisible();
        await channelsPage.postMessage('tiny root');
        const root = await channelsPage.getLastPost();
        await root.reply();
        await channelsPage.sidebarRight.postMessage('small reply');
        await channelsPage.sidebarRight.postMessage('tiny reply');
        await channelsPage.sidebarRight.postCreate.input.focus();
        await page.keyboard.press(reactKey);
        await channelsPage.reactionEmojiPicker.clickEmoji('smile');

        // * Verify the latest reply has the reaction
        const reply = await channelsPage.sidebarRight.getLastPost();
        await reply.toHaveReaction('smile', 1);
        await channelsPage.sidebarRight.close();
    },
);

/**
 * @objective Verify Ctrl+Shift+\ reacts to the latest reply when the thread sidebar is fully expanded.
 */
test('MM-T4058_3 reacts to the latest reply in an expanded thread', {tag: '@keyboard_shortcuts'}, async ({pw}) => {
    const {user, team} = await pw.initSetup();

    // # Open a thread, expand it, and press the react shortcut from the reply box
    const {channelsPage, page} = await pw.testBrowser.login(user);
    await channelsPage.goto(team.name, 'off-topic');
    await channelsPage.toBeVisible();
    await channelsPage.postMessage('tiny root');
    const root = await channelsPage.getLastPost();
    await root.reply();
    await channelsPage.sidebarRight.toBeVisible();
    await channelsPage.sidebarRight.expand();
    await expect(channelsPage.sidebarRight.container).toHaveClass(/sidebar--right--expanded/);
    await channelsPage.sidebarRight.postCreate.input.focus();
    await page.keyboard.press(reactKey);
    await channelsPage.reactionEmojiPicker.clickEmoji('smile');

    // * Verify the root post, which is the last post in the expanded thread, has the reaction
    const reacted = await channelsPage.sidebarRight.getLastPost();
    await reacted.toHaveReaction('smile', 1);
});
