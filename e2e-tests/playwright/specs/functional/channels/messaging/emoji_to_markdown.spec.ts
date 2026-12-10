// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import {expect, test, type ChannelsPage, type ChannelsPost} from '@mattermost/playwright-lib';

/**
 * @objective Verify an emoji indented by four or more spaces renders as a code block, in the channel and in a reply.
 */
test(
    'MM-T198 Emojis preceeded by 4 or more spaces are always treated as markdown',
    {tag: '@messaging'},
    async ({pw}) => {
        const {user, team} = await pw.initSetup();

        // # Log in to Off-Topic
        const {channelsPage} = await pw.testBrowser.login(user);
        await channelsPage.goto(team.name, 'off-topic');
        await channelsPage.toBeVisible();

        // * Four or more leading spaces keep the emoji text inside a code block
        for (const message of ['    :taco:', '     :taco:', '    :D', '     :D']) {
            await postAndVerify(channelsPage, message, true);
        }

        // * Three leading spaces still render an emoji
        for (const message of ['   :taco:', '   :D']) {
            await postAndVerify(channelsPage, message, false);
        }
    },
);

async function postAndVerify(channelsPage: ChannelsPage, message: string, isCode: boolean) {
    // # Post the line in the channel, then the same line as a reply
    await channelsPage.postMessage(message);
    const root = await channelsPage.getLastPost();
    await expectRendered(root, message, isCode);

    await root.reply();
    await channelsPage.sidebarRight.toBeVisible();
    await channelsPage.sidebarRight.postMessage(message);
    await expectRendered(await channelsPage.sidebarRight.getLastPost(), message, isCode);
    await channelsPage.sidebarRight.close();
}

async function expectRendered(post: ChannelsPost, message: string, isCode: boolean) {
    const trimmed = message.trim();
    if (isCode) {
        // * The indented emoji is code, not an emoticon
        await expect(post.container.locator('.post-code')).toBeVisible();
        await expect(post.container.locator('.post-code')).toContainText(trimmed);
        await expect(post.emoticon).toHaveCount(0);
        return;
    }

    const emojiName = trimmed === ':D' ? ':smile:' : ':taco:';

    // * The emoji renders, and the typed text stays on it
    const emoji = post.container.getByTestId(`postEmoji.${emojiName}`);
    await expect(emoji).toBeVisible();
    await expect(emoji).toHaveAttribute('aria-label', emojiName);
    await expect(emoji).toHaveText(trimmed);
    await expect(post.container.locator('.post-code')).toHaveCount(0);
}
