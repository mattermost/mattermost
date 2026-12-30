// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

/**
 * @objective E2E coverage for team permission policies with the TeamPermissionPolicies flag off:
 * no tab, no new rules through the API, and the neighbouring membership and permission policy
 * screens unchanged. Runs on its own against a server with the flag off.
 * @reference MM-73158
 */

import type {PlaywrightExtended} from '@mattermost/playwright-lib';
import {expect, test} from '@mattermost/playwright-lib';

import {navigateToPermissionPoliciesPage} from '../../system_console/abac/support';

import {createTeamAdmin} from './helpers';
import {
    ensureClearanceField,
    getTeamPolicy,
    saveTeamPermissionRules,
    secretOnly,
} from './team_permission_policies_helpers';

const FLAG_OFF = {
    PermissionPolicies: true,
    TeamPermissionPolicies: false,
    ChannelPermissionActions: true,
    PolicySimulation: true,
};

async function setup(pw: PlaywrightExtended) {
    await pw.ensureLicense();
    await pw.skipIfNoLicense();
    await pw.ensureFeatureFlag(FLAG_OFF);
    return pw.initSetup();
}

/**
 * @objective Verify the Permission Policies tab is hidden from the team admin and the system admin when the flag is off.
 */
test('MM-73158_40 tab is hidden for the team admin and the system admin', {tag: '@team_settings'}, async ({pw}) => {
    const {adminUser, adminClient, team} = await setup(pw);
    const teamAdmin = await createTeamAdmin(adminClient, team.id);

    for (const user of [teamAdmin, adminUser]) {
        // # Open Team Settings
        const {channelsPage} = await pw.testBrowser.login(user);
        await channelsPage.goto(team.name, 'town-square');
        await channelsPage.toBeVisible();
        const teamSettings = await channelsPage.openTeamSettings();

        // * Verify the membership tabs are there and the Permission Policies tab isn't
        await expect(teamSettings.container.getByTestId('team_membership-tab-button')).toBeVisible();
        await expect(teamSettings.container.getByTestId('access_policies-tab-button')).toBeVisible();
        await expect(teamSettings.container.getByTestId('permission_policies-tab-button')).toHaveCount(0);
        await teamSettings.close();
    }
});

/**
 * @objective Verify saving the team policy with a new permission rule through the API returns 501 when the flag is off.
 */
test('MM-73158_41 API save of a new team permission rule returns 501', {tag: '@team_settings'}, async ({pw}) => {
    const {adminClient, team} = await setup(pw);
    await ensureClearanceField(adminClient);

    // # Save the team policy with a permission rule
    const save = saveTeamPermissionRules(adminClient, team, [
        {name: 'Channel posting', role: 'team_user', expression: secretOnly, actions: ['channel_write_access']},
    ]);

    // * Verify the server refuses it with 501 and stores nothing
    await expect(save).rejects.toMatchObject({status_code: 501});
    expect((await getTeamPolicy(adminClient, team.id)).policy ?? null).toBeNull();
});

/**
 * @objective Verify the Team Membership tab, the Channel Membership tab and the System Console Permission Policies page work as before when the flag is off.
 */
test(
    'MM-73158_42 membership tabs and System Console Permission Policies page work as before',
    {tag: '@team_settings'},
    async ({pw}) => {
        const {adminUser, team} = await setup(pw);

        const {page, channelsPage} = await pw.testBrowser.login(adminUser);
        await channelsPage.goto(team.name, 'town-square');
        await channelsPage.toBeVisible();
        const teamSettings = await channelsPage.openTeamSettings();

        // # Open the Team Membership tab
        await teamSettings.container.getByTestId('team_membership-tab-button').click();

        // * Verify the membership rule editor is shown
        const membershipTab = teamSettings.container.locator('.TeamMembershipTab');
        await expect(membershipTab.getByTestId('table-editor')).toBeVisible();
        await expect(membershipTab.getByRole('button', {name: /Add attribute/})).toBeVisible();

        // # Open the Channel Membership tab
        await teamSettings.container.getByTestId('access_policies-tab-button').click();

        // * Verify its policy list is shown
        await expect(teamSettings.container.getByText('No policies found')).toBeVisible({timeout: 10_000});
        await teamSettings.close();

        // # Open the System Console Permission Policies page
        await navigateToPermissionPoliciesPage(page);

        // * Verify the page lists system permission policies and offers Add policy
        await expect(page.getByRole('heading', {name: 'Permission Policies'})).toBeVisible();
        await expect(page.getByRole('button', {name: 'Add policy'})).toBeVisible();
    },
);

/**
 * @objective Verify the System Console team page shows no Permission Policies section to a system admin who is a member of the team when the flag is off.
 */
test(
    'MM-73158_43 System Console team page shows no Permission Policies section',
    {tag: '@team_settings'},
    async ({pw}) => {
        const {adminUser, adminClient, team} = await setup(pw);

        // * Verify the system admin is a member, so only the flag can hide the section
        const member = await adminClient.getTeamMember(team.id, adminUser.id);
        expect(member.delete_at).toBe(0);

        // # Open the team's System Console page
        const {systemConsolePage} = await pw.testBrowser.login(adminUser);
        const {page} = systemConsolePage;
        await page.goto(`/admin_console/user_management/teams/${team.id}`);

        // * Verify the page has loaded its team sections and has no Permission Policies section
        await expect(page.getByRole('textbox', {name: 'Team Name'})).toHaveValue(team.display_name, {timeout: 15_000});
        await expect(page.getByText('Team Management', {exact: true})).toBeVisible();
        await expect(page.locator('#team_permission_policies')).toHaveCount(0);
    },
);
