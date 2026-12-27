// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import type {Channel} from '@mattermost/types/channels';
import type {Team} from '@mattermost/types/teams';
import type {UserProfile} from '@mattermost/types/users';

import {expect, test} from '@mattermost/playwright-lib';
import type {ChannelsPage, PlaywrightClient4, PlaywrightExtended} from '@mattermost/playwright-lib';

/**
 * @objective Verify Ctrl+K lists the current team's unread channels, with the mention badge on channels that mention the user.
 */
test(
    'MM-T1241 lists unread channels and mention badges in Find Channels',
    {tag: '@keyboard_shortcuts'},
    async ({pw}) => {
        const {adminClient, user} = await pw.initSetup();
        const [other] = await adminClient.createUsers(
            (await adminClient.createTeam(await pw.random.team('home', 'Home', 'O', true))).id,
            1,
            'reader',
        );
        const first = await createTeamChannels(pw, adminClient, 'ta', [user, other]);
        const second = await createTeamChannels(pw, adminClient, 'tb', [user, other]);

        // # Post in each channel. The channel whose index matches the team has no mention.
        for (const [teamIndex, group] of [first, second].entries()) {
            for (const [channelIndex, channel] of group.channels.entries()) {
                const message = teamIndex === channelIndex ? 'without mention' : `mention @${other.username}`;
                await adminClient.createPost({channel_id: channel.id, user_id: user.id, message});
            }
        }

        // # Open Find Channels on the second team as the mentioned user
        const {channelsPage, page} = await pw.testBrowser.login(other);
        await channelsPage.goto(second.team.name, 'off-topic');
        await channelsPage.toBeVisible();
        await page.keyboard.press('ControlOrMeta+K');
        await channelsPage.findChannelsModal.toBeVisible();

        const newest = second.channels[2];
        const middle = second.channels[1];
        const oldest = second.channels[0];

        // * Verify recency order. A mention channel's badge is the unread post plus the mention.
        await expectSelectedUnread(channelsPage, newest.name, true);
        await page.keyboard.press('ArrowDown');
        await expectSelectedUnread(channelsPage, middle.name, false);
        await page.keyboard.press('ArrowDown');
        await expectSelectedUnread(channelsPage, oldest.name, true);

        // # Filter to the channel that had no mention
        await page.keyboard.press('ArrowDown');
        await channelsPage.findChannelsModal.input.fill(middle.display_name);

        // * Verify that channel is still offered
        await expect(channelsPage.findChannelsModal.getResult(middle.name)).toBeVisible();
    },
);

/**
 * @objective Verify Ctrl+K focuses the input and lists every unread channel.
 */
test(
    'MM-T3002 focuses the Find Channels input and lists unread channels',
    {tag: '@keyboard_shortcuts'},
    async ({pw}) => {
        const {adminClient, user} = await pw.initSetup();
        const [other] = await adminClient.createUsers(
            (await adminClient.createTeam(await pw.random.team('home', 'Home', 'O', true))).id,
            1,
            'writer',
        );
        const {team, channels} = await createTeamChannels(pw, adminClient, 'unread', [user, other]);

        // # Have the other user post in each channel
        for (const channel of channels) {
            await adminClient.createPost({
                channel_id: channel.id,
                user_id: other.id,
                message: `Message on the ${channel.display_name}`,
            });
        }

        // # Open Find Channels from Off-Topic
        const {channelsPage, page} = await pw.testBrowser.login(user);
        await channelsPage.goto(team.name, 'off-topic');
        await channelsPage.toBeVisible();
        await page.keyboard.press('ControlOrMeta+K');

        // * Verify the switcher is open, the input is focused, and every unread channel is listed
        await channelsPage.findChannelsModal.toBeVisible();
        await expect(channelsPage.findChannelsModal.input).toBeFocused();
        for (const channel of channels) {
            await expect(channelsPage.findChannelsModal.container.getByText(channel.display_name)).toBeVisible();
        }
    },
);

async function createTeamChannels(
    pw: PlaywrightExtended,
    adminClient: PlaywrightClient4,
    prefix: string,
    users: UserProfile[],
): Promise<{team: Team; channels: Channel[]}> {
    const team = await adminClient.createTeam(await pw.random.team(prefix, prefix, 'O', true));
    const channels: Channel[] = [];
    for (const member of users) {
        await adminClient.addToTeam(team.id, member.id);
    }
    for (let index = 0; index < 3; index++) {
        const channel = await adminClient.createPublicChannel(team.id, `${prefix}c${index}`);
        for (const member of users) {
            await adminClient.addToChannel(member.id, channel.id);
        }
        channels.push(channel);
    }
    return {team, channels};
}

async function expectSelectedUnread(channelsPage: ChannelsPage, channelName: string, hasMention: boolean) {
    const option = channelsPage.findChannelsModal.getResult(channelName);
    await expect(option).toHaveClass(/suggestion--selected/);
    // Every unread channel shows its unread count. A mention adds one on top of that post.
    const badge = option.locator('.badge');
    await expect(badge).toHaveText(hasMention ? '2' : '1');
}
