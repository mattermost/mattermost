// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import type {Channel} from '@mattermost/types/channels';
import {CollapsedThreads} from '@mattermost/types/config';
import type {UserProfile} from '@mattermost/types/users';

import {expect} from '@mattermost/playwright-lib';
import type {ChannelsPage, PlaywrightExtended} from '@mattermost/playwright-lib';

export type UnreadSetup = Awaited<ReturnType<typeof setupUnreadChannels>>;

/**
 * Creates a team with a test user, two public channels the user belongs to and a second user who is a member of
 * channel A. The second user authors posts, since a user cannot mark their own posts as unread.
 */
export async function setupUnreadChannels(pw: PlaywrightExtended, {otherUserPrefix = 'other'} = {}) {
    const {adminClient, userClient, team, user} = await pw.initSetup();

    // Replies are displayed in the channel, as these tests expect, only when Collapsed Reply Threads is off
    await adminClient.patchConfig({ServiceSettings: {CollapsedThreads: CollapsedThreads.DISABLED}});

    const channelA = await adminClient.createChannel(
        pw.random.channel({teamId: team.id, name: 'channel-a', displayName: 'Channel A', type: 'O'}),
    );
    const channelB = await adminClient.createChannel(
        pw.random.channel({teamId: team.id, name: 'channel-b', displayName: 'Channel B', type: 'O'}),
    );
    await adminClient.addToChannel(user.id, channelA.id);
    await adminClient.addToChannel(user.id, channelB.id);

    const otherUser = await pw.createNewUserProfile(adminClient, {prefix: otherUserPrefix});
    await adminClient.addToTeam(team.id, otherUser.id);
    await adminClient.addToChannel(otherUser.id, channelA.id);
    await adminClient.addToChannel(otherUser.id, channelB.id);

    return {adminClient, userClient, team, user, otherUser, channelA, channelB};
}

/**
 * Posts a message in the channel on behalf of the given user.
 */
export async function postAs(
    pw: PlaywrightExtended,
    sender: UserProfile & {password: string},
    channel: Channel,
    message: string,
    rootId?: string,
) {
    const {client} = await pw.makeClient({username: sender.username, password: sender.password});
    return client.createPost({channel_id: channel.id, message, root_id: rootId ?? ''});
}

/**
 * Switches to the channel through the sidebar and waits for its header.
 */
export async function switchToChannel(channelsPage: ChannelsPage, channel: Pick<Channel, 'name' | 'display_name'>) {
    await channelsPage.sidebarLeft.goToItem(channel.name);
    await channelsPage.centerView.header.toHaveTitle(channel.display_name);
}

/**
 * Marks a post as unread with Alt+click, in the center channel or in the RHS.
 */
export async function markAsUnreadWithAltClick(channelsPage: ChannelsPage, postId: string, rhs = false) {
    const post = rhs
        ? await channelsPage.sidebarRight.getPostById(postId)
        : await channelsPage.centerView.getPostById(postId);

    await post.container.scrollIntoViewIfNeeded();
    await expect(post.container).toBeVisible();
    await post.container.click({modifiers: ['Alt']});
}

/**
 * Marks a post as unread from its "..." post menu, in the center channel or in the RHS.
 */
export async function markAsUnreadFromMenu(channelsPage: ChannelsPage, postId: string, rhs = false) {
    const post = rhs
        ? await channelsPage.sidebarRight.getPostById(postId)
        : await channelsPage.centerView.getPostById(postId);

    // # Open the post's "..." menu, trying again if new messages scroll the list and move the post while it is hovered
    await expect(async () => {
        // Close a menu a previous attempt left open: clicking its button again would toggle it shut
        await channelsPage.pressEscape();
        await post.container.scrollIntoViewIfNeeded();
        await post.hover();
        await post.postMenu.dotMenuButton.click({timeout: 3000});

        // The menu opens under the pointer, and resting on its "Remind" item opens that submenu, which hides the menu itself
        await channelsPage.page.mouse.move(0, 0);
        await expect(channelsPage.postDotMenu.markAsUnreadMenuItem).toBeVisible({timeout: 5000});
    }).toPass({timeout: 30000});

    await channelsPage.postDotMenu.markAsUnreadMenuItem.click();
}

/**
 * Verifies the "New Messages" line is displayed directly above the post containing the message.
 */
export async function expectSeparatorAbove(channelsPage: ChannelsPage, message: string) {
    await expect(channelsPage.centerView.notificationSeparator).toHaveCount(1);
    await expect(channelsPage.centerView.postAfterNotificationSeparator).toContainText(message);
}
