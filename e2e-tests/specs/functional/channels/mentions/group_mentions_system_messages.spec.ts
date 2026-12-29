// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import {expect, test} from '@mattermost/playwright-lib';

import {enableGroupMention, setRolePermission, setupLdapGroups, uniqueGroupMentionName} from './group_mentions_helpers';

/**
 * @objective Verify a system message offers to add group members who are in the team but not in the channel.
 *
 * @precondition
 * A licensed server with an LDAP directory.
 */
test(
    'MM-T2456 - Group Mentions when group members are in the team but not in the channel',
    {tag: '@group_mentions'},
    async ({pw}) => {
        const {adminClient, team, user, userClient} = await pw.initSetup();
        const [board] = await setupLdapGroups(pw, adminClient, team, ['board']);
        const groupName = uniqueGroupMentionName(pw);

        // # Enable group mention with the group name
        await enableGroupMention(adminClient, board.group, groupName);

        // # Create a channel as a regular user and visit it
        const channel = await userClient.createChannel(
            pw.random.channel({teamId: team.id, name: 'group-mention', displayName: 'Group Mentions', unique: true}),
        );
        const {channelsPage} = await pw.testBrowser.login(user);
        await channelsPage.goto(team.name, channel.name);
        await channelsPage.toBeVisible();

        // # Submit a post containing the group mention
        await channelsPage.postMessage(`@${groupName} `);

        // * A system message says the group members were not notified and offers to add them
        const post = await channelsPage.getLastPost();
        await expect(post.container).toContainText(
            `@${board.user.username} did not get notified by this mention because they are not in the channel. Would you like to add them to the channel? They will have access to all message history.`,
        );
        await expect(post.container.locator('a.PostBody_addChannelMemberLink')).toBeVisible();
    },
);

/**
 * @objective Verify a system message says the group has no members on the team when its members are neither in the team nor the channel.
 *
 * @precondition
 * A licensed server with an LDAP directory.
 */
test(
    'MM-T2457 - Group Mentions when group members are not in the team and the channel',
    {tag: '@group_mentions'},
    async ({pw}) => {
        const {adminClient, team} = await pw.initSetup();
        const [board] = await setupLdapGroups(pw, adminClient, team, ['board']);
        const groupName = uniqueGroupMentionName(pw);

        // # Enable group mention with the group name
        await enableGroupMention(adminClient, board.group, groupName);

        // # Create a new team and channel with a regular user in it
        const otherTeam = await adminClient.createTeam(await pw.random.team('team', 'Test NoMember'));
        const channel = await adminClient.createChannel(
            pw.random.channel({
                teamId: otherTeam.id,
                name: 'group-mention',
                displayName: 'Group Mentions',
                unique: true,
            }),
        );
        const user = await pw.createNewUserProfile(adminClient, {prefix: 'member'});
        await adminClient.addToTeam(otherTeam.id, user.id);
        await adminClient.addToChannel(user.id, channel.id);

        const {channelsPage} = await pw.testBrowser.login(user);
        await channelsPage.goto(otherTeam.name, channel.name);
        await channelsPage.toBeVisible();

        // # Submit a post containing the group mention
        await channelsPage.postMessage(`@${groupName} `);

        // * A system message says there are no members of the group on this team and the mention is not highlighted
        const post = await channelsPage.getLastPost();
        await expect(post.container).toContainText(`@${groupName} has no members on this team`);
        await expect(post.container.locator('.mention--highlight')).toHaveCount(0);
    },
);

/**
 * @objective Verify a guest gets no option to add group members to the channel when they are not in it.
 *
 * @precondition
 * A licensed server with an LDAP directory.
 */
test(
    'MM-T2458 - Group Mentions when group members are not in the channel as a Guest User',
    {tag: '@group_mentions'},
    async ({pw}) => {
        const {adminClient, team} = await pw.initSetup();
        const [board] = await setupLdapGroups(pw, adminClient, team, ['board']);
        const groupName = uniqueGroupMentionName(pw);

        // # Enable group mention with the group name and enable group mentions for guests
        await enableGroupMention(adminClient, board.group, groupName);
        await setRolePermission(adminClient, 'channel_guest', 'use_group_mentions', true);

        // # Create a channel with a guest user and visit it
        const channel = await adminClient.createChannel(
            pw.random.channel({teamId: team.id, name: 'group-mention', displayName: 'Group Mentions', unique: true}),
        );
        const guest = await pw.createNewUserProfile(adminClient, {prefix: 'guest'});
        await adminClient.addToTeam(team.id, guest.id);
        await adminClient.addToChannel(guest.id, channel.id);
        await adminClient.demoteUserToGuest(guest.id);

        const {channelsPage} = await pw.testBrowser.login(guest);
        await channelsPage.goto(team.name, channel.name);
        await channelsPage.toBeVisible();

        // # Submit a post containing the group mention
        await channelsPage.postMessage(`@${groupName} `);

        // * A system message says the members were not notified, without an option to add them
        const post = await channelsPage.getLastPost();
        await expect(post.container).toContainText(
            `@${board.user.username} did not get notified by this mention because they are not in the channel.`,
        );
        await expect(post.container.locator('a.PostBody_addChannelMemberLink')).toHaveCount(0);
    },
);

/**
 * @objective Verify a member gets no option to add group members to the channel when Manage Members is disabled for the channel.
 *
 * @precondition
 * A licensed server with an LDAP directory.
 */
test(
    'MM-T2459 - Group Mentions when group members are not in the channel when Manage Members is disabled',
    {tag: '@group_mentions'},
    async ({pw}) => {
        const {adminClient, team, user} = await pw.initSetup();
        const [board] = await setupLdapGroups(pw, adminClient, team, ['board']);
        const groupName = uniqueGroupMentionName(pw);

        // # Enable group mention with the group name
        await enableGroupMention(adminClient, board.group, groupName);

        // # Create a channel and disable the Manage Members permission for its members
        const channel = await adminClient.createChannel(
            pw.random.channel({teamId: team.id, name: 'group-mention', displayName: 'Group Mentions', unique: true}),
        );
        await adminClient.patchChannelModerations(channel.id, [{name: 'manage_members', roles: {members: false}}]);

        // # Add the regular user to the channel and visit it
        await adminClient.addToChannel(user.id, channel.id);
        const {channelsPage} = await pw.testBrowser.login(user);
        await channelsPage.goto(team.name, channel.name);
        await channelsPage.toBeVisible();

        // # Submit a post containing the group mention
        await channelsPage.postMessage(`@${groupName} `);

        // * A system message says the members were not notified, without an option to add them
        const post = await channelsPage.getLastPost();
        await expect(post.container).toContainText(
            `@${board.user.username} did not get notified by this mention because they are not in the channel.`,
        );
        await expect(post.container.locator('a.PostBody_addChannelMemberLink')).toHaveCount(0);
    },
);
