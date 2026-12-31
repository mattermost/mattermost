// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

/**
 * @objective E2E coverage for team permission rules next to the team's membership rule: a
 * permission-only team isn't membership-governed, the two tabs keep each other's rules, and the
 * permission rules survive archive, restore and assignment of a parent membership policy.
 * @reference MM-73158
 */

import type {PlaywrightExtended} from '@mattermost/playwright-lib';
import {expect, test} from '@mattermost/playwright-lib';

import {fillSingleConditionValue} from '../../system_console/abac/support';

import {createParentMembershipPolicy, createTeamAdmin, waitForAttributeViewToInclude} from './helpers';
import {
    CLEARANCE_FIELD,
    TEAM_PERMISSION_POLICY_FLAGS,
    createClearanceUser,
    ensureClearanceField,
    expectPostDenied,
    getTeamPolicy,
    hasMembershipRule,
    loginClient,
    membershipRule,
    openPermissionPoliciesTab,
    permissionRuleNames,
    permissionRules,
    ruleRow,
    saveTeamPermissionRules,
    secretOnly,
    setClearance,
} from './team_permission_policies_helpers';

const postingRules = [
    {name: 'Admin posting', role: 'team_admin' as const, expression: 'true', actions: ['channel_write_access']},
    {name: 'Channel posting', role: 'team_user' as const, expression: secretOnly, actions: ['channel_write_access']},
];

/** Creates a team with the two posting rules only, and a member without the Secret clearance. */
async function setupPermissionOnlyTeam(pw: PlaywrightExtended) {
    await pw.ensureLicense();
    await pw.skipIfNoLicense();
    await pw.ensureFeatureFlag(TEAM_PERMISSION_POLICY_FLAGS);

    const {adminUser, adminClient, team} = await pw.initSetup();
    const field = await ensureClearanceField(adminClient);
    const publicMember = await createClearanceUser(adminClient, field, 'Public', team.id);
    await saveTeamPermissionRules(adminClient, team, postingRules);
    const townSquare = await adminClient.getChannelByName(team.id, 'town-square');
    return {adminUser, adminClient, team, field, publicMember, townSquare};
}

/**
 * @objective Verify a team with only permission rules shows no membership rule in the Team Membership tab, and a user who fails the permission rule can still be added to the team.
 */
test(
    'MM-73158_20 permission-only team has no membership rule and accepts a user failing the permission rule',
    {tag: '@team_settings'},
    async ({pw}) => {
        const {adminClient, team, field} = await setupPermissionOnlyTeam(pw);
        const teamAdmin = await createTeamAdmin(adminClient, team.id);
        const newcomer = await createClearanceUser(adminClient, field, 'Public');

        // * Verify the team isn't membership-governed
        const stored = await getTeamPolicy(adminClient, team.id);
        expect(stored.enforced).toBeFalsy();
        expect(hasMembershipRule(stored.policy)).toBe(false);

        // # Open the Team Membership tab as the team admin
        const {channelsPage} = await pw.testBrowser.login(teamAdmin);
        await channelsPage.goto(team.name, 'town-square');
        await channelsPage.toBeVisible();
        const teamSettings = await channelsPage.openTeamSettings();
        await teamSettings.container.getByTestId('team_membership-tab-button').click();
        const tab = teamSettings.container.locator('.TeamMembershipTab');

        // * Verify the tab shows an empty membership rule
        await expect(tab.getByTestId('table-editor')).toBeVisible();
        await expect(tab.getByTestId('table-editor')).not.toContainText(CLEARANCE_FIELD);
        await expect(tab.locator('#autoAddMembersCheckbox')).toBeDisabled();
        await expect(tab.locator('.TeamMembershipTab__systemPolicies')).not.toBeVisible();

        // # Add a user who fails the Channel posting rule to the team, as the team admin
        const teamAdminClient = await loginClient(pw, teamAdmin);
        await teamAdminClient.addToTeam(team.id, newcomer.id);

        // * Verify the user is a member of the team
        const member = await adminClient.getTeamMember(team.id, newcomer.id);
        expect(member.delete_at).toBe(0);
    },
);

/**
 * @objective Verify saving a membership rule in the Team Membership tab keeps the permission rules, and editing a permission rule keeps the membership rule.
 */
test(
    'MM-73158_21 membership rule and permission rules keep each other across both tabs',
    {tag: '@team_settings'},
    async ({pw}) => {
        const {adminClient, team, field} = await setupPermissionOnlyTeam(pw);
        const teamAdmin = await createTeamAdmin(adminClient, team.id);
        await setClearance(adminClient, field, teamAdmin.id, 'Secret');
        await waitForAttributeViewToInclude(adminClient, secretOnly, [teamAdmin.id]);

        const {page, channelsPage} = await pw.testBrowser.login(teamAdmin);
        await channelsPage.goto(team.name, 'town-square');
        await channelsPage.toBeVisible();
        const teamSettings = await channelsPage.openTeamSettings();

        // # Add a membership rule requiring Secret in the Team Membership tab and save
        await teamSettings.container.getByTestId('team_membership-tab-button').click();
        const membershipTab = teamSettings.container.locator('.TeamMembershipTab');
        await membershipTab.getByRole('button', {name: /Add attribute/}).click();
        await page.locator('[id^="attribute-selector-menu"] li').filter({hasText: CLEARANCE_FIELD}).first().click();
        await fillSingleConditionValue(page, 'Secret');
        await membershipTab.getByTestId('SaveChangesPanel__save-btn').click();
        const confirm = page.locator('.ConfirmModal').filter({hasText: 'Save team membership rules?'});
        await confirm.getByRole('button', {name: 'Save'}).click();
        await expect(confirm).not.toBeVisible({timeout: 15_000});

        // * Verify the stored team policy has the membership rule and both permission rules unchanged
        await expect
            .poll(async () => hasMembershipRule((await getTeamPolicy(adminClient, team.id)).policy), {timeout: 15_000})
            .toBe(true);
        const afterMembershipSave = (await getTeamPolicy(adminClient, team.id)).policy;
        expect(membershipRule(afterMembershipSave)?.expression).toContain(CLEARANCE_FIELD);
        expect(permissionRules(afterMembershipSave)).toEqual(postingRules);

        // # Open the Permission Policies tab
        await teamSettings.container.getByTestId('permission_policies-tab-button').click();
        const tab = teamSettings.container.locator('#permissionPoliciesSettings');

        // * Verify both permission rules are listed
        await expect(ruleRow(tab, 'Admin posting')).toBeVisible({timeout: 15_000});
        await expect(ruleRow(tab, 'Channel posting')).toBeVisible();

        // # Rename a permission rule and save
        await ruleRow(tab, 'Channel posting').getByRole('button', {name: 'Policy actions menu'}).click();
        await page.getByRole('menuitem', {name: 'Edit'}).click();
        await tab.getByPlaceholder('Add a unique policy name').fill('Member posting');
        await tab.getByTestId('saveSetting').click();
        await expect(ruleRow(tab, 'Member posting')).toBeVisible({timeout: 15_000});

        // * Verify the membership rule is unchanged and only the edited rule's name changed
        const stored = (await getTeamPolicy(adminClient, team.id)).policy;
        expect(membershipRule(stored)).toEqual(membershipRule(afterMembershipSave));
        expect(permissionRules(stored)).toEqual([postingRules[0], {...postingRules[1], name: 'Member posting'}]);
    },
);

/**
 * @objective Verify archiving and restoring a team keeps its permission rules listed and enforced.
 */
test('MM-73158_22 archive and restore keep the team permission rules', {tag: '@team_settings'}, async ({pw}) => {
    const {adminUser, adminClient, team, publicMember, townSquare} = await setupPermissionOnlyTeam(pw);

    // # Archive and restore the team
    await adminClient.deleteTeam(team.id);
    await adminClient.unarchiveTeam(team.id);

    // * Verify the permission rules are still stored
    expect(permissionRuleNames((await getTeamPolicy(adminClient, team.id)).policy)).toEqual([
        'Admin posting',
        'Channel posting',
    ]);

    // * Verify they are listed in the Permission Policies tab
    const {channelsPage} = await pw.testBrowser.login(adminUser);
    await channelsPage.goto(team.name, 'town-square');
    await channelsPage.toBeVisible();
    const {tab} = await openPermissionPoliciesTab(channelsPage);
    await expect(ruleRow(tab, 'Admin posting')).toBeVisible({timeout: 15_000});
    await expect(ruleRow(tab, 'Channel posting')).toBeVisible();

    // * Verify they are still enforced on a post
    await expectPostDenied(await loginClient(pw, publicMember), townSquare.id);
});

/**
 * @objective Verify assigning a parent membership policy to a team with permission rules succeeds and keeps the rules listed and enforced.
 */
test(
    'MM-73158_23 assigning a parent membership policy keeps the team permission rules',
    {tag: '@team_settings'},
    async ({pw}) => {
        const {adminUser, adminClient, team, publicMember, townSquare} = await setupPermissionOnlyTeam(pw);
        const parent = await createParentMembershipPolicy(
            adminClient,
            `Parent ${pw.random.id()}`,
            `user.attributes.${CLEARANCE_FIELD} != ""`,
        );

        // # Assign the parent policy to the team as a system admin
        const response = await fetch(`${adminClient.getBaseRoute()}/access_control_policies/${parent.id}/assign`, {
            method: 'POST',
            headers: {'Content-Type': 'application/json', Authorization: `Bearer ${adminClient.getToken()}`},
            body: JSON.stringify({team_ids: [team.id]}),
        });

        // * Verify the call returns 200
        expect(response.status, await response.clone().text()).toBe(200);

        // * Verify the team imports the parent and keeps both permission rules
        const stored = (await getTeamPolicy(adminClient, team.id)).policy;
        expect(stored.imports).toEqual([parent.id]);
        expect(permissionRuleNames(stored)).toEqual(['Admin posting', 'Channel posting']);

        // * Verify they are listed in the Permission Policies tab
        const {channelsPage} = await pw.testBrowser.login(adminUser);
        await channelsPage.goto(team.name, 'town-square');
        await channelsPage.toBeVisible();
        const {tab} = await openPermissionPoliciesTab(channelsPage);
        await expect(ruleRow(tab, 'Admin posting')).toBeVisible({timeout: 15_000});
        await expect(ruleRow(tab, 'Channel posting')).toBeVisible();

        // * Verify they are still enforced on a post
        await expectPostDenied(await loginClient(pw, publicMember), townSquare.id);
    },
);
