// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import type {Page} from '@playwright/test';
import {CollapsedThreads} from '@mattermost/types/config';

import {expect, PlaywrightClient4, test, testConfig} from '@mattermost/playwright-lib';
import type {PlaywrightExtended} from '@mattermost/playwright-lib';

const dayMs = 24 * 60 * 60 * 1000;

/**
 * @objective Verify a reply to an older attachment-only bot post keeps the original timestamp and shows who was replied to.
 */
test(
    'MM-T93 Replying to an older bot post that has no post content and no attachment pretext',
    {tag: '@messaging'},
    async ({pw}) => {
        // # Reply to an older attachment-only bot post
        const attachmentText = 'Some Text posted by bot that has no content and no attachment pretext';
        await replyToOlderBotPost(pw, {
            message: '',
            attachments: [{text: attachmentText}],
            commentedOn: attachmentText,
            reply: 'A reply to an older post bot post',
        });

        // * Verify the reply cites the bot attachment and leaves the original timestamp unchanged
    },
);

/**
 * @objective Verify a reply to an older bot post that has message text keeps the original timestamp and cites that text.
 */
test(
    'MM-T91 Replying to an older post by a user that has no content (only file attachments)',
    {tag: '@messaging'},
    async ({pw}) => {
        // # Reply to an older bot post that includes message text
        const username = `b${pw.random.id()}`;
        const message = `Hello message from ${username}`;
        await replyToOlderBotPost(pw, {
            username,
            message,
            attachments: [{pretext: 'Some Pretext', text: 'Some Text'}],
            commentedOn: message,
            reply: 'A reply to an older post with message attachment',
        });

        // * Verify the reply cites the bot message and leaves the original timestamp unchanged
    },
);

async function replyToOlderBotPost(
    pw: PlaywrightExtended,
    options: {
        username?: string;
        message: string;
        attachments: Array<{text?: string; pretext?: string}>;
        commentedOn: string;
        reply: string;
    },
) {
    const {adminClient, team, user} = await pw.initSetup();
    const patched = await adminClient.patchConfig({
        ServiceSettings: {
            EnableBotAccountCreation: true,
            EnableUserAccessTokens: true,
            CollapsedThreads: CollapsedThreads.DISABLED,
        },
    });

    try {
        const username = options.username ?? `b${pw.random.id()}`;
        const bot = await adminClient.createBot({username, display_name: username});
        await adminClient.updateUserRoles(bot.user_id, 'system_user system_post_all system_admin');
        const channel = await adminClient.createPublicChannel(team.id, `Bot reply ${pw.random.id()}`);
        await adminClient.addToTeam(team.id, bot.user_id);
        await adminClient.addToChannel(bot.user_id, channel.id);
        await adminClient.addToChannel(user.id, channel.id);

        // # Post an older bot message, then two newer messages
        const token = await adminClient.createUserAccessToken(bot.user_id, 'reply token');
        if (!token.token) {
            throw new Error('Bot access token was not returned');
        }
        const botClient = new PlaywrightClient4();
        botClient.setUrl(testConfig.baseURL);
        botClient.setToken(token.token);
        const root = await botClient.createPost({
            channel_id: channel.id,
            message: options.message,
            create_at: Date.now() - dayMs,
            props: {attachments: options.attachments},
        });
        const {channelsPage, page} = await pw.testBrowser.login(user);
        await channelsPage.goto(team.name, channel.name);
        await channelsPage.toBeVisible();
        await channelsPage.postMessage('First posting');
        await channelsPage.postMessage('Another one Posted');

        // # Reply to the older bot post
        const rootPost = await channelsPage.centerView.getPostById(root.id);
        await rootPost.container.scrollIntoViewIfNeeded();
        await rootPost.reply();
        await channelsPage.sidebarRight.toBeVisible();
        await channelsPage.sidebarRight.postMessage(options.reply);
        const rhsReply = await channelsPage.sidebarRight.getLastPost();
        const replyId = await elementPostId(rhsReply.container);

        // * Verify the reply text is in the RHS without a "commented on" link
        await rhsReply.toContainText(options.reply);
        await expect(rhsReply.container.getByTestId('post-link')).toHaveCount(0);

        // * Verify the root timestamp is unchanged and the reply has a different timestamp
        const originalStamp = await stamp(page, `CENTER_time_${root.id}`);
        expect(await stamp(page, `RHS_ROOT_time_${root.id}`)).toBe(originalStamp);
        expect(await stamp(page, `CENTER_time_${replyId}`)).not.toBe(originalStamp);

        // # Close the RHS
        await channelsPage.sidebarRight.close();

        // * Verify the center reply cites the bot and the RHS is closed
        const centerReply = await channelsPage.centerView.getPostById(replyId);
        const link = centerReply.container.getByTestId('post-link');
        await expect(link).toBeVisible();
        await expect(link).toContainText(username);
        await expect(link).toContainText("BOT's message:");
        await expect(link).toContainText(options.commentedOn);
        await centerReply.toContainText(options.reply);
        await expect(channelsPage.sidebarRight.container).not.toBeVisible();
    } finally {
        await patched.restore();
    }
}

async function elementPostId(container: {getAttribute: (name: string) => Promise<string | null>}) {
    let id = '';
    await expect
        .poll(async () => {
            const raw = (await container.getAttribute('id')) ?? '';
            id = raw.slice(raw.indexOf('_') + 1);
            return /^[a-z0-9]{26}$/.test(id);
        })
        .toBe(true);
    return id;
}

async function stamp(page: Page, id: string) {
    const time = page.locator(`#${id} time`);
    if ((await time.count()) > 0) {
        return (await time.first().getAttribute('datetime')) ?? '';
    }
    return ((await page.locator(`#${id}`).textContent()) ?? '').trim();
}
