// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import {deleteLdapGroup, expect, test} from '@mattermost/playwright-lib';

import {createLinkedLdapGroup, provisionLdapUser} from '../../ldap/ldap_group_helpers';
import {runLdapSyncAndWait} from '../../saml/ldap_sync_wait';

/**
 * @objective Verify the Add Groups modal of a group-constrained channel lists fewer groups once the parent team is group-constrained.
 *
 * @precondition
 * An LDAP server with at least 2 groups and a license that includes LDAP.
 */
test('limits the listed groups if the parent team is group-constrained', {tag: '@ldap_group'}, async ({pw}) => {
    await pw.ensureLicense();
    await pw.skipIfNoLicense();
    await pw.ensureOpenldap();

    const {adminClient, team} = await pw.initSetup();

    // # Create 3 LDAP groups in the (initially empty) directory and link them
    const {ldapUser, profile} = await provisionLdapUser(pw);
    const linked = [];
    for (let i = 0; i < 3; i++) {
        linked.push(await createLinkedLdapGroup(pw, adminClient, [ldapUser.username]));
    }
    const groups = linked.map(({group}) => group);

    // # Sync the directory so the groups have their members in Mattermost
    await runLdapSyncAndWait(adminClient);

    try {
        // # Make the LDAP user, who belongs to every group, a system admin on the team, since the server removes
        // members outside the linked groups from a group-constrained channel and so would remove a regular admin
        await adminClient.updateUserRoles(profile.id, 'system_user system_admin');
        await adminClient.addToTeam(team.id, profile.id);

        // # Associate one group to the team, link another to the channel (a channel can only be group-constrained with a
        // linked group) and group-constrain the channel
        await adminClient.linkGroupSyncable(groups[0].id, team.id, 'team', {auto_add: true});
        const offTopic = await adminClient.getChannelByName(team.id, 'off-topic');
        await adminClient.addToChannel(profile.id, offTopic.id);
        await adminClient.linkGroupSyncable(groups[1].id, offTopic.id, 'channel', {auto_add: true});
        await adminClient.patchChannel(offTopic.id, {group_constrained: true});

        const {channelsPage, page} = await pw.testBrowser.login({...profile, password: ldapUser.password});
        await channelsPage.goto(team.name, 'off-topic');

        // * The channel is shown
        await expect(channelsPage.centerView.header.container).toBeVisible();

        const openAddGroupsModal = async () => {
            await channelsPage.centerView.header.openChannelMenu();
            await page.locator('#channelAddGroups').click();
            await expect(page.locator('#addGroupsToChannelModal')).toBeVisible();
        };

        // # Open the Add Groups modal
        await openAddGroupsModal();

        // * The groups not yet linked to the channel are listed, including the team's group and the unlinked one
        const rows = page.locator('#addGroupsToChannelModal .more-modal__row');
        await expect.poll(() => rows.count()).toBeGreaterThanOrEqual(2);
        const beforeCount = await rows.count();

        // # Group-constrain the parent team and open the modal again
        await adminClient.patchTeam({id: team.id, group_constrained: true});
        await channelsPage.goto(team.name, 'off-topic');
        await expect(channelsPage.centerView.header.container).toBeVisible();
        await openAddGroupsModal();

        // * Only the team's group is listed, instead of every linked group that is not yet on the channel
        await expect(rows).toHaveCount(1);
        await expect(rows).toContainText(linked[0].name);
        expect(beforeCount).toBeGreaterThan(1);
    } finally {
        for (const group of groups) {
            await adminClient.unlinkLdapGroup(group.remote_id!);
        }
        for (const {name} of linked) {
            await deleteLdapGroup(name);
        }
    }
});
