// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import type {Locator} from '@playwright/test';

import {expect, test} from '@mattermost/playwright-lib';
import type {ChannelsPage} from '@mattermost/playwright-lib';

import {
    enableGroupMention,
    setRolePermission,
    setupLdapGroups,
    uniqueGroupMentionName,
    expectGroupSuggestion,
} from './group_mentions_helpers';

const permission = 'use_group_mentions';

async function expectNoSuggestions(channelsPage: ChannelsPage, mentionName: string) {
    await channelsPage.centerView.postCreate.input.fill(`@${mentionName}`);
    await expect(channelsPage.centerView.postCreate.suggestionList).toHaveCount(0);
}

async function expectPlainMention(post: Locator, mentionName: string) {
    // * The group mention is shown as plain text: not highlighted and not rendered as a group mention link
    await expect(post).toContainText(`@${mentionName}`);
    await expect(post.locator('.mention--highlight')).toHaveCount(0);
    await expect(post.locator('.group-mention-link')).toHaveCount(0);
}

/**
 * @objective Verify a channel admin can only use a group mention once the permission is granted to channel admins.
 *
 * @precondition
 * A licensed server with an LDAP directory.
 */
test('MM-T2450 - Group Mentions when user is a Channel Admin', {tag: '@group_mentions'}, async ({pw}) => {
    const {adminClient, team, user, userClient} = await pw.initSetup();
    const [board] = await setupLdapGroups(pw, adminClient, team, ['board']);
    const groupName = uniqueGroupMentionName(pw);

    // # Enable group mention with the group name
    await enableGroupMention(adminClient, board.group, groupName);

    // # Disable group mentions for all users and channel admins
    await setRolePermission(adminClient, 'channel_user', permission, false);
    await setRolePermission(adminClient, 'channel_admin', permission, false);

    // # Create a channel as a regular user so they are its channel admin, and visit it
    const channel = await userClient.createChannel(
        pw.random.channel({teamId: team.id, name: 'group-mention', displayName: 'Group Mentions', unique: true}),
    );
    const {channelsPage} = await pw.testBrowser.login(user);
    await channelsPage.goto(team.name, channel.name);
    await channelsPage.toBeVisible();

    // # Type the group name
    // * The autocomplete is not displayed
    await expectNoSuggestions(channelsPage, groupName);

    // # Submit a post containing the group mention
    await channelsPage.centerView.postCreate.input.fill('');
    await channelsPage.postMessage(`@${groupName} hello`);

    // * No system message is shown and the mention is plain text
    const lastPost = await channelsPage.getLastPost();
    await expectPlainMention(lastPost.container, groupName);

    // # Enable group mentions for channel admins and reload
    await setRolePermission(adminClient, 'channel_admin', permission, true);
    await channelsPage.goto(team.name, channel.name);
    await channelsPage.toBeVisible();

    // # Type the group name
    // * The autocomplete displays the group
    await expectGroupSuggestion(channelsPage, groupName);

    // # Submit a post containing the group mention
    await channelsPage.centerView.postCreate.input.fill('');
    await channelsPage.postMessage(`@${groupName} hello`);

    // * A system message says the group members were not notified and offers to add them
    const post = await channelsPage.getLastPost();
    await expect(post.container).toContainText(
        `@${board.user.username} did not get notified by this mention because they are not in the channel. Would you like to add them to the channel? They will have access to all message history.`,
    );
    await expect(post.container.locator('a.PostBody_addChannelMemberLink')).toBeVisible();
});

/**
 * @objective Verify a team admin can only use a group mention once the permission is granted to team admins.
 *
 * @precondition
 * A licensed server with an LDAP directory.
 */
test('MM-T2451 - Group Mentions when user is a Team Admin', {tag: '@group_mentions'}, async ({pw}) => {
    const {adminClient, team, user, userClient} = await pw.initSetup();
    const [board] = await setupLdapGroups(pw, adminClient, team, ['board']);
    const groupName = uniqueGroupMentionName(pw);

    // # Enable group mention with the group name
    await enableGroupMention(adminClient, board.group, groupName);

    // # Disable group mentions for all users, channel admins and team admins
    await setRolePermission(adminClient, 'channel_user', permission, false);
    await setRolePermission(adminClient, 'channel_admin', permission, false);
    await setRolePermission(adminClient, 'team_admin', permission, false);

    // # Create a new team and channel as the regular user so they are its team admin, and visit the channel
    const newTeam = await userClient.createTeam(await pw.random.team('team', 'Test NoMember'));
    const channel = await userClient.createChannel(
        pw.random.channel({teamId: newTeam.id, name: 'group-mention', displayName: 'Group Mentions', unique: true}),
    );
    const {channelsPage} = await pw.testBrowser.login(user);
    await channelsPage.goto(newTeam.name, channel.name);
    await channelsPage.toBeVisible();

    // * The autocomplete is not displayed
    await expectNoSuggestions(channelsPage, groupName);

    // # Submit a post containing the group mention
    await channelsPage.centerView.postCreate.input.fill('');
    await channelsPage.postMessage(`@${groupName} hello`);

    // * No system message is shown and the mention is plain text
    const lastPost = await channelsPage.getLastPost();
    await expectPlainMention(lastPost.container, groupName);

    // # Enable group mentions for team admins and reload
    await setRolePermission(adminClient, 'team_admin', permission, true);
    await channelsPage.goto(newTeam.name, channel.name);
    await channelsPage.toBeVisible();

    // * The autocomplete displays the group
    await expectGroupSuggestion(channelsPage, groupName);

    // # Submit a post containing the group mention
    await channelsPage.centerView.postCreate.input.fill('');
    await channelsPage.postMessage(`@${groupName} hello`);

    // * A system message says the group has no members on this team, and the mention is a link but not highlighted
    const post = await channelsPage.getLastPost();
    await expect(post.container).toContainText(`@${groupName} has no members on this team`);
    await expect(post.container.locator('.mention--highlight')).toHaveCount(0);
    await expect(post.container.locator('.group-mention-link')).toBeVisible();
});

/**
 * @objective Verify a guest can only use a group mention once the permission is granted to guests.
 *
 * @precondition
 * A licensed server with an LDAP directory.
 */
test('MM-T2452 - Group Mentions when user is a Guest User', {tag: '@group_mentions'}, async ({pw}) => {
    const {adminClient, team} = await pw.initSetup();
    const [board] = await setupLdapGroups(pw, adminClient, team, ['board']);
    const groupName = uniqueGroupMentionName(pw);

    // # Enable group mention with the group name and make sure all users and guests lack the permission
    await enableGroupMention(adminClient, board.group, groupName);
    await setRolePermission(adminClient, 'channel_user', permission, false);
    await setRolePermission(adminClient, 'channel_guest', permission, false);

    // # Create a channel with a guest user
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

    // * The autocomplete is not displayed
    await expectNoSuggestions(channelsPage, groupName);

    // # Submit a post containing the group mention
    await channelsPage.centerView.postCreate.input.fill('');
    await channelsPage.postMessage(`@${groupName} hello`);

    // * No system message is shown and the mention is plain text
    const lastPost = await channelsPage.getLastPost();
    await expectPlainMention(lastPost.container, groupName);

    // # Enable group mentions for guests and reload
    await setRolePermission(adminClient, 'channel_guest', permission, true);
    await channelsPage.goto(team.name, channel.name);
    await channelsPage.toBeVisible();

    // * The autocomplete displays the group
    await expectGroupSuggestion(channelsPage, groupName);

    // # Submit a post containing the group mention
    await channelsPage.centerView.postCreate.input.fill('');
    await channelsPage.postMessage(`@${groupName} hello`);

    // * A system message says the members were not notified, without an option to add them
    const post = await channelsPage.getLastPost();
    await expect(post.container).toContainText(
        `@${board.user.username} did not get notified by this mention because they are not in the channel.`,
    );
    await expect(post.container.locator('a.PostBody_addChannelMemberLink')).toHaveCount(0);
});
