// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import {expect, permissionCheckboxIds, test} from '@mattermost/playwright-lib';
import type {PlaywrightExtended, SystemConsolePage} from '@mattermost/playwright-lib';

import {createLinkedLdapGroup, provisionLdapUser, requireLdapGroups} from './ldap_group_helpers';

async function setup(pw: PlaywrightExtended) {
    await requireLdapGroups(pw);
    const {adminClient, adminUser, user, userClient, team} = await pw.initSetup();

    // # Create a test channel and make sure the admin is part of the team
    await adminClient.addToTeam(team.id, adminUser.id);
    const channel = await adminClient.createChannel(
        pw.random.channel({
            teamId: team.id,
            name: 'ldap-group-sync-automated-tests',
            displayName: 'ldap-group-sync-automated-tests',
            unique: true,
        }),
    );

    return {adminClient, adminUser, user, userClient, team, channel};
}

async function createTwoLinkedGroups(pw: PlaywrightExtended, adminClient: Parameters<typeof createLinkedLdapGroup>[1]) {
    const {ldapUser: boardMember} = await provisionLdapUser(pw, 'ldapboard');
    const {ldapUser: developer} = await provisionLdapUser(pw, 'ldapdev');
    const board = await createLinkedLdapGroup(pw, adminClient, [boardMember.username], 'board');
    const developers = await createLinkedLdapGroup(pw, adminClient, [developer.username], 'developers');
    return {board, developers};
}

async function gotoChannelConfiguration(systemConsolePage: SystemConsolePage, channelId: string) {
    await systemConsolePage.gotoChannelConfiguration(channelId);
    await expect(systemConsolePage.header.title).toContainText('Channel Configuration');
}

async function gotoTeamConfiguration(systemConsolePage: SystemConsolePage, teamId: string) {
    await systemConsolePage.teams.goto(teamId);
    await expect(systemConsolePage.header.title).toContainText('Team Configuration');
}

async function expectChannelPrivacy(
    {teamChannelConfiguration: config}: SystemConsolePage,
    privacy: 'public' | 'private',
) {
    await expect(config.allowAllToggleLabel).toBeVisible();
    await expect(config.publicButton).toHaveAttribute('aria-pressed', String(privacy === 'public'));
    await expect(config.privateButton).toHaveAttribute('aria-pressed', String(privacy === 'private'));
}

/** Saves the channel/team configuration page, confirming the privacy change dialog if it appears. */
async function saveAndConfirm({saveButton, confirmModal}: SystemConsolePage) {
    await expect(saveButton).toBeEnabled();
    await saveButton.click();
    await confirmModal.confirmButton.click();
}

/**
 * @objective Verify a group linked to a channel can be removed from the Channel Configuration page.
 *
 * @precondition
 * An LDAP directory reachable at the configured LdapSettings.LdapServer/LdapPort and a license that includes LDAP
 * groups.
 */
test(
    'MM-T1537 - Sync Group Removal from Channel Configuration Page',
    {tag: ['@enterprise', '@ldap', '@ldap_group']},
    async ({pw}) => {
        const {adminClient, adminUser, channel} = await setup(pw);
        const {board, developers} = await createTwoLinkedGroups(pw, adminClient);
        const {systemConsolePage} = await pw.testBrowser.login(adminUser);
        const {teamChannelConfiguration: config, saveButton, header} = systemConsolePage;

        // # Link the two groups to the channel
        await gotoChannelConfiguration(systemConsolePage, channel.id);
        await config.addGroup('channel', board.name);
        await config.addGroup('channel', developers.name);

        // # Save the settings
        await expect(saveButton).toBeEnabled();
        await saveButton.click();
        await expect(header.title).toContainText('Mattermost Channels');

        // # Go back to the channel configuration page and remove the board group
        await gotoChannelConfiguration(systemConsolePage, channel.id);
        await config.groupRow(board.name).scrollIntoViewIfNeeded();
        await expect(config.groupName(board.name)).toHaveText(board.name);
        await config.removeGroupLink(board.name).click();

        // # Save the settings
        await expect(saveButton).toBeEnabled();
        await saveButton.click();
        await expect(header.title).toContainText('Mattermost Channels');

        // # Go back to the channel configuration page
        await gotoChannelConfiguration(systemConsolePage, channel.id);

        // * Verify only the other group is left
        await expect(config.groupRows).toHaveCount(1);
        await expect(config.groupNames).toHaveText(developers.name);
    },
);

/**
 * @objective Verify removing a group from a synced team on the group page asks for confirmation and removes the
 * team link.
 *
 * @precondition
 * An LDAP directory reachable at the configured LdapSettings.LdapServer/LdapPort and a license that includes LDAP
 * groups.
 */
test(
    "MM-T2618 - Team Configuration Page: Group removal User removed from sync'ed team",
    {tag: ['@enterprise', '@ldap', '@ldap_group']},
    async ({pw}) => {
        const {adminClient, adminUser, team} = await setup(pw);
        const {board} = await createTwoLinkedGroups(pw, adminClient);
        const {systemConsolePage} = await pw.testBrowser.login(adminUser);
        const {teamChannelConfiguration: config, saveButton, confirmModal, groupDetail, header} = systemConsolePage;

        // # Go to the team configuration page and turn on sync group members
        await gotoTeamConfiguration(systemConsolePage, team.id);
        await config.syncGroupSwitch.set(true);

        // # Add the board group to the team
        await config.addGroup('team', board.name);

        // # Save the settings and accept the confirmation
        await expect(saveButton).toBeEnabled();
        await saveButton.click();
        await confirmModal.confirmButton.click();
        await expect(header.title).toContainText('Mattermost Teams');

        // # Go to the board group page and remove the team
        await systemConsolePage.gotoGroup(board.group.id);
        await groupDetail.removeSyncableLink(team.display_name).click();

        // * Verify the confirmation explains the consequence
        await expect(confirmModal.body).toHaveText(
            `Removing this membership will prevent future users in this group from being added to the ${team.display_name} team.`,
        );

        // # Accept the confirmation and save
        await confirmModal.confirmButton.click();
        await saveButton.click();
        await expect(saveButton).toBeDisabled();
        await expect(saveButton).not.toHaveText(/saving/i);

        // * Verify the team is no longer linked to the group
        await expect
            .poll(async () => {
                const links = (await adminClient.getGroupSyncables(board.group.id, 'team')) as unknown as Array<{
                    team_id: string;
                }>;
                return links.some((link) => link.team_id === team.id);
            })
            .toBe(false);
    },
);

/**
 * @objective Verify the team list shows "Anyone Can Join" or "Invite Only" in its Management column.
 *
 * @precondition
 * An LDAP directory reachable at the configured LdapSettings.LdapServer/LdapPort and a license that includes LDAP
 * groups.
 */
test('MM-T2621 - Team List Management Column', {tag: ['@enterprise', '@ldap', '@ldap_group']}, async ({pw}) => {
    const {adminClient, adminUser, team} = await setup(pw);
    const {systemConsolePage} = await pw.testBrowser.login(adminUser);
    const {teamChannelConfiguration: config, saveButton, header, teamsList} = systemConsolePage;

    // # Make the team joinable by anyone
    await gotoTeamConfiguration(systemConsolePage, team.id);
    await config.allowAllToggleSwitch.scrollIntoViewIfNeeded();
    await config.allowAllToggleSwitch.click();
    await expect(saveButton).toBeEnabled();
    await saveButton.click();
    await expect(header.title).toContainText('Mattermost Teams');

    // # Create another team, which stays invite only
    const team2 = await pw.createNewTeam(adminClient);

    // # Search for the first team in the team list
    await systemConsolePage.gotoTeamsList();
    await teamsList.search(team.display_name);

    // * Verify it shows Anyone Can Join
    await expect(teamsList.managementCell(team.name)).toHaveText('Anyone Can Join');

    // # Search for the second team
    await teamsList.search(team2.display_name);

    // * Verify it shows Invite Only
    await expect(teamsList.managementCell(team2.name)).toHaveText('Invite Only');
});

/**
 * @objective Verify the channel privacy toggle on the Channel Configuration page is only applied when saved, and a
 * private channel can still be found in the channel directory by an admin.
 *
 * @precondition
 * An LDAP directory reachable at the configured LdapSettings.LdapServer/LdapPort and a license that includes LDAP
 * groups.
 */
test('MM-T2628 - List of Channels', {tag: ['@enterprise', '@ldap', '@ldap_group']}, async ({pw}) => {
    const {adminUser, channel, team} = await setup(pw);
    const {systemConsolePage, channelsPage} = await pw.testBrowser.login(adminUser);
    const {teamChannelConfiguration: config} = systemConsolePage;

    // # Make the channel private, then cancel
    await gotoChannelConfiguration(systemConsolePage, channel.id);
    await config.pressChannelPrivacyToggle('private');
    await config.cancelButton.click();
    await systemConsolePage.confirmModal.confirmButton.click();
    await gotoChannelConfiguration(systemConsolePage, channel.id);

    // * Verify the channel is still public
    await expectChannelPrivacy(systemConsolePage, 'public');

    // # Make the channel private and save
    await config.pressChannelPrivacyToggle('private');
    await saveAndConfirm(systemConsolePage);

    // # Visit the channel configuration page again
    await gotoChannelConfiguration(systemConsolePage, channel.id);

    // * Verify the channel is private
    await expectChannelPrivacy(systemConsolePage, 'private');

    // # Go to the team and look for the channel in the channel directory
    await channelsPage.goto(team.name);
    const browseChannelsModal = await channelsPage.openBrowseChannelsModal();
    await browseChannelsModal.fillSearchInput(channel.display_name);

    // * Verify the private channel is still listed
    await expect(browseChannelsModal.channelText(channel.display_name)).toBeVisible();
});

/**
 * @objective Verify a private channel can be converted to public from the Channel Configuration page, and a system
 * message announces it.
 *
 * @precondition
 * An LDAP directory reachable at the configured LdapSettings.LdapServer/LdapPort and a license that includes LDAP
 * groups.
 */
test('MM-T2629 - Private to public - More....', {tag: ['@enterprise', '@ldap', '@ldap_group']}, async ({pw}) => {
    const {adminClient, adminUser, team} = await setup(pw);
    const privateChannel = await adminClient.createChannel(
        pw.random.channel({
            teamId: team.id,
            name: 'private-channel-test',
            displayName: 'Private channel',
            type: 'P',
            unique: true,
        }),
    );
    const {systemConsolePage, channelsPage} = await pw.testBrowser.login(adminUser);
    const {teamChannelConfiguration: config, header} = systemConsolePage;

    // # Make the channel public, then cancel
    await gotoChannelConfiguration(systemConsolePage, privateChannel.id);
    await config.pressChannelPrivacyToggle('public');
    await config.cancelButton.click();
    await systemConsolePage.confirmModal.confirmButton.click();
    await expect(header.title).toContainText('Mattermost Channels');

    // # Reload the channel configuration page
    await gotoChannelConfiguration(systemConsolePage, privateChannel.id);

    // * Verify the channel is still private
    await expectChannelPrivacy(systemConsolePage, 'private');

    // # Make the channel public and save
    await config.pressChannelPrivacyToggle('public');
    await saveAndConfirm(systemConsolePage);
    await expect(header.title).toContainText('Mattermost Channels');

    // # Reload the channel configuration page
    await gotoChannelConfiguration(systemConsolePage, privateChannel.id);

    // * Verify the channel is public
    await expectChannelPrivacy(systemConsolePage, 'public');

    // # Visit the channel
    await channelsPage.goto(team.name, privateChannel.name);
    await channelsPage.toBeVisible();

    // * Verify the last message announces the conversion
    const lastPost = await channelsPage.getLastPost();
    await lastPost.toContainText(
        'This channel has been converted to a Public Channel and can be joined by any team member',
    );
});

/**
 * @objective Verify the privacy toggles are disabled for the default Town Square channel.
 *
 * @precondition
 * An LDAP directory reachable at the configured LdapSettings.LdapServer/LdapPort and a license that includes LDAP
 * groups.
 */
test(
    'MM-T2630 - Default channel cannot be toggled to private',
    {tag: ['@enterprise', '@ldap', '@ldap_group']},
    async ({pw}) => {
        const {adminClient, adminUser, team} = await setup(pw);
        const townSquare = await adminClient.getChannelByName(team.id, 'town-square');
        const {systemConsolePage} = await pw.testBrowser.login(adminUser);
        const {teamChannelConfiguration: config} = systemConsolePage;

        // # Open the channel configuration page of Town Square
        await gotoChannelConfiguration(systemConsolePage, townSquare.id);

        // * Verify the public/private toggles are disabled
        await expect(config.publicButton).toBeDisabled();
        await expect(config.privateButton).toBeDisabled();
    },
);

/**
 * @objective Verify a permalink to a post in a channel that has since become private does not auto-join a regular
 * user, who sees "Message Not Found".
 *
 * @precondition
 * An LDAP directory reachable at the configured LdapSettings.LdapServer/LdapPort and a license that includes LDAP
 * groups.
 */
test(
    'MM-T2638 - Permalink from when public does not auto-join (non-system-admin) after converting to private',
    {tag: ['@enterprise', '@ldap', '@ldap_group']},
    async ({pw}) => {
        const {adminClient, user, userClient, team, channel} = await setup(pw);
        await adminClient.addToChannel(user.id, channel.id);
        const post = await userClient.createPost({
            channel_id: channel.id,
            message:
                'DONT YOU SEE I GOT EVERYTHING YOU NEED .... BABY BABY DONT YOU SEE SEE I GOT EVERYTHING YOU NEED NEED ... ;)',
        });

        // # Log in as the user and leave the channel with the /leave command
        const {channelsPage} = await pw.testBrowser.login(user);
        await channelsPage.goto(team.name, channel.name);
        await channelsPage.toBeVisible();
        await channelsPage.postMessage('/leave ');
        await channelsPage.centerView.header.toHaveTitle('Town Square');

        // # Visit the permalink
        await channelsPage.gotoPermalink(team.name, post.id);

        // * Verify the permalink opens the channel
        await channelsPage.centerView.header.toHaveTitle(channel.display_name);

        // # Leave the channel again
        await channelsPage.postMessage('/leave ');
        await channelsPage.centerView.header.toHaveTitle('Town Square');

        // # As admin, convert the channel to private
        await adminClient.updateChannelPrivacy(channel.id, 'P');

        // # Visit the permalink again as the user
        await channelsPage.gotoPermalink(team.name, post.id);

        // * Verify the user gets a "Message Not Found" error
        await expect(channelsPage.channelNotFound.errorMessageTitle).toContainText('Message Not Found');
    },
);

/**
 * @objective Verify a channel member loses the ability to add members once the channel becomes private and the
 * system scheme no longer lets all users manage private channel members.
 *
 * @precondition
 * An LDAP directory reachable at the configured LdapSettings.LdapServer/LdapPort and a license that includes LDAP
 * groups.
 */
test(
    'MM-T2639 - Policy settings (in System Console tests, likely)',
    {tag: ['@enterprise', '@ldap', '@ldap_group']},
    async ({pw}) => {
        const {adminClient, adminUser, user, team, channel} = await setup(pw);
        await adminClient.addToChannel(user.id, channel.id);

        // # As the user, open the channel members panel
        const userSession = await pw.testBrowser.login(user);
        await userSession.channelsPage.goto(team.name, channel.name);
        await userSession.channelsPage.toBeVisible();
        const channelMenu = await userSession.channelsPage.openChannelMenu();
        await channelMenu.members.click();

        // * Verify members can be added
        await userSession.channelsPage.sidebarRight.addMembersButton.click();
        await expect(userSession.channelsPage.getAddPeopleToChannelModal(channel.display_name).container).toBeVisible();

        // # As admin, uncheck "Manage Channel Members" under "Manage Private Channels" for all members in the system scheme
        const adminSession = await pw.testBrowser.login(adminUser);
        const {permissionsSchemes, saveButton} = adminSession.systemConsolePage;
        await adminSession.systemConsolePage.gotoSystemScheme();
        const privateChannelPermissions = permissionsSchemes.permission(
            permissionCheckboxIds.ALL_USERS_MANAGE_PRIVATE_CHANNEL_MEMBERS,
        );
        await expect(privateChannelPermissions).toBeVisible();

        // (the page resets the form once it finishes loading the roles, which undoes a click made too early, so the
        // click is repeated until the box stays unchecked and Save is enabled)
        await expect(async () => {
            if (
                await permissionsSchemes.isPermissionChecked(
                    permissionCheckboxIds.ALL_USERS_MANAGE_PRIVATE_CHANNEL_MEMBERS,
                )
            ) {
                await privateChannelPermissions.click();
            }
            await expect(privateChannelPermissions).not.toHaveClass(/\bchecked\b/, {timeout: 2000});
            await expect(saveButton).toBeEnabled({timeout: 2000});
        }).toPass();
        await saveButton.click();
        await expect(saveButton).toHaveText('Save');

        // * The server no longer grants members the right to manage private channel members
        await expect
            .poll(async () => (await adminClient.getRoleByName('channel_user')).permissions)
            .not.toContain('manage_private_channel_members');

        // # Convert the channel to private
        await adminClient.updateChannelPrivacy(channel.id, 'P');

        // # As the user, open the channel members panel again
        await userSession.channelsPage.goto(team.name, channel.name);
        await userSession.channelsPage.toBeVisible();
        const privateChannelMenu = await userSession.channelsPage.openChannelMenu();
        await privateChannelMenu.members.click();
        await expect(userSession.channelsPage.sidebarRight.container).toBeVisible();

        // * Verify members can no longer be added
        await expect(userSession.channelsPage.sidebarRight.addMembersButton).toHaveCount(0);
    },
);

/**
 * @objective Verify a public channel shows in the channel switcher for a non-member until it is converted to
 * private.
 *
 * @precondition
 * An LDAP directory reachable at the configured LdapSettings.LdapServer/LdapPort and a license that includes LDAP
 * groups.
 */
test(
    'MM-T2640 - Channel appears in channel switcher before conversion but not after (for non-members of the channel)',
    {tag: ['@enterprise', '@ldap', '@ldap_group']},
    async ({pw}) => {
        const {adminClient, user, team, channel} = await setup(pw);
        const publicChannel = await adminClient.createChannel(
            pw.random.channel({
                teamId: team.id,
                name: 'a-channel-im-not-apart-off',
                displayName: 'Public channel',
                unique: true,
            }),
        );

        // # As the user, open the channel switcher
        const {channelsPage} = await pw.testBrowser.login(user);
        await channelsPage.goto(team.name, channel.name);
        await channelsPage.toBeVisible();
        await channelsPage.sidebarLeft.findChannelButton.click();
        await channelsPage.findChannelsModal.toBeVisible();

        // * Verify the switcher hint shows
        await expect(channelsPage.findChannelsModal.hint).toBeVisible();

        // # Type the channel display name
        await channelsPage.findChannelsModal.input.fill(publicChannel.display_name);

        // * Verify the public channel is suggested
        await expect(channelsPage.findChannelsModal.getResult(publicChannel.name)).toBeVisible();

        // # As admin, make the channel private
        await adminClient.updateChannelPrivacy(publicChannel.id, 'P');

        // # As the user, open the channel switcher again
        await channelsPage.goto(team.name, channel.name);
        await channelsPage.toBeVisible();
        await channelsPage.sidebarLeft.findChannelButton.click();
        await channelsPage.findChannelsModal.toBeVisible();
        await channelsPage.findChannelsModal.input.fill(publicChannel.display_name);

        // * Verify there are no results
        await expect(channelsPage.findChannelsModal.noResultsTitle).toContainText('No results for');
    },
);

/**
 * @objective Verify a public channel shows in Browse channels for a non-member until it is converted to private.
 *
 * @precondition
 * An LDAP directory reachable at the configured LdapSettings.LdapServer/LdapPort and a license that includes LDAP
 * groups.
 */
test(
    'MM-T2641 - Channel appears in More... under Public Channels before conversion but not after',
    {tag: ['@enterprise', '@ldap', '@ldap_group']},
    async ({pw}) => {
        const {adminClient, user, team} = await setup(pw);
        const publicChannel = await adminClient.createChannel(
            pw.random.channel({
                teamId: team.id,
                name: 'a-channel-im-not-apart-off',
                displayName: 'Public channel',
                unique: true,
            }),
        );

        // # As the user, open Browse channels from the off-topic channel and search for the channel
        const {channelsPage} = await pw.testBrowser.login(user);
        await channelsPage.goto(team.name, 'off-topic');
        await channelsPage.toBeVisible();
        const browseChannelsModal = await channelsPage.openBrowseChannelsModal();
        await browseChannelsModal.fillSearchInput(publicChannel.display_name);

        // * Verify the public channel is listed
        await expect(browseChannelsModal.channelText(publicChannel.display_name)).toBeVisible();

        // # As admin, make the channel private
        await adminClient.updateChannelPrivacy(publicChannel.id, 'P');

        // # As the user, open Browse channels again and search for the channel
        await channelsPage.goto(team.name, 'off-topic');
        await channelsPage.toBeVisible();
        const reopenedModal = await channelsPage.openBrowseChannelsModal();
        await reopenedModal.fillSearchInput(publicChannel.display_name);

        // * Verify the private channel is not listed
        await expect(reopenedModal.noResultsMessage).toBeVisible();
    },
);

/**
 * @objective Verify a channel only shows as an outgoing webhook channel option while it is public.
 *
 * @precondition
 * An LDAP directory reachable at the configured LdapSettings.LdapServer/LdapPort and a license that includes LDAP
 * groups.
 */
test(
    'MM-T2642 - Channel appears in Integrations options before conversion but not after',
    {tag: ['@enterprise', '@ldap', '@ldap_group']},
    async ({pw}) => {
        const {adminClient, adminUser, team, channel} = await setup(pw);
        const {integrationsPage} = await pw.testBrowser.login(adminUser);
        const {channelSelect} = integrationsPage.form;

        // # Open the add outgoing webhook page
        await integrationsPage.gotoAdd(team.name, 'outgoingWebhooks');

        // * Verify the channel is offered in the channel select
        await expect(channelSelect).toContainText(channel.display_name);

        // # Make the channel private
        await adminClient.updateChannelPrivacy(channel.id, 'P');

        // # Open the add outgoing webhook page again
        await integrationsPage.gotoAdd(team.name, 'outgoingWebhooks');
        await expect(channelSelect).toBeVisible();

        // * Verify the channel is not offered anymore, once the other channels have loaded into the select
        await expect(channelSelect).toContainText('Town Square');
        await expect(channelSelect).not.toContainText(channel.display_name);
    },
);
