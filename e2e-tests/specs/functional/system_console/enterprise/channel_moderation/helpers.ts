// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import type {Channel} from '@mattermost/types/channels';
import type {Team} from '@mattermost/types/teams';
import type {UserProfile} from '@mattermost/types/users';

import {expect} from '@mattermost/playwright-lib';
import type {ChannelsPage, PlaywrightExtended} from '@mattermost/playwright-lib';

export const READ_ONLY_PLACEHOLDER = 'This channel is read-only. Only members with permission can post here.';

/**
 * Requires a license, enables guest accounts and builds a team with a channel, a member and a guest.
 * Returns a `restore` that puts the guest-accounts setting back.
 */
export async function setupChannelModeration(pw: PlaywrightExtended) {
    await pw.ensureLicense();
    await pw.skipIfNoLicense();

    // Channel moderations are stored on schemes, which answer 501 until the permissions migration has run
    await pw.ensurePhase2MigrationCompleted();

    const {adminClient, adminUser, team, user} = await pw.initSetup();
    if (!adminUser) {
        throw new Error('Admin user not available');
    }

    const patched = await adminClient.patchConfig({GuestAccountsSettings: {Enable: true}});

    const channel = await adminClient.createChannel(
        pw.random.channel({teamId: team.id, name: 'moderation', displayName: 'Moderation', unique: true}),
    );
    await adminClient.addToChannel(user.id, channel.id);

    const guest = await pw.createNewUserProfile(adminClient, {prefix: 'guest'});
    await adminClient.addToTeam(team.id, guest.id);
    await adminClient.demoteUserToGuest(guest.id);
    await adminClient.addToChannel(guest.id, channel.id);

    return {adminClient, adminUser, team, channel, user, guest, restore: () => patched.restore()};
}

/** Logs in as the given user in a fresh browser context and opens the channel. */
export async function visitChannel(pw: PlaywrightExtended, user: UserProfile, channel: Channel, team: Team) {
    const {channelsPage} = await pw.testBrowser.login(user);
    await channelsPage.goto(team.name, channel.name);
    await channelsPage.toBeVisible();
    return {channelsPage};
}

/** Opens the channel members RHS from the channel header. */
export async function viewManageChannelMembersRHS(channelsPage: ChannelsPage) {
    await channelsPage.centerView.header.membersButton.click();
    await expect(channelsPage.sidebarRight.container).toBeVisible();
}

/** Turns every channel-moderated permission on or off through the API. */
export async function enableDisableAllChannelModeratedPermissionsViaAPI(
    adminClient: Awaited<ReturnType<PlaywrightExtended['initSetup']>>['adminClient'],
    channel: Channel,
    enable = true,
) {
    await adminClient.patchChannelModerations(channel.id, [
        {name: 'create_post', roles: {members: enable, guests: enable}},
        {name: 'create_reactions', roles: {members: enable, guests: enable}},
        {name: 'manage_members', roles: {members: enable}},
        {name: 'use_channel_mentions', roles: {members: enable, guests: enable}},
        {name: 'manage_bookmarks', roles: {members: enable}},
    ]);
}

/**
 * Posts @all, @here and @channel and checks whether the "notifications are disabled" system message
 * follows each one.
 */
export async function postChannelMentionsAndVerifySystemMessage(
    channelsPage: ChannelsPage,
    channelName: string,
    expectMessage: boolean,
) {
    for (const mention of ['@all', '@here', '@channel']) {
        const systemMessage = `Channel notifications are disabled in ${channelName}. The ${mention} did not trigger any notifications.`;
        await channelsPage.postMessage(`${mention} `);
        const lastPost = await channelsPage.getLastPost();

        if (expectMessage) {
            // * The last post is the system message informing the mention was not allowed
            await expect(lastPost.container).toContainText(systemMessage);
        } else {
            // * The mention is posted as typed, then no system message appears anywhere in the channel
            await expect(lastPost.container).toContainText(mention);
            await expect(channelsPage.centerView.postViews.filter({hasText: mention})).not.toHaveCount(0);
            await expect(channelsPage.centerView.container).not.toContainText(systemMessage);
        }
    }
}

/** Hovers the last post and checks whether the add-reaction icon is offered. */
export async function expectReactionIconOnLastPost(channelsPage: ChannelsPage, visible: boolean) {
    const lastPost = await channelsPage.getLastPost();
    await lastPost.hover();
    if (visible) {
        await expect(lastPost.reactionEmojiIcon).toBeVisible();
    } else {
        await expect(lastPost.reactionEmojiIcon).toHaveCount(0);
    }
}

/** Creates a few posts in the channel so reactions have something to attach to. */
export async function seedPosts(
    adminClient: Awaited<ReturnType<PlaywrightExtended['initSetup']>>['adminClient'],
    channel: Channel,
    count = 3,
) {
    for (let i = 0; i < count; i++) {
        await adminClient.createPost({channel_id: channel.id, message: `test message ${i} ${Date.now()}`} as never);
    }
}
