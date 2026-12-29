// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import {expect, test} from '@mattermost/playwright-lib';

import {
    addSyncableToGroup,
    createLinkedLdapGroup,
    ldapGroupTags,
    provisionLdapUser,
    requireLdapGroups,
} from '../ldap_group_helpers';

/**
 * @objective Verify the team admin and channel admin roles can be set on the teams and channels a group is linked to,
 * from the group page.
 *
 * @precondition
 * An LDAP directory reachable at the configured LdapSettings.LdapServer/LdapPort and a license that includes LDAP
 * groups.
 */
test('MM-T2668 Team admin role can be set and saved', {tag: ldapGroupTags}, async ({pw}) => {
    await requireLdapGroups(pw);
    const {adminClient, adminUser, team} = await pw.initSetup();
    const channel = await adminClient.createChannel(
        pw.random.channel({
            teamId: team.id,
            name: 'group-role-channel',
            displayName: 'Group Role Channel',
            unique: true,
        }),
    );
    const {ldapUser} = await provisionLdapUser(pw, 'ldapdev');
    const developers = await createLinkedLdapGroup(pw, adminClient, [ldapUser.username], 'developers');
    const {page} = await pw.testBrowser.login(adminUser);

    // # Open the page of the group, which has no team or channel yet
    await page.goto(`/admin_console/user_management/groups/${developers.group.id}`);

    // # Add the team, then the channel, to the group
    await addSyncableToGroup(page, 'team', team.display_name);
    await expect(page.locator('#team_and_channel_membership_table')).toContainText(team.display_name);
    await addSyncableToGroup(page, 'channel', channel.display_name);
    await expect(page.locator('#team_and_channel_membership_table')).toContainText(channel.display_name);

    for (const name of [team.display_name, channel.display_name]) {
        const currentRole = page.getByTestId(`${name}_current_role`);

        // * Verify the role defaults to Member
        await currentRole.scrollIntoViewIfNeeded();
        await expect(currentRole).toContainText('Member');

        // # Change the role to the admin role
        // (the option carries no test id, so it is found in the menu of the same table cell)
        await currentRole.click();
        await page.getByRole('cell').filter({has: currentRole}).getByRole('menuitem').getByRole('button').click();

        // * Verify the role changed
        await expect(currentRole).not.toContainText('Member');
    }
});
