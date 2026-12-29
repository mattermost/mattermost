// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import type {Page} from '@playwright/test';

import {Switch, expect, test} from '@mattermost/playwright-lib';
import type {PlaywrightExtended} from '@mattermost/playwright-lib';

import {
    addGroupToSyncable,
    createLinkedLdapGroup,
    expectSaved,
    gridSearchInput,
    ldapGroupTags,
    pressChannelPrivacyToggle,
    provisionLdapUser,
    requireLdapGroups,
} from './ldap_group_helpers';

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

async function gotoChannelConfiguration(page: Page, channelId: string) {
    await page.goto(`/admin_console/user_management/channels/${channelId}`);
    await expect(page.getByTestId('admin-console-header')).toContainText('Channel Configuration');
}

async function gotoTeamConfiguration(page: Page, teamId: string) {
    await page.goto(`/admin_console/user_management/teams/${teamId}`);
    await expect(page.getByTestId('admin-console-header')).toContainText('Team Configuration');
}

async function expectChannelPrivacy(page: Page, privacy: 'public' | 'private') {
    await expect(page.getByTestId('allow-all-toggle').getByText('Public channel or private channel')).toBeVisible();
    await expect(page.getByTestId('allow-all-toggle-public')).toHaveAttribute(
        'aria-pressed',
        String(privacy === 'public'),
    );
    await expect(page.getByTestId('allow-all-toggle-private')).toHaveAttribute(
        'aria-pressed',
        String(privacy === 'private'),
    );
}

/** Saves the channel/team configuration page, confirming the privacy change dialog if it appears. */
async function saveAndConfirm(page: Page) {
    await expect(page.locator('#saveSetting')).toBeEnabled();
    await page.locator('#saveSetting').click();
    await page.locator('#confirmModalButton').click();
}

/**
 * @objective Verify a group linked to a channel can be removed from the Channel Configuration page.
 *
 * @precondition
 * An LDAP directory reachable at the configured LdapSettings.LdapServer/LdapPort and a license that includes LDAP
 * groups.
 */
test('MM-T1537 - Sync Group Removal from Channel Configuration Page', {tag: ldapGroupTags}, async ({pw}) => {
    const {adminClient, adminUser, channel} = await setup(pw);
    const {board, developers} = await createTwoLinkedGroups(pw, adminClient);
    const {page} = await pw.testBrowser.login(adminUser);

    // # Link the two groups to the channel
    await gotoChannelConfiguration(page, channel.id);
    await addGroupToSyncable(page, '#addGroupsToChannelToggle', board.name);
    await addGroupToSyncable(page, '#addGroupsToChannelToggle', developers.name);

    // # Save the settings
    await expect(page.locator('#saveSetting')).toBeEnabled();
    await page.locator('#saveSetting').click();
    await expect(page.getByTestId('admin-console-header')).toContainText('Mattermost Channels');

    // # Go back to the channel configuration page and remove the board group
    await gotoChannelConfiguration(page, channel.id);
    const boardRow = page.locator('.group-row').filter({hasText: board.name});
    await boardRow.scrollIntoViewIfNeeded();
    await expect(boardRow.locator('.group-name')).toHaveText(board.name);
    await boardRow.locator('.group-actions > a').filter({hasText: 'Remove'}).click();

    // # Save the settings
    await expect(page.locator('#saveSetting')).toBeEnabled();
    await page.locator('#saveSetting').click();
    await expect(page.getByTestId('admin-console-header')).toContainText('Mattermost Channels');

    // # Go back to the channel configuration page
    await gotoChannelConfiguration(page, channel.id);

    // * Verify only the other group is left
    await expect(page.locator('.group-row')).toHaveCount(1);
    await expect(page.locator('.group-row').locator('.group-name')).toHaveText(developers.name);
});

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
    {tag: ldapGroupTags},
    async ({pw}) => {
        const {adminClient, adminUser, team} = await setup(pw);
        const {board} = await createTwoLinkedGroups(pw, adminClient);
        const {page} = await pw.testBrowser.login(adminUser);

        // # Go to the team configuration page and turn on sync group members
        await gotoTeamConfiguration(page, team.id);
        await new Switch(page.locator('body'), 'syncGroupSwitch-button').set(true);

        // # Add the board group to the team
        await addGroupToSyncable(page, '#addGroupsToTeamToggle', board.name);

        // # Save the settings and accept the confirmation
        await expect(page.locator('#saveSetting')).toBeEnabled();
        await page.locator('#saveSetting').click();
        await page.locator('#confirmModalButton').click();
        await expect(page.getByTestId('admin-console-header')).toContainText('Mattermost Teams');

        // # Go to the board group page and remove the team
        await page.goto(`/admin_console/user_management/groups/${board.group.id}`);
        await page.getByTestId(`${team.display_name}_groupsyncable_remove`).click();

        // * Verify the confirmation explains the consequence
        await expect(page.locator('#confirmModalBody')).toHaveText(
            `Removing this membership will prevent future users in this group from being added to the ${team.display_name} team.`,
        );

        // # Accept the confirmation and save
        await page.locator('#confirmModalButton').click();
        await page.locator('#saveSetting').click();
        await expectSaved(page);
    },
);

/**
 * @objective Verify the team list shows "Anyone Can Join" or "Invite Only" in its Management column.
 *
 * @precondition
 * An LDAP directory reachable at the configured LdapSettings.LdapServer/LdapPort and a license that includes LDAP
 * groups.
 */
test('MM-T2621 - Team List Management Column', {tag: ldapGroupTags}, async ({pw}) => {
    const {adminClient, adminUser, team} = await setup(pw);
    const {page} = await pw.testBrowser.login(adminUser);

    // # Make the team joinable by anyone
    await gotoTeamConfiguration(page, team.id);
    await page.getByTestId('allowAllToggleSwitch').scrollIntoViewIfNeeded();
    await page.getByTestId('allowAllToggleSwitch').click();
    await expect(page.locator('#saveSetting')).toBeEnabled();
    await page.locator('#saveSetting').click();
    await expect(page.getByTestId('admin-console-header')).toContainText('Mattermost Teams');

    // # Create another team, which stays invite only
    const team2 = await pw.createNewTeam(adminClient);

    // # Search for the first team in the team list
    await page.goto('/admin_console/user_management/teams');
    await gridSearchInput(page).fill(team.display_name);
    await gridSearchInput(page).press('Enter');

    // * Verify it shows Anyone Can Join
    await expect(page.getByTestId(`${team.name}Management`)).toHaveText('Anyone Can Join');

    // # Search for the second team
    await gridSearchInput(page).fill(team2.display_name);
    await gridSearchInput(page).press('Enter');

    // * Verify it shows Invite Only
    await expect(page.getByTestId(`${team2.name}Management`)).toHaveText('Invite Only');
});

/**
 * @objective Verify the channel privacy toggle on the Channel Configuration page is only applied when saved, and a
 * private channel can still be found in the channel directory by an admin.
 *
 * @precondition
 * An LDAP directory reachable at the configured LdapSettings.LdapServer/LdapPort and a license that includes LDAP
 * groups.
 */
test('MM-T2628 - List of Channels', {tag: ldapGroupTags}, async ({pw}) => {
    const {adminUser, channel, team} = await setup(pw);
    const {page, channelsPage} = await pw.testBrowser.login(adminUser);

    // # Make the channel private, then cancel
    await gotoChannelConfiguration(page, channel.id);
    await pressChannelPrivacyToggle(page, 'private');
    await page.locator('#cancelButtonSettings').click();
    await page.locator('#confirmModalButton').click();
    await gotoChannelConfiguration(page, channel.id);

    // * Verify the channel is still public
    await expectChannelPrivacy(page, 'public');

    // # Make the channel private and save
    await pressChannelPrivacyToggle(page, 'private');
    await saveAndConfirm(page);

    // # Visit the channel configuration page again
    await gotoChannelConfiguration(page, channel.id);

    // * Verify the channel is private
    await expectChannelPrivacy(page, 'private');

    // # Go to the team and look for the channel in the channel directory
    await channelsPage.goto(team.name);
    const browseChannelsModal = await channelsPage.openBrowseChannelsModal();
    await browseChannelsModal.fillSearchInput(channel.display_name);

    // * Verify the private channel is still listed
    await expect(browseChannelsModal.container.getByText(channel.display_name).first()).toBeVisible();
});

/**
 * @objective Verify a private channel can be converted to public from the Channel Configuration page, and a system
 * message announces it.
 *
 * @precondition
 * An LDAP directory reachable at the configured LdapSettings.LdapServer/LdapPort and a license that includes LDAP
 * groups.
 */
test('MM-T2629 - Private to public - More....', {tag: ldapGroupTags}, async ({pw}) => {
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
    const {page, channelsPage} = await pw.testBrowser.login(adminUser);

    // # Make the channel public, then cancel
    await gotoChannelConfiguration(page, privateChannel.id);
    await pressChannelPrivacyToggle(page, 'public');
    await page.locator('#cancelButtonSettings').click();
    await page.locator('#confirmModalButton').click();
    await expect(page.getByTestId('admin-console-header')).toContainText('Mattermost Channels');

    // # Reload the channel configuration page
    await gotoChannelConfiguration(page, privateChannel.id);

    // * Verify the channel is still private
    await expectChannelPrivacy(page, 'private');

    // # Make the channel public and save
    await pressChannelPrivacyToggle(page, 'public');
    await saveAndConfirm(page);
    await expect(page.getByTestId('admin-console-header')).toContainText('Mattermost Channels');

    // # Reload the channel configuration page
    await gotoChannelConfiguration(page, privateChannel.id);

    // * Verify the channel is public
    await expectChannelPrivacy(page, 'public');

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
test('MM-T2630 - Default channel cannot be toggled to private', {tag: ldapGroupTags}, async ({pw}) => {
    const {adminClient, adminUser, team} = await setup(pw);
    const townSquare = await adminClient.getChannelByName(team.id, 'town-square');
    const {page} = await pw.testBrowser.login(adminUser);

    // # Open the channel configuration page of Town Square
    await gotoChannelConfiguration(page, townSquare.id);

    // * Verify the public/private toggles are disabled
    await expect(page.getByTestId('allow-all-toggle-public')).toBeDisabled();
    await expect(page.getByTestId('allow-all-toggle-private')).toBeDisabled();
});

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
    {tag: ldapGroupTags},
    async ({pw}) => {
        const {adminClient, user, userClient, team, channel} = await setup(pw);
        await adminClient.addToChannel(user.id, channel.id);
        const post = await userClient.createPost({
            channel_id: channel.id,
            message:
                'DONT YOU SEE I GOT EVERYTHING YOU NEED .... BABY BABY DONT YOU SEE SEE I GOT EVERYTHING YOU NEED NEED ... ;)',
        });

        // # Log in as the user and leave the channel with the /leave command
        const {page, channelsPage} = await pw.testBrowser.login(user);
        await channelsPage.goto(team.name, channel.name);
        await channelsPage.toBeVisible();
        await channelsPage.postMessage('/leave ');
        await channelsPage.centerView.header.toHaveTitle('Town Square');

        // # Visit the permalink
        await page.goto(`/${team.name}/pl/${post.id}`);

        // * Verify the permalink opens the channel
        await channelsPage.centerView.header.toHaveTitle(channel.display_name);

        // # Leave the channel again
        await channelsPage.postMessage('/leave ');
        await channelsPage.centerView.header.toHaveTitle('Town Square');

        // # As admin, convert the channel to private
        await adminClient.updateChannelPrivacy(channel.id, 'P');

        // # Visit the permalink again as the user
        await page.goto(`/${team.name}/pl/${post.id}`);

        // * Verify the user gets a "Message Not Found" error
        await expect(page.getByTestId('errorMessageTitle')).toContainText('Message Not Found');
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
test('MM-T2639 - Policy settings (in System Console tests, likely)', {tag: ldapGroupTags}, async ({pw}) => {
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
    await expect(userSession.page.getByRole('dialog', {name: `Add people to ${channel.display_name}`})).toBeVisible();

    // # As admin, uncheck "Manage Channel Members" under "Manage Private Channels" for all members in the system scheme
    const adminSession = await pw.testBrowser.login(adminUser);
    await adminSession.page.goto('/admin_console/user_management/permissions/system_scheme');
    const privateChannelPermissions = adminSession.page.getByTestId(
        'all_users-private_channel-manage_private_channel_members_and_read_groups-checkbox',
    );
    await expect(privateChannelPermissions).toBeVisible();

    // (the page resets the form once it finishes loading the roles, which undoes a click made too early, so the
    // click is repeated until the box stays unchecked and Save is enabled)
    await expect(async () => {
        if (/\bchecked\b/.test((await privateChannelPermissions.getAttribute('class')) ?? '')) {
            await privateChannelPermissions.click();
        }
        await expect(privateChannelPermissions).not.toHaveClass(/\bchecked\b/, {timeout: 2000});
        await expect(adminSession.page.locator('#saveSetting')).toBeEnabled({timeout: 2000});
    }).toPass();
    await adminSession.page.locator('#saveSetting').click();
    await expectSaved(adminSession.page);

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
});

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
    {tag: ldapGroupTags},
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
        const {channelsPage, page} = await pw.testBrowser.login(user);
        await channelsPage.goto(team.name, channel.name);
        await channelsPage.toBeVisible();
        await channelsPage.sidebarLeft.findChannelButton.click();
        await channelsPage.findChannelsModal.toBeVisible();

        // * Verify the switcher hint shows
        await expect(
            page.getByText('Type to find a channel. Use UP/DOWN to browse, ENTER to select, ESC to dismiss.'),
        ).toBeVisible();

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
        await expect(page.getByTestId('no-results-title')).toContainText('No results for');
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
    {tag: ldapGroupTags},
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
        await expect(browseChannelsModal.container.getByText(publicChannel.display_name).first()).toBeVisible();

        // # As admin, make the channel private
        await adminClient.updateChannelPrivacy(publicChannel.id, 'P');

        // # As the user, open Browse channels again and search for the channel
        await channelsPage.goto(team.name, 'off-topic');
        await channelsPage.toBeVisible();
        const reopenedModal = await channelsPage.openBrowseChannelsModal();
        await reopenedModal.fillSearchInput(publicChannel.display_name);

        // * Verify the private channel is not listed
        await expect(reopenedModal.container.getByText('No results for')).toBeVisible();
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
    {tag: ldapGroupTags},
    async ({pw}) => {
        const {adminClient, adminUser, team, channel} = await setup(pw);
        const {page} = await pw.testBrowser.login(adminUser);

        // # Open the add outgoing webhook page
        await page.goto(`/${team.name}/integrations/outgoing_webhooks/add`);

        // * Verify the channel is offered in the channel select
        await expect(page.locator('#channelSelect')).toContainText(channel.display_name);

        // # Make the channel private
        await adminClient.updateChannelPrivacy(channel.id, 'P');

        // # Open the add outgoing webhook page again
        await page.goto(`/${team.name}/integrations/outgoing_webhooks/add`);
        await expect(page.locator('#channelSelect')).toBeVisible();

        // * Verify the channel is not offered anymore
        await expect(page.locator('#channelSelect')).not.toContainText(channel.display_name);
    },
);
