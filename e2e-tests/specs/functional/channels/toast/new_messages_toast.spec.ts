// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import {expect, test} from '@mattermost/playwright-lib';

import {waitForUnreadPosts} from './toast_helpers';

/**
 * @objective Verify a channel with unread posts shows a new-messages toast that leaves after jumping to the latest post.
 */
test('MM-T1784 new messages toast offers jump to recent messages', {tag: '@toast'}, async ({pw}) => {
    // Enough posts to push the unread line out of view on a tall window, where 30 short posts still fit
    const count = 60;
    const token = pw.random.id();

    // # Open a channel once so it is read, then leave it
    const {user, team, adminClient, userClient} = await pw.initSetup();
    const channel = await adminClient.createChannel(
        pw.random.channel({
            teamId: team.id,
            name: `toast-${token}`,
            displayName: `Toast ${token}`,
            type: 'O',
        }),
    );
    await adminClient.addToChannel(user.id, channel.id);
    const {channelsPage} = await pw.testBrowser.login(user);
    await channelsPage.goto(team.name, channel.name);
    await channelsPage.toBeVisible();
    await channelsPage.goto(team.name, 'off-topic');
    await channelsPage.centerView.header.toHaveTitle('Off-Topic');

    // # Another user posts a page of messages in the channel
    const other = await pw.createNewUserProfile(adminClient, {prefix: 'toast'});
    await adminClient.addToTeam(team.id, other.id);
    await adminClient.addToChannel(other.id, channel.id);
    const {client: otherClient} = await pw.makeClient(other);
    for (let i = 0; i < count; i++) {
        await otherClient.createPost({channel_id: channel.id, message: `${token} ${i}`});
    }
    await waitForUnreadPosts(userClient, channel.id, user.id, count);

    // # Return to the channel
    await channelsPage.sidebarLeft.goToItem(channel.name);

    // * Verify the unread toast names the new messages and offers a jump
    await channelsPage.centerView.toast.toBeVisible();
    await channelsPage.centerView.toast.toContainText(`${count} new messages`);
    await expect(channelsPage.centerView.toast.jump).toBeVisible();

    // # Jump to the latest messages
    await channelsPage.centerView.toast.clickJump();

    // * Verify the toast closes and the newest post is in view
    await channelsPage.centerView.toast.notToBeVisible();
    await expect(channelsPage.centerView.postViews.getByText(`${token} ${count - 1}`, {exact: true})).toBeInViewport();
});
