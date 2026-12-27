// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import type {Locator} from '@playwright/test';
import {CollapsedThreads} from '@mattermost/types/config';

import {expect, test} from '@mattermost/playwright-lib';

const DEFAULT_REACTIONS = ['+1 emoji', 'grinning emoji', 'white check mark emoji'];

/**
 * @objective Verify one-click reactions show the default emoji, then the most recently used ones, in the center, a narrow thread, and an expanded thread.
 */
test('MM-T4261_1 One-click reactions on a post', {tag: '@messaging'}, async ({pw}) => {
    const {adminClient, team} = await pw.initSetup();
    const reactor = await pw.createNewUserProfile(adminClient, {prefix: 'reactor'});
    await adminClient.addToTeam(team.id, reactor.id);

    // # Turn quick reactions on and post a message
    const {channelsPage} = await pw.testBrowser.login(reactor);
    await channelsPage.goto(team.name, 'off-topic');
    await channelsPage.toBeVisible();
    await enableQuickReactions(channelsPage);
    await channelsPage.postMessage('Test post for recent reactions.');
    const post = await channelsPage.getLastPost();
    const postId = await post.getId();

    // * Verify the three default emoji are offered on the post
    await expectQuickReactions(post.container, DEFAULT_REACTIONS);

    // # Open the thread
    await post.reply();
    const rhsPost = channelsPage.page.locator(`#rhsPost_${postId}`);

    // * Verify the narrow thread offers one quick reaction
    await expectQuickReactions(rhsPost, ['+1 emoji']);

    // # Expand the thread
    await channelsPage.sidebarRight.expand();

    // * Verify the expanded thread offers all three
    await expectQuickReactions(rhsPost, DEFAULT_REACTIONS);

    // # Close the thread and react with three new emoji
    await channelsPage.sidebarRight.close();
    await reactWith(channelsPage, post, 'wave');
    await expectQuickReactions(post.container, ['wave emoji', '+1 emoji', 'grinning emoji']);
    await reactWith(channelsPage, post, 'blush');
    await reactWith(channelsPage, post, 'innocent');

    // * Verify the three most recent emoji replaced the defaults
    await expectQuickReactions(post.container, ['innocent emoji', 'blush emoji', 'wave emoji']);

    // # Use wave again on another post, then +1
    await channelsPage.postMessage('Another post for recent reactions.');
    const another = await channelsPage.getLastPost();
    await reactWith(channelsPage, another, 'wave');

    // * Verify wave stays first because it was used most
    await expectQuickReactions(another.container, ['wave emoji', 'innocent emoji', 'blush emoji']);
    await reactWithPlusOne(channelsPage, another);

    // * Verify wave is still the left-most quick reaction
    await expectQuickReactions(another.container, ['wave emoji', '+1 emoji', 'innocent emoji']);
});

/**
 * @objective Verify quick reactions and their setting are hidden when the emoji picker is disabled.
 */
test('MM-T4261_2 Quick reactions are hidden when the emoji picker is off', {tag: '@messaging'}, async ({pw}) => {
    const {adminClient, user, team} = await pw.initSetup();
    const patched = await adminClient.patchConfig({ServiceSettings: {EnableEmojiPicker: false}});

    try {
        // # Open the channel with the emoji picker disabled
        const {channelsPage, page} = await pw.testBrowser.login(user);
        await channelsPage.goto(team.name, 'off-topic');
        await channelsPage.toBeVisible();
        await page.reload();
        await channelsPage.toBeVisible();

        // # Open display settings
        const settings = await channelsPage.openSettings();
        const display = await settings.openDisplayTab();

        // * Verify quick reactions are not offered
        await expect(display.container.getByText('Quick reactions on messages')).toHaveCount(0);
        await settings.close();

        // # Post and hover the post
        await channelsPage.postMessage('Test post for recent reactions. (2)');
        const post = await channelsPage.getLastPost();
        await post.hover();

        // * Verify no quick reaction is shown
        await expect(post.container.locator('#recent_reaction_0')).toHaveCount(0);
    } finally {
        await patched.restore();
    }
});

/**
 * @objective Verify the global threads view offers three quick reactions, the same as the center channel.
 */
test('MM-T4261_3 Global threads show three quick reactions', {tag: '@messaging'}, async ({pw}) => {
    const {adminClient, team} = await pw.initSetup();
    const patched = await adminClient.patchConfig({
        ServiceSettings: {
            EnableEmojiPicker: true,
            ThreadAutoFollow: true,
            CollapsedThreads: CollapsedThreads.DEFAULT_OFF,
        },
    });

    try {
        const crtUser = await pw.createNewUserProfile(adminClient, {prefix: 'crt'});
        await adminClient.addToTeam(team.id, crtUser.id);
        await adminClient.savePreferences(crtUser.id, [
            {user_id: crtUser.id, category: 'display_settings', name: 'collapsed_reply_threads', value: 'on'},
            {user_id: crtUser.id, category: 'display_settings', name: 'one_click_reactions_enabled', value: 'true'},
        ]);
        const rootMessage = `Root post for threads ${pw.random.id()}`;

        // # Post a root and a reply so the thread is followed, then open Threads
        const {channelsPage, page} = await pw.testBrowser.login(crtUser);
        await channelsPage.goto(team.name, 'off-topic');
        await channelsPage.toBeVisible();
        await channelsPage.postMessage(rootMessage);
        const root = await channelsPage.getLastPost();
        const rootId = await root.getId();
        await root.reply();
        await channelsPage.sidebarRight.postMessage('Reply to follow the thread');
        await channelsPage.sidebarLeft.goToItem('threads');

        // # Open the thread
        await page.locator('#threads-list').getByText(rootMessage).click();
        const rootInThreads = page.locator(`#rhsPost_${rootId}`);
        await expect(rootInThreads).toBeVisible();

        // * Verify three quick reactions are offered
        await expectQuickReactions(rootInThreads, DEFAULT_REACTIONS);
    } finally {
        await patched.restore();
    }
});

async function enableQuickReactions(channelsPage: {
    openSettings: () => Promise<{
        openDisplayTab: () => Promise<{container: Locator}>;
        close: () => Promise<void>;
    }>;
}) {
    const settings = await channelsPage.openSettings();
    const display = await settings.openDisplayTab();
    const section = display.container.locator('#one_click_reactions_enabledEdit');
    if (await section.isVisible()) {
        await section.click();
    }
    const on = display.container.getByRole('radio', {name: 'On', exact: true});
    if ((await on.count()) > 0 && !(await on.isChecked())) {
        await on.click();
        await display.container.getByRole('button', {name: 'Save', exact: true}).click();
    }
    await settings.close();
}

async function reactWith(
    channelsPage: {
        reactionEmojiPicker: {
            toBeVisible: () => Promise<void>;
            searchEmoji: (text: string) => Promise<void>;
            clickEmoji: (name: string) => Promise<void>;
        };
    },
    post: {openReactionPicker: () => Promise<void>},
    name: string,
) {
    await post.openReactionPicker();
    await channelsPage.reactionEmojiPicker.toBeVisible();
    await channelsPage.reactionEmojiPicker.searchEmoji(name);
    await channelsPage.reactionEmojiPicker.clickEmoji(name);
}

async function reactWithPlusOne(
    channelsPage: {
        reactionEmojiPicker: {
            toBeVisible: () => Promise<void>;
            searchEmoji: (text: string) => Promise<void>;
            container: Locator;
        };
    },
    post: {openReactionPicker: () => Promise<void>},
) {
    await post.openReactionPicker();
    await channelsPage.reactionEmojiPicker.toBeVisible();
    await channelsPage.reactionEmojiPicker.searchEmoji('+1');
    await channelsPage.reactionEmojiPicker.container.getByTestId('+1,thumbsup').click();
}

async function expectQuickReactions(post: Locator, labels: string[]) {
    await post.hover();
    await expect(post.locator('[id^="recent_reaction_"]')).toHaveCount(labels.length);
    for (let i = 0; i < labels.length; i++) {
        await expect(post.locator(`#recent_reaction_${i}`)).toHaveAttribute('aria-label', labels[i]);
    }
}
