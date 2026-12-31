// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import {expect, test} from '@mattermost/playwright-lib';

import {postAs, markAsUnreadFromMenu} from './helpers';

/**
 * @objective Verify the unread toast counts all posts after marking an old post as unread and the mention badge is
 * rehydrated in the sidebar.
 */
test('MM-T254 Rehydrate mention badge after post is marked as Unread', {tag: '@mark_as_unread'}, async ({pw}) => {
    const {adminClient, team, user} = await pw.initSetup();
    const channel = await adminClient.createChannel(
        pw.random.channel({teamId: team.id, name: 'toast-count', displayName: 'Toast Count', type: 'O'}),
    );
    await adminClient.addToChannel(user.id, channel.id);
    const otherUser = await pw.createNewUserProfile(adminClient, {prefix: 'other'});
    await adminClient.addToTeam(team.id, otherUser.id);
    await adminClient.addToChannel(otherUser.id, channel.id);

    // # Create a page full of messages and a mentioned message
    const posts = [];
    for (let index = 0; index < 30; index++) {
        posts.push(await postAs(pw, otherUser, channel, `post${index}`));
    }
    await postAs(pw, otherUser, channel, `hi @${user.username}`);

    // # Log in and visit the channel
    const {channelsPage} = await pw.testBrowser.login(user);
    await channelsPage.goto(team.name, channel.name);
    await channelsPage.toBeVisible();

    // # Post a reply to the last post on the RHS
    const lastPost = await channelsPage.getLastPost();
    await lastPost.hover();
    await lastPost.postMenu.reply();
    await channelsPage.sidebarRight.toBeVisible();
    await channelsPage.sidebarRight.postMessage('A reply to an older post');

    // # Mark the second post as unread
    await markAsUnreadFromMenu(channelsPage, posts[1].id);

    // * Verify the toast is visible and counts all the mentions and replies
    await channelsPage.centerView.toast.toBeVisible();
    await channelsPage.centerView.toast.toContainText('30 new messages');

    // * Verify the mention badge is shown in the sidebar
    await expect(channelsPage.sidebarLeft.unreadMentionsBadge(channel.name)).toBeVisible();
    await expect(channelsPage.sidebarLeft.unreadMentionsBadge(channel.name)).toHaveText('1');
});
