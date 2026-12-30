// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import type {Channel} from '@mattermost/types/channels';
import type {Team} from '@mattermost/types/teams';
import type {Page} from '@playwright/test';

import type {PlaywrightClient4, PlaywrightExtended} from '@mattermost/playwright-lib';
import {expect, test} from '@mattermost/playwright-lib';

type Context = {
    adminClient: PlaywrightClient4;
    page: Page;
    groupID: string;
    team: Team;
    channel: Channel;
    groupUrl: string;
};

const NO_TEAMS_OR_CHANNELS = 'No teams or channels specified yet';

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
    const {page} = await pw.testBrowser.login(adminUser!);
    const groupUrl = `/admin_console/user_management/groups/${group.id}`;
    await page.goto(groupUrl);
    await expect(page.locator('#adminConsoleWrapper').locator('.admin-console__header')).toHaveText(
        'Group Configuration',
    );

    // * The group has no associated teams or channels
    await verifyNoTeamsOrChannelsIsVisible(page);

    return {adminClient, page, groupID: group.id, team, channel, groupUrl};
}

async function verifyNoTeamsOrChannelsIsVisible(page: Page) {
    await expect(page.getByText(NO_TEAMS_OR_CHANNELS)).toBeVisible();
}

async function teamOrChannelIsPresent(page: Page, name: string) {
    await expect(page.locator('.group-teams-and-channels--body').getByText(name, {exact: true})).toBeVisible();
}

async function clickAwayAndCancel(page: Page) {
    // # Click away
    await page.locator('.sidebar-section').first().click();

    // * The discard warning appears
    await expect(page.locator('.discard-changes-modal')).toBeVisible();
}

async function cancelNavigatingAway(page: Page) {
    await page.locator('#cancelModalButton').click();
}

async function savePage(page: Page) {
    const saveButton = page.locator('#saveSetting');
    await saveButton.click();
    await expect(saveButton).toBeDisabled();
}

async function removeAndConfirm(page: Page, name: string) {
    await page.getByTestId(`${name}_groupsyncable_remove`).click();
    await page.locator('#confirmModalButton').click();
    await verifyNoTeamsOrChannelsIsVisible(page);
}

async function changeRole(page: Page, name: string, newRole: string) {
    await page.getByTestId(`${name}_current_role`).click();
    await page.locator('.Menu__content').getByText(newRole, {exact: true}).click();
}

async function verifyRoleIsVisible(page: Page, name: string, role: string) {
    await expect(page.getByTestId(`${name}_current_role`)).toContainText(role);
}

/**
 * Adds the first listed team or channel through the add dialog and returns its name.
 */
async function addGroupSyncable(page: Page, type: 'team' | 'channel'): Promise<string> {
    await page.locator('#add_team_or_channel').click();
    await page.locator('.dropdown-menu').locator(`#add_${type}`).click();
    await expect(page.locator(`.${type}-selector-modal`)).toBeVisible();

    const firstRow = page.locator('#multiSelectList .more-modal__row').first();
    const name = (await firstRow.locator(type === 'channel' ? '.channel-name' : '.title').innerText()).trim();
    await firstRow.click();
    await page.locator('#saveItems').click();

    // * The team or channel was added to the view
    await teamOrChannelIsPresent(page, name);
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
        const {page} = await setup(pw);

        // # Visit the invalid URL
        await page.goto('/admin_console/user_management/groups/invalid');

        // * The listing is shown (subroute not matched)
        await expect(page.getByText('AD/LDAP Groups').first()).toBeVisible();
    });

    test.describe('adding a team', () => {
        /**
         * @objective Verify a team added to a group is not persisted unless the page is saved.
         *
         * @precondition
         * Server has an enterprise license with LDAP and an OpenLDAP directory
         */
        test('does not add a team without saving', TAGS, async ({pw}) => {
            const {page, groupUrl} = await setup(pw);

            // # Add a team
            await addGroupSyncable(page, 'team');

            // # Click away
            await clickAwayAndCancel(page);

            // # Reload the page
            await page.goto(groupUrl);

            // * The added team disappears
            await verifyNoTeamsOrChannelsIsVisible(page);
        });

        /**
         * @objective Verify a team added to a group is persisted when the page is saved.
         *
         * @precondition
         * Server has an enterprise license with LDAP and an OpenLDAP directory
         */
        test('does add a team when saved', TAGS, async ({pw}) => {
            const {page, groupUrl} = await setup(pw);

            // # Add a team and save
            const teamName = await addGroupSyncable(page, 'team');
            await savePage(page);

            // # Reload the page
            await page.goto(groupUrl);

            // * The team persisted and there is no server error
            await teamOrChannelIsPresent(page, teamName);
            await expect(page.locator('.error-message')).toBeEmpty();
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
            const {adminClient, page} = await setup(pw);

            // # Make sure there is more than one team with an off-topic channel
            await adminClient.createTeam(await pw.random.team());

            // # Search for off-topic in the add channel dialog
            await page.locator('#add_team_or_channel').click();
            await page.locator('.dropdown-menu').locator('#add_channel').click();
            await page.locator('#selectItems input').fill('off-');

            // * The off-topic channels are displayed for more than one team
            const results = page.locator('.more-modal__details');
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
            const {page, groupUrl} = await setup(pw);

            // # Add a channel
            await addGroupSyncable(page, 'channel');

            // # Click away
            await clickAwayAndCancel(page);

            // # Reload the page
            await page.goto(groupUrl);

            // * The added channel disappears
            await verifyNoTeamsOrChannelsIsVisible(page);
        });

        /**
         * @objective Verify a channel added to a group is persisted when the page is saved.
         *
         * @precondition
         * Server has an enterprise license with LDAP and an OpenLDAP directory
         */
        test('does add a channel when saved', TAGS, async ({pw}) => {
            const {page, groupUrl} = await setup(pw);

            // # Add a channel and save
            const channelName = await addGroupSyncable(page, 'channel');
            await savePage(page);

            // # Reload the page
            await page.goto(groupUrl);

            // * The channel persisted and there is no server error
            await teamOrChannelIsPresent(page, channelName);
            await expect(page.locator('.error-message')).toBeEmpty();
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
            const {adminClient, page, groupID, groupUrl, team} = await setup(pw);

            // # Link a team and reload the page
            await adminClient.linkGroupSyncable(groupID, team.id, 'team', {});
            await page.goto(groupUrl);

            // * The team is in the view
            await teamOrChannelIsPresent(page, team.display_name);

            // # Remove the team and click away
            await removeAndConfirm(page, team.display_name);
            await clickAwayAndCancel(page);

            // # Cancel navigating away and reload the page
            await cancelNavigatingAway(page);
            await page.goto(groupUrl);

            // * The team is still visible
            await teamOrChannelIsPresent(page, team.display_name);
        });

        /**
         * @objective Verify a team removed from a group is removed when the page is saved.
         *
         * @precondition
         * Server has an enterprise license with LDAP and an OpenLDAP directory
         */
        test('does remove a team when saved', TAGS, async ({pw}) => {
            const {adminClient, page, groupID, groupUrl, team} = await setup(pw);

            // # Link a team and reload the page
            await adminClient.linkGroupSyncable(groupID, team.id, 'team', {});
            await page.goto(groupUrl);

            // * The team is in the view
            await teamOrChannelIsPresent(page, team.display_name);

            // # Remove the team, click away and cancel navigating away
            await removeAndConfirm(page, team.display_name);
            await clickAwayAndCancel(page);
            await cancelNavigatingAway(page);

            // # Save and reload the page
            await savePage(page);
            await page.goto(groupUrl);

            // * The team is no longer present
            await verifyNoTeamsOrChannelsIsVisible(page);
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
            const {adminClient, page, groupID, groupUrl, channel} = await setup(pw);

            // # Link a channel and reload the page
            await adminClient.linkGroupSyncable(groupID, channel.id, 'channel', {});
            await page.goto(groupUrl);

            // * The channel is in the view
            await teamOrChannelIsPresent(page, channel.display_name);

            // # Remove the channel
            await page.getByTestId(`${channel.display_name}_groupsyncable_remove`).click();
            await page.locator('#confirmModalButton').click();

            // # Click away and cancel navigating away
            await clickAwayAndCancel(page);
            await cancelNavigatingAway(page);

            // # Reload the page
            await page.goto(groupUrl);

            // * The channel is still visible
            await teamOrChannelIsPresent(page, channel.display_name);
        });

        /**
         * @objective Verify a channel removed from a group is removed when the page is saved.
         *
         * @precondition
         * Server has an enterprise license with LDAP and an OpenLDAP directory
         */
        test('does remove a channel when saved', TAGS, async ({pw}) => {
            const {adminClient, page, groupID, groupUrl, channel} = await setup(pw);

            // # Link a channel and reload the page
            await adminClient.linkGroupSyncable(groupID, channel.id, 'channel', {});
            await page.goto(groupUrl);

            // * The channel is in the view
            await teamOrChannelIsPresent(page, channel.display_name);

            // # Remove the channel
            await page.getByTestId(`${channel.display_name}_groupsyncable_remove`).click();
            await page.locator('#confirmModalButton').click();

            // # Click away, cancel navigating away and save
            await clickAwayAndCancel(page);
            await cancelNavigatingAway(page);
            await savePage(page);

            // # Reload the page
            await page.goto(groupUrl);

            // * The channel is no longer present; only its team, linked automatically with it, remains
            await expect(page.locator('.group-teams-and-channels-row')).toHaveCount(1);
            await expect(
                page.locator('.group-teams-and-channels--body').getByText(channel.display_name, {exact: true}),
            ).toHaveCount(0);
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
            const {page, groupUrl} = await setup(pw);

            // # Add a team and update its role
            const teamName = await addGroupSyncable(page, 'team');
            await changeRole(page, teamName, 'Team Admin');

            // # Click away, cancel navigating away and save
            await clickAwayAndCancel(page);
            await cancelNavigatingAway(page);
            await savePage(page);

            // # Reload the page
            await page.goto(groupUrl);

            // * The new role is visible
            await verifyRoleIsVisible(page, teamName, 'Team Admin');
        });

        /**
         * @objective Verify the role of an existing group team can be updated and saved.
         *
         * @precondition
         * Server has an enterprise license with LDAP and an OpenLDAP directory
         */
        test('updates the role for an existing team', TAGS, async ({pw}) => {
            const {adminClient, page, groupID, groupUrl, team} = await setup(pw);

            // # Link a team and reload the page
            await adminClient.linkGroupSyncable(groupID, team.id, 'team', {});
            await page.goto(groupUrl);
            await teamOrChannelIsPresent(page, team.display_name);

            // # Change the role, click away, cancel navigating away and save
            await changeRole(page, team.display_name, 'Team Admin');
            await clickAwayAndCancel(page);
            await cancelNavigatingAway(page);
            await savePage(page);

            // # Reload the page
            await page.goto(groupUrl);

            // * The new role is visible
            await verifyRoleIsVisible(page, team.display_name, 'Team Admin');
        });

        /**
         * @objective Verify a changed team role is discarded when the page is not saved.
         *
         * @precondition
         * Server has an enterprise license with LDAP and an OpenLDAP directory
         */
        test('does not update the role if not saved', TAGS, async ({pw}) => {
            const {adminClient, page, groupID, groupUrl, team} = await setup(pw);

            // # Link a team and reload the page
            await adminClient.linkGroupSyncable(groupID, team.id, 'team', {});
            await page.goto(groupUrl);
            await teamOrChannelIsPresent(page, team.display_name);

            // # Change the role, click away and cancel navigating away
            await changeRole(page, team.display_name, 'Team Admin');
            await clickAwayAndCancel(page);
            await cancelNavigatingAway(page);

            // # Reload the page
            await page.goto(groupUrl);

            // * The role is still Member
            await verifyRoleIsVisible(page, team.display_name, 'Member');
        });

        /**
         * @objective Verify the role of a team removed in the same edit is not updated.
         *
         * @precondition
         * Server has an enterprise license with LDAP and an OpenLDAP directory
         */
        test('does not update the role of a removed team', TAGS, async ({pw}) => {
            const {adminClient, page, groupID, groupUrl, team} = await setup(pw);

            // # Link a team and reload the page
            await adminClient.linkGroupSyncable(groupID, team.id, 'team', {});
            await page.goto(groupUrl);
            await teamOrChannelIsPresent(page, team.display_name);

            // # Change the role and then remove the team
            await changeRole(page, team.display_name, 'Team Admin');
            await removeAndConfirm(page, team.display_name);

            // # Click away, cancel navigating away and save
            await clickAwayAndCancel(page);
            await cancelNavigatingAway(page);
            await savePage(page);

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
            const {page, groupUrl} = await setup(pw);

            // # Add a channel and update its role
            const channelName = await addGroupSyncable(page, 'channel');
            await changeRole(page, channelName, 'Channel Admin');

            // # Click away, cancel navigating away and save
            await clickAwayAndCancel(page);
            await cancelNavigatingAway(page);
            await savePage(page);

            // # Reload the page
            await page.goto(groupUrl);

            // * The new role is visible
            await verifyRoleIsVisible(page, channelName, 'Channel Admin');
        });

        /**
         * @objective Verify the role of an existing group channel can be updated and saved.
         *
         * @precondition
         * Server has an enterprise license with LDAP and an OpenLDAP directory
         */
        test('updates the role for an existing channel', TAGS, async ({pw}) => {
            const {adminClient, page, groupID, groupUrl, channel} = await setup(pw);

            // # Link a channel and reload the page
            await adminClient.linkGroupSyncable(groupID, channel.id, 'channel', {});
            await page.goto(groupUrl);
            await teamOrChannelIsPresent(page, channel.display_name);

            // # Change the role, click away, cancel navigating away and save
            await changeRole(page, channel.display_name, 'Channel Admin');
            await clickAwayAndCancel(page);
            await cancelNavigatingAway(page);
            await savePage(page);

            // # Reload the page
            await page.goto(groupUrl);

            // * The new role is visible
            await verifyRoleIsVisible(page, channel.display_name, 'Channel Admin');
        });

        /**
         * @objective Verify a changed channel role is discarded when the page is not saved.
         *
         * @precondition
         * Server has an enterprise license with LDAP and an OpenLDAP directory
         */
        test('does not update the role if not saved', TAGS, async ({pw}) => {
            const {adminClient, page, groupID, groupUrl, channel} = await setup(pw);

            // # Link a channel and reload the page
            await adminClient.linkGroupSyncable(groupID, channel.id, 'channel', {});
            await page.goto(groupUrl);
            await teamOrChannelIsPresent(page, channel.display_name);

            // # Change the role, click away and cancel navigating away
            await changeRole(page, channel.display_name, 'Channel Admin');
            await clickAwayAndCancel(page);
            await cancelNavigatingAway(page);

            // # Reload the page
            await page.goto(groupUrl);

            // * The role is still Member
            await verifyRoleIsVisible(page, channel.display_name, 'Member');
        });

        /**
         * @objective Verify the role of a channel removed in the same edit is not updated.
         *
         * @precondition
         * Server has an enterprise license with LDAP and an OpenLDAP directory
         */
        test('does not update the role of a removed channel', TAGS, async ({pw}) => {
            const {adminClient, page, groupID, groupUrl, channel} = await setup(pw);

            // # Link a channel and reload the page
            await adminClient.linkGroupSyncable(groupID, channel.id, 'channel', {});
            await page.goto(groupUrl);
            await teamOrChannelIsPresent(page, channel.display_name);

            // # Change the role and then remove the channel
            await changeRole(page, channel.display_name, 'Channel Admin');
            await page.getByTestId(`${channel.display_name}_groupsyncable_remove`).click();
            await page.locator('#confirmModalButton').click();

            // # Click away, cancel navigating away and save
            await clickAwayAndCancel(page);
            await cancelNavigatingAway(page);
            await savePage(page);

            // * The group channel is removed (delete_at != 0) and its role was not updated
            const groupChannel = await adminClient.getGroupSyncable(groupID, channel.id, 'channel');
            expect(groupChannel.delete_at).not.toBe(0);
            expect(groupChannel.scheme_admin).toBe(false);
        });
    });
});
