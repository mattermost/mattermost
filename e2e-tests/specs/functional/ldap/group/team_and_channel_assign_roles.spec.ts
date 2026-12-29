// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import type {Page} from '@playwright/test';

import {expect, test} from '@mattermost/playwright-lib';
import type {PlaywrightExtended} from '@mattermost/playwright-lib';

import {
    addGroupToSyncable,
    createLinkedLdapGroup,
    gridSearchInput,
    ldapGroupTags,
    provisionLdapUser,
    requireLdapGroups,
} from '../ldap_group_helpers';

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

    const {page} = await pw.testBrowser.login(adminUser);
    return {page, team, channel, board};
}

async function changeRole(page: Page, type: 'team' | 'channel', fromRole: string, toRole: string) {
    // # Wait for the members grid to load
    await expect(page.locator(`#${type}Members .UserGrid_nameRow`).first()).toBeVisible();

    // * Verify the current role is the expected one, then open the role menu
    const currentRole = page.locator(`#${type}_groups`).getByTestId('current-role');
    await currentRole.scrollIntoViewIfNeeded();
    await expect(currentRole).toHaveText(fromRole);
    await currentRole.click();

    // # Change the role
    await page.locator('#role-to-be-menu').getByText(toRole).click();
}

/** Saves the settings, then opens the team or channel again from its list. */
async function saveAndNavigateBackTo(
    page: Page,
    kind: 'teams' | 'channels',
    id: string,
    displayName: string,
    name: string,
) {
    await expect(page.locator('#saveSetting')).toBeEnabled();
    await page.locator('#saveSetting').click();

    // * Verify it redirects to the list
    await expect(page).toHaveURL(new RegExp(`/admin_console/user_management/${kind}`));
    await gridSearchInput(page).fill(displayName);
    await gridSearchInput(page).press('Enter');
    await page.getByTestId(`${name}edit`).click();
    await expect(page).toHaveURL(new RegExp(`/admin_console/user_management/${kind}/${id}`));
}

async function openTeamFromList(page: Page, displayName: string) {
    await page.goto('/admin_console/user_management/teams');
    await gridSearchInput(page).fill(displayName);
    await gridSearchInput(page).press('Enter');
    await page.getByTestId(`${displayName}edit`).click();
}

async function openChannelFromList(page: Page, channelName: string, displayName: string) {
    await page.goto('/admin_console/user_management/channels');
    await gridSearchInput(page).fill(displayName);
    await gridSearchInput(page).press('Enter');
    await page.getByTestId(`${channelName}edit`).click();
}

/**
 * @objective Verify a system admin can map roles to groups from the Team Configuration screen.
 *
 * @precondition
 * An LDAP directory reachable at the configured LdapSettings.LdapServer/LdapPort and a license that includes LDAP
 * groups.
 */
test('System Admin can map roles to groups from Team Configuration screen', {tag: ldapGroupTags}, async ({pw}) => {
    const {page, team, board} = await setup(pw);
    const teamName = team.display_name; // the teams list keys its Edit link by display name

    // # Go to the team configuration page and add the group
    await openTeamFromList(page, team.display_name);
    await addGroupToSyncable(page, '#addGroupsToTeamToggle', board.name);

    // # Change the role from Member to Team Admin, save and open the team again
    await changeRole(page, 'team', 'Member', 'Team Admin');
    await saveAndNavigateBackTo(page, 'teams', team.id, team.display_name, teamName);

    // # Change the role from Team Admin to Member, save and open the team again
    await changeRole(page, 'team', 'Team Admin', 'Member');
    await saveAndNavigateBackTo(page, 'teams', team.id, team.display_name, teamName);

    // * Verify the role shows as Member
    await expect(page.locator('#team_groups').getByTestId('current-role')).toHaveText('Member');

    // # Remove the group
    const groupRow = page.locator('.group-row').filter({hasText: board.name});
    await groupRow.scrollIntoViewIfNeeded();
    await expect(groupRow.locator('.group-name')).toHaveText(board.name);
    await groupRow.locator('.group-actions > a').filter({hasText: 'Remove'}).click();

    // * Verify the group was removed
    await expect(page.locator('#groups-list--body')).toContainText('No groups specified yet');

    // # Save and open the team again
    await saveAndNavigateBackTo(page, 'teams', team.id, team.display_name, teamName);

    // * Verify the group is still removed
    await expect(page.locator('#groups-list--body')).toContainText('No groups specified yet');
});

/**
 * @objective Verify a role changed on the Team Configuration screen is saved and shown after reopening the team.
 *
 * @precondition
 * An LDAP directory reachable at the configured LdapSettings.LdapServer/LdapPort and a license that includes LDAP
 * groups.
 */
test(
    'Add a group and change the role and then save and ensure the role was updated on team configuration page',
    {tag: ldapGroupTags},
    async ({pw}) => {
        const {page, team, board} = await setup(pw);

        // # Go to the team configuration page and add the group
        await openTeamFromList(page, team.display_name);
        await addGroupToSyncable(page, '#addGroupsToTeamToggle', board.name);

        // # Change the role from Member to Team Admin, save and open the team again
        await changeRole(page, 'team', 'Member', 'Team Admin');
        await saveAndNavigateBackTo(page, 'teams', team.id, team.display_name, team.display_name);

        // * Verify the role shows as Team Admin
        await expect(page.locator('#team_groups').getByTestId('current-role')).toHaveText('Team Admin');
    },
);

/**
 * @objective Verify a system admin can map roles to groups from the Channel Configuration screen.
 *
 * @precondition
 * An LDAP directory reachable at the configured LdapSettings.LdapServer/LdapPort and a license that includes LDAP
 * groups.
 */
test('System Admin can map roles to groups from Channel Configuration screen', {tag: ldapGroupTags}, async ({pw}) => {
    const {page, channel, board} = await setup(pw);

    // # Go to the channel configuration page and add the group
    await openChannelFromList(page, channel.name, channel.display_name);
    await addGroupToSyncable(page, '#addGroupsToChannelToggle', board.name);

    // # Change the role from Member to Channel Admin, save and open the channel again
    await changeRole(page, 'channel', 'Member', 'Channel Admin');
    await saveAndNavigateBackTo(page, 'channels', channel.id, channel.display_name, channel.name);

    // # Change the role from Channel Admin to Member, save and open the channel again
    await changeRole(page, 'channel', 'Channel Admin', 'Member');
    await saveAndNavigateBackTo(page, 'channels', channel.id, channel.display_name, channel.name);

    // * Verify the role shows as Member
    await expect(page.locator('#channel_groups').getByTestId('current-role')).toHaveText('Member');
});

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
    {tag: ldapGroupTags},
    async ({pw}) => {
        const {page, channel, board} = await setup(pw);

        // # Go to the channel configuration page and add the group
        await openChannelFromList(page, channel.name, channel.display_name);
        await addGroupToSyncable(page, '#addGroupsToChannelToggle', board.name);

        // # Change the role from Member to Channel Admin, save and open the channel again
        await changeRole(page, 'channel', 'Member', 'Channel Admin');
        await saveAndNavigateBackTo(page, 'channels', channel.id, channel.display_name, channel.name);

        // * Verify the role shows as Channel Admin
        await expect(page.locator('#channel_groups').getByTestId('current-role')).toHaveText('Channel Admin');
    },
);
