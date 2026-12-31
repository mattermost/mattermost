// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import {expect, test} from '@mattermost/playwright-lib';

import {runLdapSyncAndWait} from '../../saml/ldap_sync_wait';
import {createLinkedLdapGroup, provisionLdapUser, requireLdapGroups} from '../ldap_group_helpers';

/**
 * @objective Verify a bot can be invited to, and removed from, a team synced with an LDAP group.
 *
 * @precondition
 * An LDAP directory reachable at the configured LdapSettings.LdapServer/LdapPort and a license that includes LDAP
 * groups.
 */
test(
    'Invite and remove a bot within a group synced team',
    {tag: ['@enterprise', '@ldap', '@ldap_group']},
    async ({pw}) => {
        await requireLdapGroups(pw);
        const {adminClient} = await pw.initSetup();

        // # Create a bot
        const bot = await adminClient.createBot({
            username: `bot${pw.random.id()}`,
            display_name: 'Invite Bot',
            description: 'Bot invited to a group synced team',
        });

        // # Create a team synced with an LDAP group, and sync the directory so the group member joins it
        const {ldapUser, profile} = await provisionLdapUser(pw, 'ldapsynced');
        const {group} = await createLinkedLdapGroup(pw, adminClient, [ldapUser.username], 'synced');
        const team = await pw.createNewTeam(adminClient);
        await adminClient.linkGroupSyncable(group.id, team.id, 'team', {auto_add: true});
        await adminClient.patchTeam({id: team.id, group_constrained: true});
        await runLdapSyncAndWait(adminClient);
        await expect(async () => {
            const member = await adminClient.getTeamMember(team.id, profile.id);
            expect(member.team_id).toBe(team.id);
        }).toPass();
        await adminClient.updateTeamMemberSchemeRoles(team.id, profile.id, true, true);

        // # Log in as the group synced user and open the invite dialog of the team
        const {channelsPage} = await pw.testBrowser.login(profile);
        await channelsPage.goto(team.name, 'town-square');
        await channelsPage.toBeVisible();
        await channelsPage.sidebarLeft.teamMenuButton.click();
        await channelsPage.teamMenu.clickInvitePeople();
        const inviteModal = await channelsPage.getInvitePeopleModal(team.display_name);
        await inviteModal.toBeVisible();

        // # Type the bot's username and select it
        await inviteModal.inviteInput.click();
        await inviteModal.inviteInput.pressSequentially(bot.username, {delay: 50});
        const botOption = inviteModal.userOption(bot.username);
        await expect(botOption).toHaveCount(1);
        await botOption.click();

        // # Invite the bot
        await inviteModal.submitInvites();

        // * Verify the invitation did not fail: the bot is listed among the successful invites
        const invitedModal = await channelsPage.getMembersInvitedModal(team.display_name);
        await invitedModal.toBeVisible();
        await expect(invitedModal.sentSection).toContainText(`@${bot.username}`);
        await expect(invitedModal.notSentSection).toHaveCount(0);
        await invitedModal.close();
        await expect(invitedModal.container).not.toBeVisible();

        // # Open the team's member list
        await channelsPage.goto(team.name, 'town-square');
        await channelsPage.toBeVisible();
        await channelsPage.sidebarLeft.teamMenuButton.click();
        await channelsPage.teamMenu.clickManageMembers();

        // # Search for the bot and remove it from the team
        // (the member list re-renders while the search settles and closes an open menu, so opening it is retried)
        const {teamMembersModal} = channelsPage;
        await teamMembersModal.searchInput.fill(bot.username);
        await teamMembersModal.removeMemberFromTeam(bot.username);

        // * Verify the bot is no longer listed
        await expect(teamMembersModal.noUsersFound).toBeVisible();
    },
);
