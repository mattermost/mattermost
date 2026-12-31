// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

/**
 * @objective E2E coverage for the Team Settings Permission Policies tab: who sees it, authoring,
 * simulating, editing and deleting team permission rules, the save confirmation, the
 * self-exclusion check, the Bot accounts role and system admin access.
 * @reference MM-73158
 */

import type {Client4} from '@mattermost/client';

import type {PlaywrightExtended} from '@mattermost/playwright-lib';
import {expect, test} from '@mattermost/playwright-lib';

import {createTeamAdmin} from './helpers';
import {
    TEAM_PERMISSION_POLICY_FLAGS,
    createClearanceUser,
    ensureClearanceField,
    fillPermissionRule,
    getTeamPolicy,
    openPermissionPoliciesTab,
    permissionRuleNames,
    ruleRow,
    saveTeamPermissionRules,
    secretOnly,
    setClearance,
} from './team_permission_policies_helpers';

async function setup(pw: PlaywrightExtended) {
    await pw.ensureLicense();
    await pw.skipIfNoLicense();
    await pw.ensureFeatureFlag(TEAM_PERMISSION_POLICY_FLAGS);

    const {adminUser, adminClient, user, team} = await pw.initSetup();
    const field = await ensureClearanceField(adminClient);
    const teamAdmin = await createTeamAdmin(adminClient, team.id);
    return {adminUser, adminClient, user, team, field, teamAdmin};
}

/** Enables guest accounts and returns a function that puts back the value found. */
async function enableGuestAccounts(adminClient: Client4) {
    const config = await adminClient.getConfig();
    const previous = config.GuestAccountsSettings?.Enable ?? false;
    await adminClient.patchConfig({GuestAccountsSettings: {Enable: true}} as any);
    return () => adminClient.patchConfig({GuestAccountsSettings: {Enable: previous}} as any);
}

async function openRowMenuItem(page: any, row: any, item: 'Edit' | 'Delete') {
    await row.getByRole('button', {name: 'Policy actions menu'}).click();
    await page.getByRole('menuitem', {name: item}).click();
}

/**
 * @objective Verify the Permission Policies tab is shown to a team admin and hidden from a member of the same team.
 */
test(
    'MM-73158_1 tab is visible to the team admin and hidden from a team member',
    {tag: '@team_settings'},
    async ({pw}) => {
        const {user, team, teamAdmin} = await setup(pw);

        // # Open Team Settings as the team admin
        const {channelsPage: adminView} = await pw.testBrowser.login(teamAdmin);
        await adminView.goto(team.name, 'town-square');
        await adminView.toBeVisible();
        const teamSettings = await adminView.openTeamSettings();

        // * Verify the Permission Policies tab is listed
        await expect(teamSettings.container.getByTestId('permission_policies-tab-button')).toBeVisible();

        // # Open the team menu as a member of the same team
        const {page: memberPage, channelsPage: memberView} = await pw.testBrowser.login(user);
        await memberView.goto(team.name, 'town-square');
        await memberView.toBeVisible();
        await memberPage.locator('#sidebarTeamMenuButton').click();

        // * Verify the member has no way into Team Settings
        await expect(memberPage.getByRole('menu')).toBeVisible();
        await expect(memberPage.getByRole('menuitem', {name: 'Team settings'})).toHaveCount(0);

        // * Verify the member can't read the team policy either
        const memberClient = (await pw.makeClient(user as any, {useCache: false})).client;
        await expect(getTeamPolicy(memberClient, team.id)).rejects.toMatchObject({status_code: 403});
    },
);

/**
 * @objective Verify a team admin can add a Channel Write Access policy, simulate it (a guest shows as denied because no policy covers their role), and edit and delete it from the list.
 */
test(
    'MM-73158_2 team admin adds, simulates, edits and deletes a team permission policy',
    {tag: '@team_settings'},
    async ({pw}) => {
        const {adminClient, team, field, teamAdmin} = await setup(pw);
        const restoreGuests = await enableGuestAccounts(adminClient);
        try {
            await setClearance(adminClient, field, teamAdmin.id, 'Secret');
            const guest = await createClearanceUser(adminClient, field, 'Secret', team.id);
            await adminClient.demoteUserToGuest(guest.id);

            const {page, channelsPage} = await pw.testBrowser.login(teamAdmin);
            await channelsPage.goto(team.name, 'town-square');
            await channelsPage.toBeVisible();
            const {tab} = await openPermissionPoliciesTab(channelsPage);

            // # Add a Members policy on Channel Write Access with an attribute condition
            await tab.getByRole('button', {name: 'Add policy'}).click();
            await fillPermissionRule(tab, page, {
                name: 'Channel posting',
                value: 'Secret',
                permissions: ['channel_write_access'],
            });

            // # Simulate the rule and look up the guest
            await tab.getByRole('button', {name: 'Simulate rules'}).click();
            const simulate = page.locator('.SimulateAccessModal');
            await expect(simulate).toBeVisible();
            await simulate.getByTestId('simulate-access-search').fill(guest.username);

            // * Verify the guest is denied because no policy covers their role
            const guestRow = simulate.locator('tr').filter({hasText: guest.username});
            await expect(guestRow).toContainText('Denied', {timeout: 15_000});
            await expect(guestRow).toContainText('no policy covers this role');
            await page.keyboard.press('Escape');
            await expect(simulate).toHaveCount(0);

            // # Save the policy
            await tab.getByTestId('saveSetting').click();

            // * Verify the row lists the name, role and permission
            const row = ruleRow(tab, 'Channel posting');
            await expect(row).toBeVisible({timeout: 15_000});
            await expect(row).toContainText('Members');
            await expect(row).toContainText('Channel Write Access');

            // # Edit the policy name
            await openRowMenuItem(page, row, 'Edit');
            const nameInput = tab.getByPlaceholder('Add a unique policy name');
            await expect(nameInput).toHaveValue('Channel posting');
            await nameInput.fill('Member posting');
            await tab.getByTestId('saveSetting').click();

            // * Verify the list shows the new name only
            await expect(ruleRow(tab, 'Member posting')).toBeVisible({timeout: 15_000});
            await expect(ruleRow(tab, 'Channel posting')).toHaveCount(0);
            expect(permissionRuleNames((await getTeamPolicy(adminClient, team.id)).policy)).toEqual(['Member posting']);

            // # Delete the policy through the confirmation
            await openRowMenuItem(page, ruleRow(tab, 'Member posting'), 'Delete');
            const confirm = page.locator('.modal-content').filter({hasText: 'Confirm Policy Deletion'});
            await expect(confirm).toContainText(
                'Are you sure you want to delete this policy? This action cannot be undone.',
            );
            await confirm.getByRole('button', {name: 'Delete Policy'}).click();

            // * Verify the policy is gone
            await expect(tab.getByText('No permission policies found')).toBeVisible({timeout: 15_000});
            expect(permissionRuleNames((await getTeamPolicy(adminClient, team.id)).policy)).toEqual([]);
        } finally {
            await restoreGuests();
        }
    },
);

/**
 * @objective Verify a Channel Read Access policy asks for confirmation with the team scope sentence, and an Upload Files policy saves without one.
 */
test(
    'MM-73158_3 read access policy confirms with the team scope, upload policy saves directly',
    {tag: '@team_settings'},
    async ({pw}) => {
        const {adminClient, team, field, teamAdmin} = await setup(pw);
        await setClearance(adminClient, field, teamAdmin.id, 'Secret');

        const {page, channelsPage} = await pw.testBrowser.login(teamAdmin);
        await channelsPage.goto(team.name, 'town-square');
        await channelsPage.toBeVisible();
        const {tab} = await openPermissionPoliciesTab(channelsPage);

        // # Add a Channel Read Access policy the team admin satisfies and save
        await tab.getByRole('button', {name: 'Add policy'}).click();
        await fillPermissionRule(tab, page, {
            name: 'Secret readers',
            value: 'Secret',
            permissions: ['channel_read_access'],
        });
        await tab.getByTestId('saveSetting').click();

        // * Verify the confirmation names the team
        const confirm = page.locator('#channel-access-confirm-modal');
        await expect(confirm).toBeVisible();
        await expect(confirm).toContainText(
            `This policy controls Channel Read Access across every channel in ${team.display_name}.`,
        );

        // # Confirm
        await confirm.getByRole('button', {name: 'Save policy'}).click();

        // * Verify the policy is listed
        await expect(ruleRow(tab, 'Secret readers')).toBeVisible({timeout: 15_000});

        // # Add an Upload Files policy and save
        await tab.getByRole('button', {name: 'Add policy'}).click();
        await fillPermissionRule(tab, page, {
            name: 'Secret uploads',
            value: 'Secret',
            permissions: ['upload_file_attachment'],
        });
        await tab.getByTestId('saveSetting').click();

        // * Verify it saves without a confirmation
        await expect(ruleRow(tab, 'Secret uploads')).toBeVisible({timeout: 15_000});
        await expect(confirm).toHaveCount(0);
        expect(permissionRuleNames((await getTeamPolicy(adminClient, team.id)).policy)).toEqual([
            'Secret readers',
            'Secret uploads',
        ]);
    },
);

/**
 * @objective Verify a team admin of one team can't see another team's permission rules, by API or in the other team's Team Settings.
 */
test("MM-73158_4 team admin of team A can't see team B's rules", {tag: '@team_settings'}, async ({pw}) => {
    const {adminClient, team: teamA, teamAdmin: adminA} = await setup(pw);
    const teamB = await adminClient.createTeam({...(await pw.random.team()), type: 'O'} as any);
    const adminB = await createTeamAdmin(adminClient, teamB.id);
    await saveTeamPermissionRules(adminClient, teamA, [
        {name: 'Team A posting', role: 'team_user', expression: secretOnly, actions: ['channel_write_access']},
    ]);
    await saveTeamPermissionRules(adminClient, teamB, [
        {name: 'Team B posting', role: 'team_user', expression: secretOnly, actions: ['channel_write_access']},
    ]);

    // * Verify team A's admin can't read team B's policy by API
    const clientA = (await pw.makeClient(adminA as any, {useCache: false})).client;
    await expect(getTeamPolicy(clientA, teamB.id)).rejects.toMatchObject({status_code: 403});

    // # Add team A's admin to team B as a plain member and open team B
    await adminClient.addToTeam(teamB.id, adminA.id);
    const {page: pageA, channelsPage: viewA} = await pw.testBrowser.login(adminA);
    await viewA.goto(teamB.name, 'town-square');
    await viewA.toBeVisible();
    await pageA.locator('#sidebarTeamMenuButton').click();

    // * Verify team A's admin has no Team Settings, and so no tab, in team B
    await expect(pageA.getByRole('menu')).toBeVisible();
    await expect(pageA.getByRole('menuitem', {name: 'Team settings'})).toHaveCount(0);

    // # Open team B's tab as team B's admin
    const {channelsPage: viewB} = await pw.testBrowser.login(adminB);
    await viewB.goto(teamB.name, 'town-square');
    await viewB.toBeVisible();
    const {tab} = await openPermissionPoliciesTab(viewB);

    // * Verify team B's tab lists only team B's rule
    await expect(ruleRow(tab, 'Team B posting')).toBeVisible({timeout: 15_000});
    await expect(tab.getByText('Team A posting')).toHaveCount(0);
});

/**
 * @objective Verify a Members Channel Read Access rule the team admin fails, with no Team administrators rule, is refused with the self-exclusion message and not saved.
 */
test(
    'MM-73158_5 self-exclusion blocks a read rule that would lock out the team admin',
    {tag: '@team_settings'},
    async ({pw}) => {
        const {adminClient, team, field, teamAdmin} = await setup(pw);
        await setClearance(adminClient, field, teamAdmin.id, 'Public');

        const {page, channelsPage} = await pw.testBrowser.login(teamAdmin);
        await channelsPage.goto(team.name, 'town-square');
        await channelsPage.toBeVisible();
        const {tab} = await openPermissionPoliciesTab(channelsPage);

        // # Add a Members Channel Read Access rule the team admin doesn't satisfy, and confirm
        await tab.getByRole('button', {name: 'Add policy'}).click();
        await fillPermissionRule(tab, page, {
            name: 'Secret readers',
            value: 'Secret',
            permissions: ['channel_read_access'],
        });
        await tab.getByTestId('saveSetting').click();
        await page.locator('#channel-access-confirm-modal').getByRole('button', {name: 'Save policy'}).click();

        // * Verify the server's self-exclusion message is shown and nothing is saved
        await expect(tab.getByText('You do not satisfy one or more conditions in this policy.')).toBeVisible({
            timeout: 15_000,
        });
        expect(permissionRuleNames((await getTeamPolicy(adminClient, team.id)).policy)).toEqual([]);
    },
);

/**
 * @objective Verify a Guest users rule on Channel Write Access saves even though the team admin doesn't satisfy it.
 */
test(
    "MM-73158_6 guest users write rule the team admin doesn't satisfy saves",
    {tag: '@team_settings'},
    async ({pw}) => {
        const {adminClient, team, field, teamAdmin} = await setup(pw);
        await setClearance(adminClient, field, teamAdmin.id, 'Public');

        const {page, channelsPage} = await pw.testBrowser.login(teamAdmin);
        await channelsPage.goto(team.name, 'town-square');
        await channelsPage.toBeVisible();
        const {tab} = await openPermissionPoliciesTab(channelsPage);

        // # Add a Guest users Channel Write Access rule requiring a value the team admin lacks, and save
        await tab.getByRole('button', {name: 'Add policy'}).click();
        await fillPermissionRule(tab, page, {
            name: 'Guest posting',
            role: 'team_guest',
            value: 'Secret',
            permissions: ['channel_write_access'],
        });
        await tab.getByTestId('saveSetting').click();

        // * Verify it saves and is listed under Guest users
        const row = ruleRow(tab, 'Guest posting');
        await expect(row).toBeVisible({timeout: 15_000});
        await expect(row).toContainText('Guest users');
        expect(permissionRuleNames((await getTeamPolicy(adminClient, team.id)).policy)).toEqual(['Guest posting']);
    },
);

/**
 * @objective Verify the Bot accounts role offers the channel actions and the file and burn-on-read actions.
 */
test(
    'MM-73158_7 bot accounts role offers channel, file and burn-on-read actions',
    {tag: '@team_settings'},
    async ({pw}) => {
        const {team, teamAdmin} = await setup(pw);

        const {page, channelsPage} = await pw.testBrowser.login(teamAdmin);
        await channelsPage.goto(team.name, 'town-square');
        await channelsPage.toBeVisible();
        const {tab} = await openPermissionPoliciesTab(channelsPage);

        // # Start a policy for the Bot accounts role and open the permission menu
        await tab.getByRole('button', {name: 'Add policy'}).click();
        await tab.locator('#pp-role-selector-btn').click();
        await page.locator('#pp-role-option-system_bot').click();
        await expect(tab.locator('#pp-role-selector-btn')).toContainText('Bot accounts');
        await tab.getByRole('button', {name: 'Add permission'}).click();

        // * Verify all six actions are offered
        for (const action of [
            'channel_read_access',
            'channel_write_access',
            'channel_management_access',
            'upload_file_attachment',
            'download_file_attachment',
            'create_burn_on_read_post',
        ]) {
            await expect(page.locator(`#pp-add-permission-${action}`)).toBeVisible();
        }
        await page.keyboard.press('Escape');
    },
);

/**
 * @objective Verify a system admin can open a team's Team Settings and edit one of its permission rules.
 */
test(
    "MM-73158_8 system admin edits a team's permission rule in Team Settings",
    {tag: '@team_settings'},
    async ({pw}) => {
        const {adminUser, adminClient, team} = await setup(pw);
        await saveTeamPermissionRules(adminClient, team, [
            {name: 'Channel posting', role: 'team_user', expression: secretOnly, actions: ['channel_write_access']},
        ]);

        const {page, channelsPage} = await pw.testBrowser.login(adminUser);
        await channelsPage.goto(team.name, 'town-square');
        await channelsPage.toBeVisible();
        const {tab} = await openPermissionPoliciesTab(channelsPage);

        // # Edit the rule's name and save
        await openRowMenuItem(page, ruleRow(tab, 'Channel posting'), 'Edit');
        await tab.getByPlaceholder('Add a unique policy name').fill('Member posting');
        await tab.getByTestId('saveSetting').click();

        // * Verify the renamed rule is listed and stored
        await expect(ruleRow(tab, 'Member posting')).toBeVisible({timeout: 15_000});
        expect(permissionRuleNames((await getTeamPolicy(adminClient, team.id)).policy)).toEqual(['Member posting']);
    },
);
