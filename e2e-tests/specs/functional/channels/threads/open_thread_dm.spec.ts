// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import {expect, test} from '@mattermost/playwright-lib';

import {setupCrt} from './crt_helpers';

/**
 * @objective Verify the thread opens in the RHS when the thread footer reply button is clicked in a DM channel.
 */
test(
    'should open thread when thread footer reply button is clicked in a DM/GM channel',
    {tag: '@collapsed_reply_threads'},
    async ({pw}) => {
        const {team, user, others} = await setupCrt(pw);
        const otherUser = others[0];

        const {channelsPage} = await pw.testBrowser.login(user);
        await channelsPage.goto(team.name, `@${otherUser.username}`);
        await channelsPage.toBeVisible();

        // # Post a message
        const message = 'Root post';
        await channelsPage.postMessage(message);
        const rootPost = await channelsPage.getLastPost();
        const rootId = await rootPost.getId();

        // # Open the thread and post two replies
        await rootPost.openAThread();
        await channelsPage.sidebarRight.toBeVisible();
        await channelsPage.sidebarRight.postMessage('reply');
        await channelsPage.sidebarRight.postMessage('reply2');

        // # Close the RHS
        await channelsPage.sidebarRight.close();

        // * Verify the RHS is closed
        await expect(channelsPage.sidebarRight.container).toHaveCount(0);

        // # Click the reply button of the root post's thread footer
        const post = await channelsPage.centerView.getPostById(rootId ?? '');
        await post.threadFooter.reply();

        // * Verify the thread is visible in the RHS
        const rhsRoot = await channelsPage.sidebarRight.getPostById(rootId ?? '');
        await expect(rhsRoot.container.locator(`#rhsPostMessageText_${rootId}`)).toHaveText(message);
    },
);
