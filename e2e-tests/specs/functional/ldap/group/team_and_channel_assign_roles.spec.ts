// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import {expect, test} from '@mattermost/playwright-lib';
import type {PlaywrightExtended, SystemConsolePage} from '@mattermost/playwright-lib';

import {createLinkedLdapGroup, provisionLdapUser, requireLdapGroups} from '../ldap_group_helpers';

async function setup(pw: PlaywrightExtended) {
    await requireLdapGroups(pw);
    const {adminClient, adminUser, team} = await pw.initSetup({
        teamsOptions: {name: 'a-team', displayName: 'A Team', type: 'O', unique: true},
    });
    const channel = await adminClient.createChannel(
        pw.random.channel({teamId: team.id, name: 'a-channel', displayName: 'A Channel', unique: true}),
    );

    // # Create a linked LDAP group
    const {ldapUser} = await provisionLdapUser(pw, 'ldapboard');
    const board = await createLinkedLdapGroup(pw, adminClient, [ldapUser.username], 'board');

    const {systemConsolePage} = await pw.testBrowser.login(adminUser);
    return {systemConsolePage, team, channel, board};
}

async function changeRole(
    {teamChannelConfiguration: config}: SystemConsolePage,
    type: 'team' | 'channel',
    fromRole: string,
    toRole: string,
) {
    // # Wait for the members grid to load
    await expect(config.firstMemberRow(type)).toBeVisible();

    // * Verify the current role is the expected one, then open the role menu
    const currentRole = config.groupRole(type);
    await currentRole.scrollIntoViewIfNeeded();
    await expect(currentRole).toHaveText(fromRole);
    await currentRole.click();

    // # Change the role
    await config.roleMenuItem(toRole).click();
}

/** Saves the settings, then opens the team or channel again from its list. */
async function saveAndNavigateBackTo(
    systemConsolePage: SystemConsolePage,
    kind: 'teams' | 'channels',
    id: string,
    displayName: string,
    name: string,
) {
    const {page, saveButton, teamsList, channelsList} = systemConsolePage;
    await expect(saveButton).toBeEnabled();
    await saveButton.click();

    // * Verify it redirects to the list
    await expect(page).toHaveURL(new RegExp(`/admin_console/user_management/${kind}`));
    if (kind === 'teams') {
        await teamsList.openTeam(displayName, name);
    } else {
        await channelsList.openChannelByEditLink(name, displayName);
    }
    await expect(page).toHaveURL(new RegExp(`/admin_console/user_management/${kind}/${id}`));
}

async function openTeamFromList(systemConsolePage: SystemConsolePage, displayName: string) {
    await systemConsolePage.gotoTeamsList();
    await systemConsolePage.teamsList.openTeam(displayName);
}

async function openChannelFromList(systemConsolePage: SystemConsolePage, channelName: string, displayName: string) {
    await systemConsolePage.gotoChannelsList();
    await systemConsolePage.channelsList.openChannelByEditLink(channelName, displayName);
}

/**
 * @objective Verify a system admin can map roles to groups from the Team Configuration screen.
 *
 * @precondition
 * An LDAP directory reachable at the configured LdapSettings.LdapServer/LdapPort and a license that includes LDAP
 * groups.
 */
test(
    'System Admin can map roles to groups from Team Configuration screen',
    {tag: ['@enterprise', '@ldap', '@ldap_group']},
    async ({pw}) => {
        const {systemConsolePage, team, board} = await setup(pw);
        const teamName = team.display_name; // the teams list keys its Edit link by display name

        // # Go to the team configuration page and add the group
        await openTeamFromList(systemConsolePage, team.display_name);
        await systemConsolePage.teamChannelConfiguration.addGroup('team', board.name);

        // # Change the role from Member to Team Admin, save and open the team again
        await changeRole(systemConsolePage, 'team', 'Member', 'Team Admin');
        await saveAndNavigateBackTo(systemConsolePage, 'teams', team.id, team.display_name, teamName);

        // # Change the role from Team Admin to Member, save and open the team again
        await changeRole(systemConsolePage, 'team', 'Team Admin', 'Member');
        await saveAndNavigateBackTo(systemConsolePage, 'teams', team.id, team.display_name, teamName);

        // * Verify the role shows as Member
        await expect(systemConsolePage.teamChannelConfiguration.groupRole('team')).toHaveText('Member');

        // # Remove the group
        const config = systemConsolePage.teamChannelConfiguration;
        await config.groupRow(board.name).scrollIntoViewIfNeeded();
        await expect(config.groupName(board.name)).toHaveText(board.name);
        await config.removeGroupLink(board.name).click();

        // * Verify the group was removed
        await expect(systemConsolePage.teamChannelConfiguration.groupsListBody).toContainText(
            'No groups specified yet',
        );

        // # Save and open the team again
        await saveAndNavigateBackTo(systemConsolePage, 'teams', team.id, team.display_name, teamName);

        // * Verify the group is still removed
        await expect(systemConsolePage.teamChannelConfiguration.groupsListBody).toContainText(
            'No groups specified yet',
        );
    },
);

/**
 * @objective Verify a role changed on the Team Configuration screen is saved and shown after reopening the team.
 *
 * @precondition
 * An LDAP directory reachable at the configured LdapSettings.LdapServer/LdapPort and a license that includes LDAP
 * groups.
 */
test(
    'Add a group and change the role and then save and ensure the role was updated on team configuration page',
    {tag: ['@enterprise', '@ldap', '@ldap_group']},
    async ({pw}) => {
        const {systemConsolePage, team, board} = await setup(pw);

        // # Go to the team configuration page and add the group
        await openTeamFromList(systemConsolePage, team.display_name);
        await systemConsolePage.teamChannelConfiguration.addGroup('team', board.name);

        // # Change the role from Member to Team Admin, save and open the team again
        await changeRole(systemConsolePage, 'team', 'Member', 'Team Admin');
        await saveAndNavigateBackTo(systemConsolePage, 'teams', team.id, team.display_name, team.display_name);

        // * Verify the role shows as Team Admin
        await expect(systemConsolePage.teamChannelConfiguration.groupRole('team')).toHaveText('Team Admin');
    },
);

/**
 * @objective Verify a system admin can map roles to groups from the Channel Configuration screen.
 *
 * @precondition
 * An LDAP directory reachable at the configured LdapSettings.LdapServer/LdapPort and a license that includes LDAP
 * groups.
 */
test(
    'System Admin can map roles to groups from Channel Configuration screen',
    {tag: ['@enterprise', '@ldap', '@ldap_group']},
    async ({pw}) => {
        const {systemConsolePage, channel, board} = await setup(pw);

        // # Go to the channel configuration page and add the group
        await openChannelFromList(systemConsolePage, channel.name, channel.display_name);
        await systemConsolePage.teamChannelConfiguration.addGroup('channel', board.name);

        // # Change the role from Member to Channel Admin, save and open the channel again
        await changeRole(systemConsolePage, 'channel', 'Member', 'Channel Admin');
        await saveAndNavigateBackTo(systemConsolePage, 'channels', channel.id, channel.display_name, channel.name);

        // # Change the role from Channel Admin to Member, save and open the channel again
        await changeRole(systemConsolePage, 'channel', 'Channel Admin', 'Member');
        await saveAndNavigateBackTo(systemConsolePage, 'channels', channel.id, channel.display_name, channel.name);

        // * Verify the role shows as Member
        await expect(systemConsolePage.teamChannelConfiguration.groupRole('channel')).toHaveText('Member');
    },
);

/**
 * @objective Verify a role changed on the Channel Configuration screen is saved and shown after reopening the
 * channel.
 *
 * @precondition
 * An LDAP directory reachable at the configured LdapSettings.LdapServer/LdapPort and a license that includes LDAP
 * groups.
 */
test(
    'Add a group and change the role and then save and ensure the role was updated on channel configuration page',
    {tag: ['@enterprise', '@ldap', '@ldap_group']},
    async ({pw}) => {
        const {systemConsolePage, channel, board} = await setup(pw);

        // # Go to the channel configuration page and add the group
        await openChannelFromList(systemConsolePage, channel.name, channel.display_name);
        await systemConsolePage.teamChannelConfiguration.addGroup('channel', board.name);

        // # Change the role from Member to Channel Admin, save and open the channel again
        await changeRole(systemConsolePage, 'channel', 'Member', 'Channel Admin');
        await saveAndNavigateBackTo(systemConsolePage, 'channels', channel.id, channel.display_name, channel.name);

        // * Verify the role shows as Channel Admin
        await expect(systemConsolePage.teamChannelConfiguration.groupRole('channel')).toHaveText('Channel Admin');
    },
);
