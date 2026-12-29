// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import {expect, test} from '@mattermost/playwright-lib';

import {
    enableGroupMention,
    setupLdapGroups,
    uniqueGroupMentionName,
    expectGroupSuggestion,
} from './group_mentions_helpers';

/**
 * @objective Verify a mention of an unlinked group is neither autocompleted nor highlighted.
 *
 * @precondition
 * A licensed server with an LDAP directory.
 */
test('MM-T2447 - Group Mentions when group was unlinked', {tag: '@group_mentions'}, async ({pw}) => {
    const {adminClient, team, user, userClient} = await pw.initSetup();
    const [board] = await setupLdapGroups(pw, adminClient, team, ['board']);
    const groupName = uniqueGroupMentionName(pw);

    // # Enable group mention with the group name, then unlink the group
    await enableGroupMention(adminClient, board.group, groupName);
    await adminClient.unlinkLdapGroup(board.group.remote_id!);

    // # Create a channel as a regular user and visit it
    const channel = await userClient.createChannel(
        pw.random.channel({teamId: team.id, name: 'group-mention', displayName: 'Group Mentions', unique: true}),
    );
    const {channelsPage} = await pw.testBrowser.login(user);
    await channelsPage.goto(team.name, channel.name);
    await channelsPage.toBeVisible();

    // # Type the group name
    await channelsPage.centerView.postCreate.input.fill(`@${groupName}`);

    // * The autocomplete is not displayed
    await expect(channelsPage.centerView.postCreate.suggestionList).toHaveCount(0);

    // # Submit a post containing the group mention
    await channelsPage.centerView.postCreate.input.fill('');
    await channelsPage.postMessage(`@${groupName} `);

    // * No system message is shown and the mention is not highlighted
    const post = await channelsPage.getLastPost();
    await expect(post.container).toContainText(`@${groupName}`);
    await expect(post.container.locator('.mention--highlight')).toHaveCount(0);
});

/**
 * @objective Verify group mentions autocomplete and render as group mention links in a direct message.
 *
 * @precondition
 * A licensed server with an LDAP directory.
 */
test('MM-T2460 - Group Mentions when used in Direct Message', {tag: '@group_mentions'}, async ({pw}) => {
    const {adminClient, team, user} = await pw.initSetup();
    const [board] = await setupLdapGroups(pw, adminClient, team, ['board']);
    const groupName = uniqueGroupMentionName(pw);

    // # Enable group mention with the group name
    await enableGroupMention(adminClient, board.group, groupName);

    // # Open a direct message with another user
    await adminClient.createDirectChannel([user.id, board.user.id]);
    const {channelsPage} = await pw.testBrowser.login(user);
    await channelsPage.goto(team.name, `@${board.user.username}`);
    await channelsPage.toBeVisible();

    // # Type the group name
    // * The autocomplete displays the group
    await expectGroupSuggestion(channelsPage, groupName);

    // # Submit a post containing the group mention
    await channelsPage.postMessage(`@${groupName} `);

    // * The mention is a group mention link and is not highlighted
    const post = await channelsPage.getLastPost();
    await expect(post.container).toContainText(`@${groupName}`);
    await expect(post.container.locator('.mention--highlight')).toHaveCount(0);
    await expect(post.container.locator('.group-mention-link')).toBeVisible();
});

/**
 * @objective Verify group mentions autocomplete and render as group mention links in a group message.
 *
 * @precondition
 * A licensed server with an LDAP directory.
 */
test('MM-T2461 - Group Mentions when used in Group Message', {tag: '@group_mentions'}, async ({pw}) => {
    const {adminClient, team, user} = await pw.initSetup();
    const [board, developers] = await setupLdapGroups(pw, adminClient, team, ['board', 'developers']);
    const groupName = uniqueGroupMentionName(pw);

    // # Enable group mention with the group name
    await enableGroupMention(adminClient, board.group, groupName);

    // # Open a group message with two other users
    const groupChannel = await adminClient.createGroupChannel([user.id, board.user.id, developers.user.id]);
    const {channelsPage} = await pw.testBrowser.login(user);
    await channelsPage.gotoMessage(team.name, groupChannel.name);
    await channelsPage.toBeVisible();

    // # Type the group name
    // * The autocomplete displays the group
    await expectGroupSuggestion(channelsPage, groupName);

    // # Submit a post containing the group mention
    await channelsPage.postMessage(`@${groupName} `);

    // * The mention is a group mention link and is not highlighted
    const post = await channelsPage.getLastPost();
    await expect(post.container).toContainText(`@${groupName}`);
    await expect(post.container.locator('.mention--highlight')).toHaveCount(0);
    await expect(post.container.locator('.group-mention-link')).toBeVisible();
});

/**
 * @objective Verify a group mention can be posted in a group-synced private channel.
 *
 * @precondition
 * A licensed server with an LDAP directory.
 */
test('MM-T2443 - Group Mentions when Channel is Group Synced', {tag: '@group_mentions'}, async ({pw}) => {
    const {adminClient, team} = await pw.initSetup();
    const [board, developers] = await setupLdapGroups(pw, adminClient, team, ['board', 'developers']);
    const groupName = uniqueGroupMentionName(pw);
    const groupName2 = `developers_test_case_${pw.random.id()}`.toLowerCase();

    // # Enable group mention for both groups
    await enableGroupMention(adminClient, board.group, groupName);
    await enableGroupMention(adminClient, developers.group, groupName2);

    // # Create a channel, link the board group to it (auto-add puts the board user in), and make it private and group-synced
    const channel = await adminClient.createChannel(
        pw.random.channel({teamId: team.id, name: 'group-mention-2', displayName: 'Group Mentions 2', unique: true}),
    );
    await adminClient.linkGroupSyncable(board.group.id, channel.id, 'channel', {auto_add: true});

    // * The board user is added to the channel by the group link, so wait for it instead of adding them twice
    await expect(async () => {
        await adminClient.getChannelMember(channel.id, board.user.id);
    }).toPass({timeout: pw.duration.half_min});
    await adminClient.patchChannel(channel.id, {group_constrained: true, type: 'P'});

    // # Log in as the board user and visit the channel
    const {channelsPage} = await pw.testBrowser.login({
        username: board.ldapUser.username,
        password: board.ldapUser.password,
    } as typeof board.user);
    await channelsPage.goto(team.name, channel.name);
    await channelsPage.toBeVisible();

    // # Submit a post mentioning the developers group
    await channelsPage.postMessage(`@${groupName2} `);

    // * The post is displayed with the mention text
    const post = await channelsPage.getLastPost();
    await expect(post.container).toContainText(`@${groupName2}`);
});
