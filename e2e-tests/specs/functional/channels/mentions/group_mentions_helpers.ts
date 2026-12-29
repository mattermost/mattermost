// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import type {Client4} from '@mattermost/client';
import type {Group} from '@mattermost/types/groups';
import type {Team} from '@mattermost/types/teams';
import type {UserProfile} from '@mattermost/types/users';

import {expect} from '@mattermost/playwright-lib';
import type {ChannelsPage, LdapUser, PlaywrightClient4, PlaywrightExtended} from '@mattermost/playwright-lib';

import {runLdapSyncAndWait} from '../../saml/ldap_sync_wait';

export type LdapGroupFixture = {
    /** The Mattermost group linked to the LDAP group. */
    group: Group;
    /** The LDAP directory user that is the only member of the group. */
    ldapUser: LdapUser;
    /** The Mattermost account provisioned for the LDAP user by the sync. */
    user: UserProfile;
};

/**
 * Prepares a licensed server with LDAP for group mention specs: creates one LDAP group per prefix (each with
 * its own LDAP user, provisioned by logging in once), links the groups, syncs, makes sure group mentions are off,
 * and puts the provisioned users into the team's Town Square.
 */
export async function setupLdapGroups(
    pw: PlaywrightExtended,
    adminClient: PlaywrightClient4,
    team: Team,
    prefixes: string[],
): Promise<LdapGroupFixture[]> {
    await pw.ensureLicense();
    await pw.skipIfNoLicense();
    await pw.ensureOpenldap();

    // # Enable guest accounts
    await adminClient.patchConfig({GuestAccountsSettings: {Enable: true}});

    // # Create the LDAP users and groups
    const ldapEntries: Array<{prefix: string; ldapUser: LdapUser; groupName: string}> = [];
    for (const prefix of prefixes) {
        const ldapUser = await pw.createLdapUser(pw.generateLdapUser(prefix));

        // # Provision the Mattermost account by logging in once: the LDAP sync only updates existing accounts
        await pw.makeClient({username: ldapUser.username, password: ldapUser.password}, {useCache: false});
        const groupName = await pw.createLdapGroup([ldapUser.username], prefix);
        ldapEntries.push({prefix, ldapUser, groupName});
    }

    // # Link the LDAP groups
    const groups: Group[] = [];
    for (const {groupName} of ldapEntries) {
        const {groups: ldapGroups} = await adminClient.getLdapGroups(0, 100, {q: groupName});
        const ldapGroup = ldapGroups.find((g) => g.name === groupName);
        if (!ldapGroup) {
            throw new Error(`LDAP group ${groupName} not found`);
        }
        groups.push(await adminClient.linkLdapGroup(ldapGroup.primary_key));
    }

    // # Synchronize users and group memberships
    await runLdapSyncAndWait(adminClient);

    const townSquare = await adminClient.getChannelByName(team.id, 'town-square');
    const fixtures: LdapGroupFixture[] = [];
    for (const [index, {ldapUser}] of ldapEntries.entries()) {
        const user = await adminClient.getUserByUsername(ldapUser.username);

        // # Add the user to the team and Town Square and skip the tutorial
        await adminClient.addToTeam(team.id, user.id);
        await adminClient.addToChannel(user.id, townSquare.id);
        await adminClient.savePreferences(user.id, [
            {user_id: user.id, category: 'tutorial_step', name: user.id, value: '999'},
        ]);

        // # Make sure group mentions start disabled for the group
        await adminClient.patchGroup(groups[index].id, {allow_reference: false});

        fixtures.push({group: groups[index], ldapUser, user});
    }

    return fixtures;
}

/**
 * Enables mentions for a group under a custom mention name.
 */
export async function enableGroupMention(adminClient: Client4, group: Group, mentionName: string) {
    await adminClient.patchGroup(group.id, {allow_reference: true, name: mentionName});
}

/**
 * Adds or removes a permission of a built-in role. Roles are reset before every test.
 */
export async function setRolePermission(adminClient: Client4, roleName: string, permission: string, enabled: boolean) {
    const role = await adminClient.getRoleByName(roleName);
    const permissions = role.permissions.filter((p) => p !== permission);
    if (enabled) {
        permissions.push(permission);
    }
    await adminClient.patchRole(role.id, {permissions});
}

/**
 * Returns a unique group mention name.
 */
export function uniqueGroupMentionName(pw: PlaywrightExtended) {
    return `board_test_case_${pw.random.id()}`.toLowerCase();
}

/** Types `@mentionName` in the message box, verifies it is suggested as a group mention, and clears the box. */
export async function expectGroupSuggestion(channelsPage: ChannelsPage, mentionName: string) {
    await channelsPage.centerView.postCreate.input.fill(`@${mentionName}`);
    const suggestions = channelsPage.centerView.postCreate.suggestionList;
    await expect(suggestions).toBeVisible();
    await expect(suggestions).toContainText('Group Mentions');
    await expect(suggestions).toContainText(mentionName);
    await channelsPage.centerView.postCreate.input.fill('');
}
