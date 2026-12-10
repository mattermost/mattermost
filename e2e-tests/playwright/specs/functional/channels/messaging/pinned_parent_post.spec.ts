// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import {expect, test} from '@mattermost/playwright-lib';

/**
 * @objective Verify pinning a parent post keeps its reply count visible and correct in the center channel.
 */
test(
    'MM-T123 Pinned parent post: reply count remains in center channel and is correct',
    {tag: '@messaging'},
    async ({pw}) => {
        // # Have one member post, then reply five times as another member
        const {adminClient, team, user} = await pw.initSetup();
        const [sender] = await adminClient.createUsers(team.id, 1, 'pin-parent');
        const channel = await adminClient.createPublicChannel(team.id, 'Pinned Parent');
        await adminClient.addToChannel(user.id, channel.id);
        await adminClient.addToChannel(sender.id, channel.id);
        await adminClient.createPost({channel_id: channel.id, user_id: user.id, message: 'Hello'});

        const {channelsPage} = await pw.testBrowser.login(sender);
        await channelsPage.goto(team.name, channel.name);
        await channelsPage.toBeVisible();
        const post = await channelsPage.getLastPost();
        await post.reply();
        await channelsPage.sidebarRight.toBeVisible();
        for (let i = 0; i < 5; i++) {
            await channelsPage.sidebarRight.postMessage(`Hello to you too ${i}`);
        }
        await channelsPage.sidebarRight.close();

        // # Pin the parent post
        await post.hover();
        await post.postMenu.openDotMenu();
        await channelsPage.postDotMenu.pinToChannelMenuItem.click();

        // * Verify the post is pinned and the center channel still shows five replies
        await expect(post.container.getByText('Pinned', {exact: true})).toBeVisible();
        await post.threadFooter.toHaveNReplies(5);
    },
);
