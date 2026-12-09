// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import type {Channel} from '@mattermost/types/channels';
import type {Team} from '@mattermost/types/teams';
import type {UserProfile} from '@mattermost/types/users';

import type {ChannelsPage} from '@mattermost/playwright-lib';
import {expect, test} from '@mattermost/playwright-lib';

/**
 * @objective Verify Message on a profile popover, opened from the avatar or the username in a thread, opens that person's direct message on desktop and on a phone-sized screen.
 */
test('MM-T3310 Send message in profile popover take to DM channel', {tag: '@messaging'}, async ({pw}) => {
    const message = `Testing ${pw.random.id()}`;
    const {adminClient, team, user} = await pw.initSetup();
    const otherUser = await pw.createNewUserProfile(adminClient, {prefix: 'popover-dm'});
    await adminClient.addToTeam(team.id, otherUser.id);
    const channel = await adminClient.createPublicChannel(team.id, 'Popover DM');
    await adminClient.addToChannel(user.id, channel.id);
    await adminClient.addToChannel(otherUser.id, channel.id);
    const {client: otherClient} = await pw.makeClient(otherUser);
    const created = await otherClient.createPost({channel_id: channel.id, message});

    const {channelsPage, page} = await pw.testBrowser.login(user);

    // # On the default viewport, open Message from the avatar and from the username
    // * Verify each path opens the direct message intro
    await verifyDMChannelViaSendMessage(channelsPage, team, channel, created.id, otherUser, 'avatar');
    await verifyDMChannelViaSendMessage(channelsPage, team, channel, created.id, otherUser, 'username');

    // # Repeat both on a phone-sized viewport
    await page.setViewportSize({width: 375, height: 667});
    await verifyDMChannelViaSendMessage(channelsPage, team, channel, created.id, otherUser, 'avatar');
    await verifyDMChannelViaSendMessage(channelsPage, team, channel, created.id, otherUser, 'username');
});

async function verifyDMChannelViaSendMessage(
    channelsPage: ChannelsPage,
    team: Team,
    channel: Channel,
    postId: string,
    otherUser: UserProfile,
    target: 'avatar' | 'username',
) {
    // # Open the post's thread
    await channelsPage.goto(team.name, channel.name);
    await channelsPage.toBeVisible();
    const root = await channelsPage.centerView.getPostById(postId);
    await root.reply();
    await channelsPage.sidebarRight.toBeVisible();
    const rhsPost = await channelsPage.sidebarRight.getPostById(postId);

    // # Open the profile popover from the avatar or the username and choose Message
    if (target === 'avatar') {
        await rhsPost.profileIcon.click();
    } else {
        await rhsPost.container.locator('.user-popover').click();
    }
    await channelsPage.userProfilePopover.toBeVisible();
    await channelsPage.userProfilePopover.message();

    // * Verify the popover closes and the direct message channel intro is shown
    await expect(channelsPage.userProfilePopover.container).toHaveCount(0);
    await expect(channelsPage.page).toHaveURL(new RegExp(`/${team.name}/messages/@${otherUser.username}`));
    await expect(channelsPage.centerView.channelIntro).toContainText(otherUser.username);
    await expect(channelsPage.centerView.channelIntro).toContainText(
        `This is the start of your direct message history with ${otherUser.username}.`,
    );
    await expect(channelsPage.centerView.channelIntro).toContainText(
        'Messages and files shared here are not shown to anyone else.',
    );
}
