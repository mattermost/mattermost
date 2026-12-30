// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import type {Channel} from '@mattermost/types/channels';
import type {Team} from '@mattermost/types/teams';

import type {GroupDetail, PlaywrightClient4, PlaywrightExtended} from '@mattermost/playwright-lib';
import {expect, test} from '@mattermost/playwright-lib';

type Context = {
    adminClient: PlaywrightClient4;
    groupDetail: GroupDetail;
    groupID: string;
    team: Team;
    channel: Channel;
};

async function setup(pw: PlaywrightExtended): Promise<Context> {
    await pw.ensureLicense();
    await pw.skipIfNoLicense();
    await pw.ensureOpenldap();

    const {adminClient, adminUser, team} = await pw.initSetup();
    const suffix = pw.random.id();
    const channel = await adminClient.createChannel(
        pw.random.channel({
            teamId: team.id,
            name: `group-cfg-${suffix}`,
            displayName: `Group Cfg ${suffix}`,
            unique: true,
        }),
    );

    // # Create an LDAP group and link it
    const ldapUser = await pw.createLdapUser();
    const ldapGroupName = await pw.createLdapGroup([ldapUser.username], 'groupcfg');
    const {groups} = await adminClient.getLdapGroups(0, 100, {q: ldapGroupName});
    const ldapGroup = groups.find((group) => group.name === ldapGroupName);
    if (!ldapGroup) {
        throw new Error(`LDAP group ${ldapGroupName} not found`);
    }
    const group = await adminClient.linkLdapGroup(ldapGroup.primary_key);

    // # Unlink the group's teams and channels
    for (const item of (await adminClient.getGroupSyncables(group.id, 'team')) as unknown as Array<{team_id: string}>) {
        await adminClient.unlinkGroupSyncable(group.id, item.team_id, 'team');
    }
    for (const item of (await adminClient.getGroupSyncables(group.id, 'channel')) as unknown as Array<{
        channel_id: string;
    }>) {
        await adminClient.unlinkGroupSyncable(group.id, item.channel_id, 'channel');
    }

    // # Go to the group configuration view of the linked group
    const {systemConsolePage} = await pw.testBrowser.login(adminUser!);
    const {groupDetail} = systemConsolePage;
    await groupDetail.goto(group.id);
    await expect(groupDetail.header).toHaveText('Group Configuration');

    // * The group has no associated teams or channels
    await verifyNoTeamsOrChannelsIsVisible(groupDetail);

    return {adminClient, groupDetail, groupID: group.id, team, channel};
}

async function verifyNoTeamsOrChannelsIsVisible(groupDetail: GroupDetail) {
    await expect(groupDetail.noTeamsOrChannels).toBeVisible();
}

async function teamOrChannelIsPresent(groupDetail: GroupDetail, name: string) {
    await expect(groupDetail.syncableName(name)).toBeVisible();
}

async function clickAwayAndCancel(groupDetail: GroupDetail) {
    // # Click away
    await groupDetail.clickAway();

    // * The discard warning appears
    await expect(groupDetail.discardChangesModal).toBeVisible();
}

async function removeAndConfirm(groupDetail: GroupDetail, name: string) {
    await groupDetail.remove(name);
    await verifyNoTeamsOrChannelsIsVisible(groupDetail);
}

async function verifyRoleIsVisible(groupDetail: GroupDetail, name: string, role: string) {
    await expect(groupDetail.currentRole(name)).toContainText(role);
}

/**
 * Adds the first listed team or channel through the add dialog and returns its name.
 */
async function addGroupSyncable(groupDetail: GroupDetail, type: 'team' | 'channel'): Promise<string> {
    const name = await groupDetail.addFirstSyncable(type);

    // * The team or channel was added to the view
    await teamOrChannelIsPresent(groupDetail, name);
    return name;
}

const TAGS = {tag: ['@system_console', '@enterprise', '@ldap']};

test.describe('group configuration', () => {
    /**
     * @objective Verify an invalid group URL in the System Console falls back to the AD/LDAP groups listing.
     *
     * @precondition
     * Server has an enterprise license with LDAP and an OpenLDAP directory
     */
    test("Groups - can't navigate to invalid URL", TAGS, async ({pw}) => {
        const {groupDetail} = await setup(pw);

        // # Visit the invalid URL
        await groupDetail.gotoInvalid();

        // * The listing is shown (subroute not matched)
        await expect(groupDetail.ldapGroupsHeading).toBeVisible();
    });

    test.describe('adding a team', () => {
        /**
         * @objective Verify a team added to a group is not persisted unless the page is saved.
         *
         * @precondition
         * Server has an enterprise license with LDAP and an OpenLDAP directory
         */
        test('does not add a team without saving', TAGS, async ({pw}) => {
            const {groupDetail, groupID} = await setup(pw);

            // # Add a team
            await addGroupSyncable(groupDetail, 'team');

            // # Click away
            await clickAwayAndCancel(groupDetail);

            // # Reload the page
            await groupDetail.goto(groupID);

            // * The added team disappears
            await verifyNoTeamsOrChannelsIsVisible(groupDetail);
        });

        /**
         * @objective Verify a team added to a group is persisted when the page is saved.
         *
         * @precondition
         * Server has an enterprise license with LDAP and an OpenLDAP directory
         */
        test('does add a team when saved', TAGS, async ({pw}) => {
            const {groupDetail, groupID} = await setup(pw);

            // # Add a team and save
            const teamName = await addGroupSyncable(groupDetail, 'team');
            await groupDetail.save();

            // # Reload the page
            await groupDetail.goto(groupID);

            // * The team persisted and there is no server error
            await teamOrChannelIsPresent(groupDetail, teamName);
            await expect(groupDetail.errorMessage).toBeEmpty();
        });
    });

    test.describe('adding a channel', () => {
        /**
         * @objective Verify the default channels are listed when searching in the add channel dialog.
         *
         * @precondition
         * Server has an enterprise license with LDAP and an OpenLDAP directory
         */
        test('shows default channels', TAGS, async ({pw}) => {
            const {adminClient, groupDetail} = await setup(pw);

            // # Make sure there is more than one team with an off-topic channel
            await adminClient.createTeam(await pw.random.team());

            // # Search for off-topic in the add channel dialog
            await groupDetail.openAddDialog('channel');
            await groupDetail.searchInAddDialog('off-');

            // * The off-topic channels are displayed for more than one team
            const results = groupDetail.addDialogList.details;
            await expect(results.nth(1)).toBeVisible();
            const teamNames = await results.evaluateAll((elements) =>
                elements.map((element) => /\(([^)]+)\)\s*$/.exec(element.textContent ?? '')?.[1]),
            );
            expect(new Set(teamNames.filter(Boolean)).size).toBeGreaterThan(1);
        });

        /**
         * @objective Verify a channel added to a group is not persisted unless the page is saved.
         *
         * @precondition
         * Server has an enterprise license with LDAP and an OpenLDAP directory
         */
        test('does not add a channel without saving', TAGS, async ({pw}) => {
            const {groupDetail, groupID} = await setup(pw);

            // # Add a channel
            await addGroupSyncable(groupDetail, 'channel');

            // # Click away
            await clickAwayAndCancel(groupDetail);

            // # Reload the page
            await groupDetail.goto(groupID);

            // * The added channel disappears
            await verifyNoTeamsOrChannelsIsVisible(groupDetail);
        });

        /**
         * @objective Verify a channel added to a group is persisted when the page is saved.
         *
         * @precondition
         * Server has an enterprise license with LDAP and an OpenLDAP directory
         */
        test('does add a channel when saved', TAGS, async ({pw}) => {
            const {groupDetail, groupID} = await setup(pw);

            // # Add a channel and save
            const channelName = await addGroupSyncable(groupDetail, 'channel');
            await groupDetail.save();

            // # Reload the page
            await groupDetail.goto(groupID);

            // * The channel persisted and there is no server error
            await teamOrChannelIsPresent(groupDetail, channelName);
            await expect(groupDetail.errorMessage).toBeEmpty();
        });
    });

    test.describe('removing a team', () => {
        /**
         * @objective Verify a team removed from a group is not removed unless the page is saved.
         *
         * @precondition
         * Server has an enterprise license with LDAP and an OpenLDAP directory
         */
        test('does not remove a team without saving', TAGS, async ({pw}) => {
            const {adminClient, groupDetail, groupID, team} = await setup(pw);

            // # Link a team and reload the page
            await adminClient.linkGroupSyncable(groupID, team.id, 'team', {});
            await groupDetail.goto(groupID);

            // * The team is in the view
            await teamOrChannelIsPresent(groupDetail, team.display_name);

            // # Remove the team and click away
            await removeAndConfirm(groupDetail, team.display_name);
            await clickAwayAndCancel(groupDetail);

            // # Cancel navigating away and reload the page
            await groupDetail.cancelNavigatingAway();
            await groupDetail.goto(groupID);

            // * The team is still visible
            await teamOrChannelIsPresent(groupDetail, team.display_name);
        });

        /**
         * @objective Verify a team removed from a group is removed when the page is saved.
         *
         * @precondition
         * Server has an enterprise license with LDAP and an OpenLDAP directory
         */
        test('does remove a team when saved', TAGS, async ({pw}) => {
            const {adminClient, groupDetail, groupID, team} = await setup(pw);

            // # Link a team and reload the page
            await adminClient.linkGroupSyncable(groupID, team.id, 'team', {});
            await groupDetail.goto(groupID);

            // * The team is in the view
            await teamOrChannelIsPresent(groupDetail, team.display_name);

            // # Remove the team, click away and cancel navigating away
            await removeAndConfirm(groupDetail, team.display_name);
            await clickAwayAndCancel(groupDetail);
            await groupDetail.cancelNavigatingAway();

            // # Save and reload the page
            await groupDetail.save();
            await groupDetail.goto(groupID);

            // * The team is no longer present
            await verifyNoTeamsOrChannelsIsVisible(groupDetail);
        });
    });

    test.describe('removing a channel', () => {
        /**
         * @objective Verify a channel removed from a group is not removed unless the page is saved.
         *
         * @precondition
         * Server has an enterprise license with LDAP and an OpenLDAP directory
         */
        test('does not remove a channel without saving', TAGS, async ({pw}) => {
            const {adminClient, groupDetail, groupID, channel} = await setup(pw);

            // # Link a channel and reload the page
            await adminClient.linkGroupSyncable(groupID, channel.id, 'channel', {});
            await groupDetail.goto(groupID);

            // * The channel is in the view
            await teamOrChannelIsPresent(groupDetail, channel.display_name);

            // # Remove the channel
            await groupDetail.remove(channel.display_name);

            // # Click away and cancel navigating away
            await clickAwayAndCancel(groupDetail);
            await groupDetail.cancelNavigatingAway();

            // # Reload the page
            await groupDetail.goto(groupID);

            // * The channel is still visible
            await teamOrChannelIsPresent(groupDetail, channel.display_name);
        });

        /**
         * @objective Verify a channel removed from a group is removed when the page is saved.
         *
         * @precondition
         * Server has an enterprise license with LDAP and an OpenLDAP directory
         */
        test('does remove a channel when saved', TAGS, async ({pw}) => {
            const {adminClient, groupDetail, groupID, channel} = await setup(pw);

            // # Link a channel and reload the page
            await adminClient.linkGroupSyncable(groupID, channel.id, 'channel', {});
            await groupDetail.goto(groupID);

            // * The channel is in the view
            await teamOrChannelIsPresent(groupDetail, channel.display_name);

            // # Remove the channel
            await groupDetail.remove(channel.display_name);

            // # Click away, cancel navigating away and save
            await clickAwayAndCancel(groupDetail);
            await groupDetail.cancelNavigatingAway();
            await groupDetail.save();

            // # Reload the page
            await groupDetail.goto(groupID);

            // * The channel is no longer present; only its team, linked automatically with it, remains
            await expect(groupDetail.syncableRows).toHaveCount(1);
            await expect(groupDetail.syncableName(channel.display_name)).toHaveCount(0);
        });
    });

    test.describe('updating a team role', () => {
        /**
         * @objective Verify the role of a newly added group team can be updated and saved.
         *
         * @precondition
         * Server has an enterprise license with LDAP and an OpenLDAP directory
         */
        test('updates the role for a new team', TAGS, async ({pw}) => {
            const {groupDetail, groupID} = await setup(pw);

            // # Add a team and update its role
            const teamName = await addGroupSyncable(groupDetail, 'team');
            await groupDetail.changeRole(teamName, 'Team Admin');

            // # Click away, cancel navigating away and save
            await clickAwayAndCancel(groupDetail);
            await groupDetail.cancelNavigatingAway();
            await groupDetail.save();

            // # Reload the page
            await groupDetail.goto(groupID);

            // * The new role is visible
            await verifyRoleIsVisible(groupDetail, teamName, 'Team Admin');
        });

        /**
         * @objective Verify the role of an existing group team can be updated and saved.
         *
         * @precondition
         * Server has an enterprise license with LDAP and an OpenLDAP directory
         */
        test('updates the role for an existing team', TAGS, async ({pw}) => {
            const {adminClient, groupDetail, groupID, team} = await setup(pw);

            // # Link a team and reload the page
            await adminClient.linkGroupSyncable(groupID, team.id, 'team', {});
            await groupDetail.goto(groupID);
            await teamOrChannelIsPresent(groupDetail, team.display_name);

            // # Change the role, click away, cancel navigating away and save
            await groupDetail.changeRole(team.display_name, 'Team Admin');
            await clickAwayAndCancel(groupDetail);
            await groupDetail.cancelNavigatingAway();
            await groupDetail.save();

            // # Reload the page
            await groupDetail.goto(groupID);

            // * The new role is visible
            await verifyRoleIsVisible(groupDetail, team.display_name, 'Team Admin');
        });

        /**
         * @objective Verify a changed team role is discarded when the page is not saved.
         *
         * @precondition
         * Server has an enterprise license with LDAP and an OpenLDAP directory
         */
        test('does not update the role if not saved', TAGS, async ({pw}) => {
            const {adminClient, groupDetail, groupID, team} = await setup(pw);

            // # Link a team and reload the page
            await adminClient.linkGroupSyncable(groupID, team.id, 'team', {});
            await groupDetail.goto(groupID);
            await teamOrChannelIsPresent(groupDetail, team.display_name);

            // # Change the role, click away and cancel navigating away
            await groupDetail.changeRole(team.display_name, 'Team Admin');
            await clickAwayAndCancel(groupDetail);
            await groupDetail.cancelNavigatingAway();

            // # Reload the page
            await groupDetail.goto(groupID);

            // * The role is still Member
            await verifyRoleIsVisible(groupDetail, team.display_name, 'Member');
        });

        /**
         * @objective Verify the role of a team removed in the same edit is not updated.
         *
         * @precondition
         * Server has an enterprise license with LDAP and an OpenLDAP directory
         */
        test('does not update the role of a removed team', TAGS, async ({pw}) => {
            const {adminClient, groupDetail, groupID, team} = await setup(pw);

            // # Link a team and reload the page
            await adminClient.linkGroupSyncable(groupID, team.id, 'team', {});
            await groupDetail.goto(groupID);
            await teamOrChannelIsPresent(groupDetail, team.display_name);

            // # Change the role and then remove the team
            await groupDetail.changeRole(team.display_name, 'Team Admin');
            await removeAndConfirm(groupDetail, team.display_name);

            // # Click away, cancel navigating away and save
            await clickAwayAndCancel(groupDetail);
            await groupDetail.cancelNavigatingAway();
            await groupDetail.save();

            // * The group team is removed (delete_at != 0) and its role was not updated
            const groupTeam = await adminClient.getGroupSyncable(groupID, team.id, 'team');
            expect(groupTeam.delete_at).not.toBe(0);
            expect(groupTeam.scheme_admin).toBe(false);
        });
    });

    test.describe('updating a channel role', () => {
        /**
         * @objective Verify the role of a newly added group channel can be updated and saved.
         *
         * @precondition
         * Server has an enterprise license with LDAP and an OpenLDAP directory
         */
        test('updates the role for a new channel', TAGS, async ({pw}) => {
            const {groupDetail, groupID} = await setup(pw);

            // # Add a channel and update its role
            const channelName = await addGroupSyncable(groupDetail, 'channel');
            await groupDetail.changeRole(channelName, 'Channel Admin');

            // # Click away, cancel navigating away and save
            await clickAwayAndCancel(groupDetail);
            await groupDetail.cancelNavigatingAway();
            await groupDetail.save();

            // # Reload the page
            await groupDetail.goto(groupID);

            // * The new role is visible
            await verifyRoleIsVisible(groupDetail, channelName, 'Channel Admin');
        });

        /**
         * @objective Verify the role of an existing group channel can be updated and saved.
         *
         * @precondition
         * Server has an enterprise license with LDAP and an OpenLDAP directory
         */
        test('updates the role for an existing channel', TAGS, async ({pw}) => {
            const {adminClient, groupDetail, groupID, channel} = await setup(pw);

            // # Link a channel and reload the page
            await adminClient.linkGroupSyncable(groupID, channel.id, 'channel', {});
            await groupDetail.goto(groupID);
            await teamOrChannelIsPresent(groupDetail, channel.display_name);

            // # Change the role, click away, cancel navigating away and save
            await groupDetail.changeRole(channel.display_name, 'Channel Admin');
            await clickAwayAndCancel(groupDetail);
            await groupDetail.cancelNavigatingAway();
            await groupDetail.save();

            // # Reload the page
            await groupDetail.goto(groupID);

            // * The new role is visible
            await verifyRoleIsVisible(groupDetail, channel.display_name, 'Channel Admin');
        });

        /**
         * @objective Verify a changed channel role is discarded when the page is not saved.
         *
         * @precondition
         * Server has an enterprise license with LDAP and an OpenLDAP directory
         */
        test('does not update the role if not saved', TAGS, async ({pw}) => {
            const {adminClient, groupDetail, groupID, channel} = await setup(pw);

            // # Link a channel and reload the page
            await adminClient.linkGroupSyncable(groupID, channel.id, 'channel', {});
            await groupDetail.goto(groupID);
            await teamOrChannelIsPresent(groupDetail, channel.display_name);

            // # Change the role, click away and cancel navigating away
            await groupDetail.changeRole(channel.display_name, 'Channel Admin');
            await clickAwayAndCancel(groupDetail);
            await groupDetail.cancelNavigatingAway();

            // # Reload the page
            await groupDetail.goto(groupID);

            // * The role is still Member
            await verifyRoleIsVisible(groupDetail, channel.display_name, 'Member');
        });

        /**
         * @objective Verify the role of a channel removed in the same edit is not updated.
         *
         * @precondition
         * Server has an enterprise license with LDAP and an OpenLDAP directory
         */
        test('does not update the role of a removed channel', TAGS, async ({pw}) => {
            const {adminClient, groupDetail, groupID, channel} = await setup(pw);

            // # Link a channel and reload the page
            await adminClient.linkGroupSyncable(groupID, channel.id, 'channel', {});
            await groupDetail.goto(groupID);
            await teamOrChannelIsPresent(groupDetail, channel.display_name);

            // # Change the role and then remove the channel
            await groupDetail.changeRole(channel.display_name, 'Channel Admin');
            await groupDetail.remove(channel.display_name);

            // # Click away, cancel navigating away and save
            await clickAwayAndCancel(groupDetail);
            await groupDetail.cancelNavigatingAway();
            await groupDetail.save();

            // * The group channel is removed (delete_at != 0) and its role was not updated
            const groupChannel = await adminClient.getGroupSyncable(groupID, channel.id, 'channel');
            expect(groupChannel.delete_at).not.toBe(0);
            expect(groupChannel.scheme_admin).toBe(false);
        });
    });
});
