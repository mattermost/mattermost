// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import {expect, test} from '@mattermost/playwright-lib';

const reactKey = 'Control+Shift+\\';

/**
 * @objective Verify Ctrl+Shift+\ opens the emoji picker for the last center post when the message box is focused, and the chosen emoji is added there.
 */
test(
    'MM-T1804_1 reacts to the last center post when the message box is focused',
    {tag: '@keyboard_shortcuts'},
    async ({pw}) => {
        const {user, team} = await pw.initSetup();

        // # Post a message and press the react shortcut from the center message box
        const {channelsPage, page} = await pw.testBrowser.login(user);
        await channelsPage.goto(team.name, 'off-topic');
        await channelsPage.toBeVisible();
        await channelsPage.postMessage('hello');
        await channelsPage.centerView.postCreate.input.focus();
        await page.keyboard.press(reactKey);

        // # Add a smile reaction
        await channelsPage.reactionEmojiPicker.toBeVisible();
        await channelsPage.reactionEmojiPicker.clickEmoji('smile');

        // * Verify the last post has the reaction
        const post = await channelsPage.getLastPost();
        await post.toHaveReaction('smile', 1);
    },
);

/**
 * @objective Verify Ctrl+Shift+\ reacts to the last center post when focus is not in the message box.
 */
test(
    'MM-T1804_2 reacts to the last center post when the message box is not focused',
    {tag: '@keyboard_shortcuts'},
    async ({pw}) => {
        const {user, team} = await pw.initSetup();

        // # Post a message, click the sidebar, and press the react shortcut
        const {channelsPage, page} = await pw.testBrowser.login(user);
        await channelsPage.goto(team.name, 'off-topic');
        await channelsPage.toBeVisible();
        await channelsPage.postMessage('hello');
        await channelsPage.sidebarLeft.container.getByText('Off-Topic').click();
        await page.keyboard.press(reactKey);

        // # Add a smile reaction
        await channelsPage.reactionEmojiPicker.toBeVisible();
        await channelsPage.reactionEmojiPicker.clickEmoji('smile');

        // * Verify the last post has the reaction
        const post = await channelsPage.getLastPost();
        await post.toHaveReaction('smile', 1);
    },
);

/**
 * @objective Verify Ctrl+Shift+\ can open the emoji picker again after it has been dismissed, and the reaction is still added.
 */
test(
    'MM-T1804_3 reopens the emoji picker when the react shortcut is pressed again',
    {tag: '@keyboard_shortcuts'},
    async ({pw}) => {
        const {user, team} = await pw.initSetup();
        const {channelsPage, page} = await pw.testBrowser.login(user);
        await channelsPage.goto(team.name, 'off-topic');
        await channelsPage.toBeVisible();
        await channelsPage.postMessage('hello');
        await channelsPage.centerView.postCreate.input.focus();

        // # Open and dismiss the picker several times
        for (let count = 0; count < 3; count++) {
            await page.keyboard.press(reactKey);
            await channelsPage.reactionEmojiPicker.toBeVisible();
            await channelsPage.centerView.header.container.click();
            await channelsPage.reactionEmojiPicker.notToBeVisible();
        }

        // # Open it once more and add a reaction
        await page.keyboard.press(reactKey);
        await channelsPage.reactionEmojiPicker.clickEmoji('smile');

        // * Verify the last post has the reaction
        const post = await channelsPage.getLastPost();
        await post.toHaveReaction('smile', 1);
    },
);

/**
 * @objective Verify a reaction started with Ctrl+Shift+\ stays on the post that was last when the picker opened.
 */
test(
    'MM-T1804_4 adds the reaction to the post that was last when the picker opened',
    {tag: '@keyboard_shortcuts'},
    async ({pw}) => {
        const {adminClient, user, team} = await pw.initSetup();
        const [other] = await adminClient.createUsers(team.id, 1, 'other');
        const offTopic = await adminClient.getChannelByName(team.id, 'off-topic');

        // # Open the picker for the current last post
        const {channelsPage, page} = await pw.testBrowser.login(user);
        await channelsPage.goto(team.name, 'off-topic');
        await channelsPage.toBeVisible();
        await channelsPage.postMessage('hello');
        const originalId = await channelsPage.centerView.getLastPostID();
        await page.keyboard.press(reactKey);
        await channelsPage.reactionEmojiPicker.toBeVisible();

        // # Have someone else post while the picker is open
        await adminClient.createPost({channel_id: offTopic.id, user_id: other.id, message: 'later message'});
        await channelsPage.centerView.waitUntilLastPostContains('later message');

        // # Add the reaction
        await channelsPage.reactionEmojiPicker.clickEmoji('smile');

        // * Verify the original post got the reaction and the newer post did not
        const original = await channelsPage.centerView.getPostById(originalId);
        await original.toHaveReaction('smile', 1);
        const latest = await channelsPage.getLastPost();
        await expect(latest.container.getByRole('button', {name: /smile/i})).toHaveCount(0);
    },
);

/**
 * @objective Verify Ctrl+Shift+\ reacts to the latest center post when a thread is open and neither textbox is focused.
 */
test(
    'MM-T4060_1 reacts to the latest center post when a thread is open and neither textbox is focused',
    {tag: '@keyboard_shortcuts'},
    async ({pw}) => {
        const {adminClient, user, team} = await pw.initSetup();
        const [other] = await adminClient.createUsers(team.id, 1, 'other');
        const offTopic = await adminClient.getChannelByName(team.id, 'off-topic');

        // # Open a thread and leave two replies
        const {channelsPage, page} = await pw.testBrowser.login(user);
        await channelsPage.goto(team.name, 'off-topic');
        await channelsPage.toBeVisible();
        await channelsPage.postMessage('hello');
        const root = await channelsPage.getLastPost();
        await root.reply();
        await channelsPage.sidebarRight.toBeVisible();
        await channelsPage.sidebarRight.postMessage('small reply');
        await channelsPage.sidebarRight.postMessage('tiny reply');
        const reply = await channelsPage.sidebarRight.getLastPost();
        const replyId = await reply.getId();

        // # Have someone else post in the channel, then click away from both textboxes
        await adminClient.createPost({channel_id: offTopic.id, user_id: other.id, message: 'center message'});
        await channelsPage.centerView.waitUntilLastPostContains('center message');
        await page.locator('#postListContent').click();
        await page.keyboard.press(reactKey);
        await channelsPage.reactionEmojiPicker.toBeVisible();
        await channelsPage.reactionEmojiPicker.clickEmoji('smile');

        // * Verify the new center post has the reaction and the reply does not
        const centerPost = await channelsPage.getLastPost();
        await centerPost.toHaveReaction('smile', 1);
        const rhsReply = await channelsPage.sidebarRight.getPostById(replyId);
        await expect(rhsReply.container.getByRole('button', {name: /smile/i})).toHaveCount(0);
        await channelsPage.sidebarRight.close();
    },
);

/**
 * @objective Verify Ctrl+Shift+\ reacts to the latest center post when the center message box is focused, even if a thread is open.
 */
test(
    'MM-T4060_2 reacts to the latest center post when the center message box is focused and a thread is open',
    {tag: '@keyboard_shortcuts'},
    async ({pw}) => {
        const {adminClient, user, team} = await pw.initSetup();
        const [other] = await adminClient.createUsers(team.id, 1, 'other');
        const offTopic = await adminClient.getChannelByName(team.id, 'off-topic');

        // # Open a thread and leave two replies
        const {channelsPage, page} = await pw.testBrowser.login(user);
        await channelsPage.goto(team.name, 'off-topic');
        await channelsPage.toBeVisible();
        await channelsPage.postMessage('hello');
        const root = await channelsPage.getLastPost();
        await root.reply();
        await channelsPage.sidebarRight.postMessage('small reply');
        await channelsPage.sidebarRight.postMessage('tiny reply');
        const reply = await channelsPage.sidebarRight.getLastPost();

        // # Have someone else post, focus the center message box, and react
        await adminClient.createPost({channel_id: offTopic.id, user_id: other.id, message: 'center message'});
        await channelsPage.centerView.waitUntilLastPostContains('center message');
        await channelsPage.centerView.postCreate.input.focus();
        await page.keyboard.press(reactKey);
        await channelsPage.reactionEmojiPicker.clickEmoji('smile');

        // * Verify the center post has the reaction and the reply does not
        const centerPost = await channelsPage.getLastPost();
        await centerPost.toHaveReaction('smile', 1);
        await expect(reply.container.getByRole('button', {name: /smile/i})).toHaveCount(0);
        await channelsPage.sidebarRight.close();
    },
);
