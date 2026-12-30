// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import type {Locator, Page} from '@playwright/test';

import {escapeRegExp, expect, test} from '@mattermost/playwright-lib';
import type {PlaywrightExtended} from '@mattermost/playwright-lib';

async function setup(pw: PlaywrightExtended) {
    const {adminClient, team, user} = await pw.initSetup();
    const channel = await adminClient.createChannel(
        pw.random.channel({teamId: team.id, name: 'test-channel', displayName: 'Test Channel', unique: true}),
    );
    await adminClient.addToChannel(user.id, channel.id);
    const otherUser = await pw.createNewUserProfile(adminClient, {prefix: 'other'});
    await adminClient.addToTeam(team.id, otherUser.id);
    await adminClient.addToChannel(otherUser.id, channel.id);
    const {client: otherClient} = await pw.makeClient(otherUser, {useCache: false});

    const {channelsPage, page} = await pw.testBrowser.login(user);
    await channelsPage.goto(team.name, channel.name);
    await channelsPage.toBeVisible();
    await expect(channelsPage.centerView.postListContent).toBeVisible();

    /** Posts as the current user, then as the other user; returns the other user's message. */
    async function postMessages(count: number) {
        let lastMessage = '';
        for (let index = 0; index < count; index++) {
            await channelsPage.postMessage(`hello from current user: ${pw.random.id()}`);
            lastMessage = `hello from ${otherUser.username}: ${pw.random.id()}`;
            await otherClient.createPost({channel_id: channel.id, message: lastMessage});
            await expect(channelsPage.centerView.messageText(lastMessage)).toBeVisible();
        }
        return {lastMessage};
    }

    /** Reacts to, saves and pins the other user's last post, as the current user. */
    async function performActionsToLastPost() {
        const lastPost = await channelsPage.getLastPost();
        const postId = await lastPost.getId();
        const userClient = (await pw.makeClient(user, {useCache: false})).client;
        await userClient.addReaction(user.id, postId, 'grinning');
        await userClient.addReaction(user.id, postId, 'smile');
        await userClient.savePreferences(user.id, [
            {user_id: user.id, category: 'flagged_post', name: postId, value: 'true'},
        ]);
        await userClient.pinPost(postId);
        await expect(channelsPage.accessibility.postReaction(postId, 'grinning')).toBeVisible();
        await expect(channelsPage.accessibility.postReaction(postId, 'smile')).toBeVisible();
        return postId;
    }

    return {channel, channelsPage, otherClient, otherUser, page, performActionsToLastPost, postMessages, user};
}

/** Presses Shift+Tab the given number of times, moving focus backwards from the formatting bar. */
async function shiftTab(page: Page, times: number) {
    for (let index = 0; index < times; index++) {
        await page.keyboard.press('Shift+Tab');
    }
}

/**
 * Moves focus backwards from the bold control of the formatting bar of a textbox region until it reaches a control
 * inside a post. The number of presses depends on the formatting bar controls and the post's controls, so it is not
 * hardcoded.
 */
async function focusLastPostControl(page: Page, boldControl: Locator) {
    await boldControl.focus();
    for (let index = 0; index < 10; index++) {
        await page.keyboard.press('Shift+Tab');
        if (await page.evaluate(() => Boolean(document.activeElement?.closest('.post')))) {
            return;
        }
    }
    throw new Error('Focus never reached a post');
}

async function expectPostLabel(post: Locator, username: string, labelSuffix: string) {
    await expect(post).toBeFocused();

    // The label starts with the post time, which depends on the browser's locale and timezone
    const label = new RegExp(`^At .+, ${username} ${escapeRegExp(labelSuffix)}$`);
    await expect(post).toHaveAttribute('aria-label', label);
}

test.describe('Accessibility Support in Post', () => {
    /**
     * @objective Verify the screen reader label of a post in the center channel includes its message, reactions, saved and pinned state.
     */
    test(
        'MM-T1479 Verify Reader reads out the post correctly on Center Channel',
        {tag: ['@accessibility', '@post']},
        async ({pw}) => {
            const {channelsPage, otherUser, page, performActionsToLastPost, postMessages} = await setup(pw);
            const {lastMessage} = await postMessages(1);
            const postId = await performActionsToLastPost();

            // # Shift focus to the last post
            await focusLastPostControl(page, channelsPage.accessibility.centerFormattingControl('bold'));
            await page.keyboard.press('ArrowUp');
            await page.keyboard.press('ArrowDown');

            // * The reader reads out the post correctly
            await expectPostLabel(
                channelsPage.centerView.postById(postId),
                otherUser.username,
                `wrote, ${lastMessage}, 2 reactions, message is saved and pinned`,
            );
        },
    );

    /**
     * @objective Verify the screen reader label of a post and its reply in the RHS are read out correctly.
     */
    test(
        'MM-T1480 Verify Reader reads out the post correctly on RHS',
        {tag: ['@accessibility', '@post']},
        async ({pw}) => {
            const {channelsPage, otherUser, page, performActionsToLastPost, postMessages, user} = await setup(pw);
            const {lastMessage} = await postMessages(1);
            const postId = await performActionsToLastPost();

            // # Post a reply in the RHS
            const lastPost = await channelsPage.getLastPost();
            await lastPost.hover();
            await lastPost.postMenu.reply();
            const rhs = channelsPage.sidebarRight;
            await rhs.toBeVisible();
            const replyMessage = 'A reply to an older post';
            await rhs.postMessage(replyMessage);

            // # Shift the focus to the root post
            await focusLastPostControl(page, channelsPage.accessibility.rhsFormattingControl('bold'));
            await page.keyboard.press('ArrowUp');

            // * The reader reads out the root post correctly
            await expectPostLabel(
                channelsPage.sidebarRight.postById(postId),
                otherUser.username,
                `wrote, ${lastMessage}, 2 reactions, message is saved and pinned`,
            );

            // # Shift the focus to the reply
            await focusLastPostControl(page, channelsPage.accessibility.rhsFormattingControl('bold'));
            await page.keyboard.press('ArrowUp');
            await page.keyboard.press('ArrowDown');

            // * The reader reads out the reply correctly
            const replyPost = channelsPage.sidebarRight.threadPosts.last();
            await expectPostLabel(replyPost, user.username, `replied, ${replyMessage}`);
        },
    );

    /**
     * @objective Verify the up and down arrow keys move focus between posts in the center channel.
     */
    test(
        'MM-T1486_1 Verify different Post Focus on Center Channel',
        {tag: ['@accessibility', '@post']},
        async ({pw}) => {
            const {channelsPage, page, postMessages} = await setup(pw);
            await postMessages(5);

            // # Shift focus to the last post
            await focusLastPostControl(page, channelsPage.accessibility.centerFormattingControl('bold'));
            await page.keyboard.press('ArrowUp');

            // * Focus changes to earlier posts with the up arrow
            const posts = channelsPage.centerView.postViews;
            for (let index = 1; index < 5; index++) {
                await expect(posts.nth(-index - 1)).toBeFocused();
                await page.keyboard.press('ArrowUp');
            }

            // * Focus changes to later posts with the down arrow
            for (let index = 5; index > 0; index--) {
                await expect(posts.nth(-index - 1)).toBeFocused();
                await page.keyboard.press('ArrowDown');
            }
        },
    );

    /**
     * @objective Verify the up and down arrow keys move focus between posts in the RHS.
     */
    test('MM-T1486_2 Verify different Post Focus on RHS', {tag: ['@accessibility', '@post']}, async ({pw}) => {
        const {channel, channelsPage, otherClient, otherUser, page} = await setup(pw);

        // # Post a message and open it in the RHS
        const rootMessage = `hello from current user: ${pw.random.id()}`;
        await channelsPage.postMessage(rootMessage);
        const rootPost = await channelsPage.centerView.getPostByText(rootMessage);
        const postId = await rootPost.getId();
        await rootPost.hover();
        await rootPost.postMenu.reply();
        const rhs = channelsPage.sidebarRight;
        await rhs.toBeVisible();

        // # Post a few replies from both users
        for (let index = 0; index < 3; index++) {
            await rhs.postMessage(`A reply ${pw.random.id()}`);
            await otherClient.createPost({
                channel_id: channel.id,
                message: `reply from ${otherUser.username}: ${pw.random.id()}`,
                root_id: postId,
            });
        }
        const posts = channelsPage.sidebarRight.threadPosts;
        await expect(posts).toHaveCount(7);

        // # Shift focus to the last post
        await focusLastPostControl(page, channelsPage.accessibility.rhsFormattingControl('bold'));
        await page.keyboard.press('ArrowUp');

        // * Focus changes to earlier posts with the up arrow
        for (let index = 1; index < 5; index++) {
            await expect(posts.nth(-index - 1)).toBeFocused();
            await page.keyboard.press('ArrowUp');
        }

        // * Focus changes to later posts with the down arrow
        for (let index = 5; index > 1; index--) {
            await expect(posts.nth(-index - 1)).toBeFocused();
            await page.keyboard.press('ArrowDown');
        }
    });

    /**
     * @objective Verify Tab moves focus through the controls of a post in the center channel in order.
     */
    test(
        'MM-T1486_3 Verify Tab support on Post on Center Channel',
        {tag: ['@accessibility', '@post']},
        async ({pw}) => {
            const {channelsPage, page, postMessages} = await setup(pw);
            await postMessages(1);

            // # Shift focus to the last post's first control
            const accessibility = channelsPage.accessibility;
            await accessibility.centerFormattingControl('bold').focus();
            await shiftTab(page, 5);

            const lastPost = await channelsPage.getLastPost();
            const postId = await lastPost.getId();
            const post = lastPost.container;

            // * Focus is on the profile image
            await expect(accessibility.postAvatarButton(post)).toBeFocused();
            await page.keyboard.press('Tab');

            // * Focus is on the username
            await expect(accessibility.postUsernameButton(post)).toBeFocused();
            await page.keyboard.press('Tab');

            // * Focus is on the time
            await expect(accessibility.postTimeLink(post, 'CENTER', postId)).toBeFocused();
            await page.keyboard.press('Tab');

            // * Focus is on each recent reaction button, which is labelled with a hidden emoji
            for (let index = 0; index < 3; index++) {
                const reaction = accessibility.postRecentReaction(post, index);
                await expect(reaction).toHaveClass(/post-menu__emoticon/);
                await expect(accessibility.recentReactionEmoji(reaction)).toHaveAttribute('aria-hidden', 'true');
                await expect(reaction).toHaveAttribute('aria-label', /.+/);
                await expect(reaction).toBeFocused();
                await page.keyboard.press('Tab');
            }

            // * Focus moves through the post menu buttons with their labels
            const controls: Array<[Locator, string]> = [
                [accessibility.postMenuControl(post, 'CENTER', 'reaction', postId), 'Add Reaction'],
                [accessibility.postMenuControl(post, 'CENTER', 'flagIcon', postId), 'save message'],
                [accessibility.postMenuControl(post, 'CENTER', 'actions_button', postId), 'actions'],
                [accessibility.postMenuControl(post, 'CENTER', 'commentIcon', postId), 'reply'],
                [accessibility.postMenuControl(post, 'CENTER', 'button', postId), 'more'],
            ];
            for (const [control, label] of controls) {
                await expect(control).toBeFocused();
                await expect(control).toHaveAttribute('aria-label', label);
                await page.keyboard.press('Tab');
            }
        },
    );

    /**
     * @objective Verify reverse Tab moves focus through the controls of a post in the RHS in order.
     */
    test('MM-T1486_4 Verify Tab support on Post on RHS', {tag: ['@accessibility', '@post']}, async ({pw}) => {
        const {channel, channelsPage, otherClient, otherUser, page} = await setup(pw);
        const accessibility = channelsPage.accessibility;

        // # Post a message, open it in the RHS and add replies from both users
        const rootMessage = `hello from current user: ${pw.random.id()}`;
        await channelsPage.postMessage(rootMessage);
        const rootPost = await channelsPage.centerView.getPostByText(rootMessage);
        const rootId = await rootPost.getId();
        await rootPost.hover();
        await rootPost.postMenu.reply();
        const rhs = channelsPage.sidebarRight;
        await rhs.toBeVisible();
        await rhs.postMessage(`A reply ${pw.random.id()}`);
        await otherClient.createPost({
            channel_id: channel.id,
            message: `reply from ${otherUser.username}: ${pw.random.id()}`,
            root_id: rootId,
        });
        const lastReply = channelsPage.sidebarRight.threadPosts.last();
        await expect(lastReply).toContainText(`reply from ${otherUser.username}`);
        const postId = (await lastReply.getAttribute('id'))?.replace(/^rhsPost_/, '') ?? '';

        // # Shift focus to the last post
        await accessibility.rhsFormattingControl('bold').focus();
        await shiftTab(page, 3);

        // * Focus is on the time
        await expect(accessibility.postTimeLink(lastReply, 'RHS_COMMENT', postId)).toBeFocused();
        await page.keyboard.press('Shift+Tab');

        // * Focus is on the username
        await expect(accessibility.postUsernameButton(lastReply)).toBeFocused();
        await page.keyboard.press('Tab');
        await page.keyboard.press('Tab');

        // * Focus is on the most recent reaction
        const reaction = accessibility.postRecentReaction(lastReply, 0);
        await expect(reaction).toHaveClass(/post-menu__emoticon/);
        await expect(accessibility.recentReactionEmoji(reaction)).toHaveAttribute('aria-hidden', 'true');
        await expect(reaction).toHaveAttribute('aria-label', /.+/);
        await expect(reaction).toBeFocused();
        await page.keyboard.press('Tab');

        // * Focus moves through the post menu buttons with their labels
        const controls: Array<[Locator, string]> = [
            [accessibility.postMenuControl(lastReply, 'RHS_COMMENT', 'reaction', postId), 'Add Reaction'],
            [accessibility.postMenuControl(lastReply, 'RHS_COMMENT', 'flagIcon', postId), 'save message'],
            [accessibility.postMenuControl(lastReply, 'RHS_COMMENT', 'actions_button', postId), 'actions'],
            [accessibility.postMenuControl(lastReply, 'RHS_COMMENT', 'button', postId), 'more'],
        ];
        for (const [control, label] of controls) {
            await expect(control).toBeFocused();
            await expect(control).toHaveAttribute('aria-label', label);
            await page.keyboard.press('Tab');
        }
    });

    /**
     * @objective Verify incoming messages are announced through a polite live region.
     */
    test('MM-T1462 Verify incoming messages are read', {tag: ['@accessibility', '@post']}, async ({pw}) => {
        const {channel, channelsPage, otherClient, otherUser} = await setup(pw);

        // # Mark the channel as read by switching back and forth
        await channelsPage.sidebarLeft.goToItem('off-topic');
        await expect(channelsPage.centerView.postListContent).toBeVisible();
        await channelsPage.sidebarLeft.goToItem(channel.name);
        await expect(channelsPage.centerView.postListContent).toBeVisible();

        // # Another user submits a post
        const message = `verify incoming message from ${otherUser.username}: ${pw.random.id()}`;
        await otherClient.createPost({channel_id: channel.id, message});
        await expect(channelsPage.centerView.messageText(message)).toBeVisible();

        // * The incoming message is read through the polite live region
        await expect(channelsPage.accessibility.postLiveRegion).toContainText(message);
    });
});
