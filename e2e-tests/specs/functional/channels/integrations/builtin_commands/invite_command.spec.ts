// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import {expect, test} from '@mattermost/playwright-lib';
import type {ChannelsPage, PlaywrightExtended} from '@mattermost/playwright-lib';

import {createTeamUsers, expectLastPostContains, gotoChannelAs} from './helpers';

async function setup(pw: PlaywrightExtended) {
    const {adminClient, team, user} = await pw.initSetup();
    const group = await createTeamUsers(pw, adminClient, team, 8);
    const channel = await adminClient.createChannel(
        pw.random.channel({teamId: team.id, name: 'channel', displayName: 'channel', unique: true}),
    );
    await adminClient.addToChannel(user.id, channel.id);
    return {adminClient, team, user, group, channel};
}

async function expectHeaderHas(channelsPage: ChannelsPage, usernames: string[]) {
    for (const username of usernames) {
        await expect(channelsPage.centerView.header.container).toContainText(username);
    }
}

/**
 * @objective Verify /invite adds a user to the current channel, rejects deactivated users, and the added user sees
 * the channel with a mention badge and the system message.
 */
test('MM-T658 /invite - current channel', {tag: '@integrations'}, async ({pw}) => {
    const {adminClient, team, user, group, channel} = await setup(pw);
    const userToInvite = group[0];
    const randomUser = await pw.random.user('deactivated');
    const deactivated = await adminClient.createUser(randomUser, '', '');
    await adminClient.updateUserActive(deactivated.id, false);

    const {channelsPage} = await gotoChannelAs(pw, user, team.name, channel.name);

    // # Post /invite for a user who is not in the channel
    await channelsPage.centerView.postMessage(`/invite @${userToInvite.username} `);

    // * The user sees the system message
    await expectLastPostContains(channelsPage, `@${userToInvite.username} added to the channel by you`);

    // # Invite a deactivated user
    await channelsPage.centerView.postMessage(`/invite @${deactivated.username} `);

    // * Deactivated users cannot be invited
    await expectLastPostContains(
        channelsPage,
        `We couldn't find the user ${deactivated.username}. They may have been deactivated by the System Administrator.`,
    );

    // # Log in as the invited user
    const {channelsPage: invitedPage} = await gotoChannelAs(pw, userToInvite, team.name, 'off-topic');

    // * The channel is in the sidebar with a mention badge
    const channelLink = invitedPage.sidebarLeft.container.getByLabel(
        `${channel.display_name.toLowerCase()} public channel 1 mention`,
        {exact: true},
    );
    await expect(channelLink).toBeVisible();
    await channelLink.click();

    // * The invited user sees the system message
    await expectLastPostContains(invitedPage, `You were added to the channel by @${user.username}`);
});

/**
 * @objective Verify /invite works with extra white space before the username when used in a DM or GM.
 */
test('MM-T661 /invite extra white space before @ in DM or GM', {tag: '@integrations'}, async ({pw}) => {
    const {team, user, group, channel} = await setup(pw);
    const [member1, member2, userToInviteGM, userToInviteDM] = group;
    const {channelsPage} = await gotoChannelAs(pw, user, team.name, channel.name);

    // # In a GM use /invite with extra white space before the username
    await channelsPage.centerView.postMessage(`/groupmsg @${member1.username},@${member2.username} `);
    await expectHeaderHas(channelsPage, [member1.username, member2.username]);
    await channelsPage.centerView.postMessage(`/invite        @${userToInviteGM.username} ~${channel.name} `);

    // * The user is added to the channel
    await expectLastPostContains(channelsPage, `${userToInviteGM.username} added to ${channel.name} channel.`);

    // # Open a DM
    await channelsPage.gotoMessage(team.name, `@${userToInviteDM.username}`);
    await expectHeaderHas(channelsPage, [userToInviteDM.username]);

    // # In the DM use /invite with extra white space before the username
    await channelsPage.centerView.postMessage(`/invite        @${userToInviteDM.username} ~${channel.name} `);

    // * The user is added to the channel
    await expectLastPostContains(channelsPage, `${userToInviteDM.username} added to ${channel.name} channel.`);
});

/**
 * @objective Verify /invite can add a user to a channel other than the current one.
 */
test('MM-T659 /invite - other channel', {tag: '@integrations'}, async ({pw}) => {
    const {team, user, group, channel} = await setup(pw);
    const userToInvite = group[0];
    const {channelsPage} = await gotoChannelAs(pw, user, team.name, 'off-topic');

    // # Post /invite @username ~channel from another channel
    await channelsPage.centerView.postMessage(`/invite @${userToInvite.username} ~${channel.name} `);

    // * The user sees the system message
    await expectLastPostContains(channelsPage, `${userToInvite.username} added to ${channel.name} channel.`);

    // # Log in as the invited user
    const {channelsPage: invitedPage} = await gotoChannelAs(pw, userToInvite, team.name, 'off-topic');

    // * The channel is in the sidebar with a mention badge
    const channelLink = invitedPage.sidebarLeft.container.getByLabel(
        `${channel.display_name.toLowerCase()} public channel 1 mention`,
        {exact: true},
    );
    await expect(channelLink).toBeVisible();
    await channelLink.click();

    // * The invited user sees the system message
    await expectLastPostContains(invitedPage, `You were added to the channel by @${user.username}`);
});

/**
 * @objective Verify /invite with a channel name as the user shows an error in DMs and GMs.
 */
test('MM-T660_1 /invite tests when used in DMs and GMs', {tag: '@integrations'}, async ({pw}) => {
    const {team, user, group, channel} = await setup(pw);
    const [member1, member2, userDM] = group;
    const {channelsPage} = await gotoChannelAs(pw, user, team.name, channel.name);
    const error = `We couldn't find the user ${channel.name}. They may have been deactivated by the System Administrator.`;

    // # In a GM use /invite with a channel name instead of a user
    await channelsPage.centerView.postMessage(`/groupmsg @${member1.username},@${member2.username} `);
    await expectHeaderHas(channelsPage, [member1.username, member2.username]);
    await channelsPage.centerView.postMessage(`/invite @${channel.name} `);

    // * An error is shown
    await expectLastPostContains(channelsPage, error);

    // # In a DM do the same
    await channelsPage.gotoMessage(team.name, `@${userDM.username}`);
    await expectHeaderHas(channelsPage, [userDM.username]);
    await channelsPage.centerView.postMessage(`/invite @${channel.name} `);

    // * An error is shown
    await expectLastPostContains(channelsPage, error);
});

/**
 * @objective Verify /invite shows an error when the user is already in the channel, in DMs and GMs.
 */
test('MM-T660_2 /invite tests when used in DMs and GMs', {tag: '@integrations'}, async ({pw}) => {
    const {adminClient, team, user, group, channel} = await setup(pw);
    const [member1, member2, userDM, userToInvite] = group;
    await adminClient.addToChannel(userToInvite.id, channel.id);
    const {channelsPage} = await gotoChannelAs(pw, user, team.name, channel.name);
    const error = `${userToInvite.username} is already in the channel.`;

    // # In a GM invite someone who is already a member of the channel
    await channelsPage.centerView.postMessage(`/groupmsg @${member1.username},@${member2.username} `);
    await expectHeaderHas(channelsPage, [member1.username, member2.username]);
    await channelsPage.centerView.postMessage(`/invite @${userToInvite.username} ~${channel.name} `);

    // * An error is shown
    await expectLastPostContains(channelsPage, error);

    // # In a DM invite someone who is already a member of the channel
    await channelsPage.gotoMessage(team.name, `@${userDM.username}`);
    await expectHeaderHas(channelsPage, [userDM.username]);
    await channelsPage.centerView.postMessage(`/invite @${userToInvite.username} ~${channel.name} `);

    // * An error is shown
    await expectLastPostContains(channelsPage, error);
});

/**
 * @objective Verify /invite to a public channel the inviter is not a member of is denied in DMs and GMs.
 */
test('MM-T660_3 /invite tests when used in DMs and GMs', {tag: '@integrations'}, async ({pw}) => {
    const {team, group, adminClient} = await setup(pw);
    const [userA, userB, userC, userDM, member1, member2] = group;

    // # As the first user create a new public channel
    const channelName = `${userA.username}-channel`;
    await adminClient.createChannel(pw.random.channel({teamId: team.id, name: channelName, displayName: channelName}));

    // # As the second user open a DM
    const {channelsPage} = await gotoChannelAs(pw, userB, team.name, 'off-topic');
    await channelsPage.gotoMessage(team.name, `@${userDM.username}`);
    await expectHeaderHas(channelsPage, [userDM.username]);

    // # In the DM invite the third user to the public channel
    await channelsPage.centerView.postMessage(`/invite @${userC.username} ~${channelName} `);

    // * A permission error is shown
    const error = `You don't have enough permissions to add ${userC.username} in ${channelName}.`;
    await expectLastPostContains(channelsPage, error);

    // # In a GM invite the third user to the public channel
    await channelsPage.centerView.postMessage(`/groupmsg @${member1.username} @${member2.username} `);
    await channelsPage.centerView.postMessage(`/invite @${userC.username} ~${channelName} `);

    // * A permission error is shown
    await expectLastPostContains(channelsPage, error);
});

/**
 * @objective Verify /invite with a channel name typed without the tilde shows an error with a link to the docs.
 */
test('MM-T660_4 /invite tests when used in DMs and GMs', {tag: '@integrations'}, async ({pw}) => {
    const {team, user, group, channel} = await setup(pw);
    const userToInvite = group[0];
    const {channelsPage} = await gotoChannelAs(pw, user, team.name, 'off-topic');

    // # Invite a user to a channel by typing the display name without the tilde
    await channelsPage.centerView.postMessage(`/invite @${userToInvite.username} ${channel.display_name} `);

    // * An error says the channel was not found
    await expectLastPostContains(
        channelsPage,
        `Could not find the channel ${channel.display_name.split(' ')[1]}. Please use the channel handle to identify channels.`,
    );

    // * "channel handle" is a link to the docs
    const lastPost = await channelsPage.getLastPost();
    await expect(lastPost.container.getByRole('link', {name: 'channel handle'}).first()).toHaveAttribute(
        'href',
        'https://docs.mattermost.com/messaging/managing-channels.html#naming-a-channel',
    );
});
