// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import type {Client4} from '@mattermost/client';
import type {Team} from '@mattermost/types/teams';
import type {UserPropertyField} from '@mattermost/types/properties_user';

import {expect, test} from '@mattermost/playwright-lib';

import {createUserAttributeField, createUserForABAC} from '../abac/support';

const secretOnly = (field: string) => `user.attributes.${field} == "Secret"`;

const permissionRules = (field: string) => [
    {name: 'Admin posting', role: 'team_admin', actions: ['channel_write_access'], expression: secretOnly(field)},
    {name: 'Channel posting', role: 'team_user', actions: ['channel_write_access'], expression: secretOnly(field)},
];

async function saveTeamPolicy(adminClient: Client4, team: Team, rules: unknown[], imports: string[] = []) {
    return (adminClient as any).doFetch(`${adminClient.getBaseRoute()}/access_control_policies`, {
        method: 'put',
        body: JSON.stringify({
            id: team.id,
            name: team.display_name,
            type: 'team',
            version: 'v0.4',
            revision: 0,
            imports,
            rules,
        }),
    });
}

async function getTeamPolicy(adminClient: Client4, teamId: string) {
    return (adminClient as any).doFetch(`${adminClient.getBaseRoute()}/teams/${teamId}/access_control/policy`, {
        method: 'get',
    });
}

const CLEARANCE_FIELD = 'TeamPolicyClearance';

/**
 * Reuses one attribute field across the tests: the server caps the number of user
 * attribute fields, and tests don't delete the ones they create.
 */
async function ensureClearanceField(adminClient: Client4): Promise<UserPropertyField> {
    const fields: UserPropertyField[] = await adminClient.getCustomProfileAttributeFields();
    return fields.find((f) => f.name === CLEARANCE_FIELD) ?? createUserAttributeField(adminClient, CLEARANCE_FIELD);
}

/**
 * Creates a team with a member whose attribute fails both permission rules, and saves the
 * membership rule plus the two team permission rules on the team's policy. Also returns a
 * system admin who is not a member of the team. The team is open unless `private` is set.
 */
async function setupTeamWithPolicies(pw: any, {membership = '!= ""', private: isPrivate = false} = {}) {
    await pw.ensureLicense();
    await pw.skipIfNoLicense();
    await pw.ensureFeatureFlag('TeamPermissionPolicies', true);

    const {adminUser, adminClient, user: outsideAdmin} = await pw.initSetup();
    await adminClient.updateUserRoles(outsideAdmin.id, 'system_user system_admin');
    const field = await ensureClearanceField(adminClient);
    const team: Team = await adminClient.createTeam({
        ...(await pw.random.team()),
        type: isPrivate ? 'I' : 'O',
        allow_open_invite: !isPrivate,
    });

    const member = await createUserForABAC(adminClient, {[field.id]: field}, [
        {name: field.name, value: 'Public', type: 'text'},
    ]);
    await adminClient.addToTeam(team.id, member.id);

    const membershipRule = {
        actions: ['membership'],
        expression: `user.attributes.${field.name} ${membership}`,
        metadata: {auto_add: ''},
    };
    await saveTeamPolicy(adminClient, team, [membershipRule, ...permissionRules(field.name)]);

    return {adminUser, adminClient, outsideAdmin, field, team, member};
}

async function expectNotMember(adminClient: Client4, teamId: string, userId: string) {
    await expect(adminClient.getTeamMember(teamId, userId)).rejects.toMatchObject({status_code: 404});
}

async function expectMember(adminClient: Client4, teamId: string, userId: string) {
    const teamMember = await adminClient.getTeamMember(teamId, userId);
    expect(teamMember.delete_at).toBe(0);
}

async function expectPostRejected(pw: any, user: {username: string; password: string}, teamId: string) {
    const {client} = await pw.makeClient({username: user.username, password: user.password}, {useCache: false});
    const channel = await client.getChannelByName(teamId, 'town-square');
    await expect(client.createPost({channel_id: channel.id, message: 'blocked post'} as any)).rejects.toMatchObject({
        server_error_id: 'api.channel.channel_write_access.abac_denied.app_error',
    });
}

async function expectSectionLists(page: any) {
    const section = page.locator('#team_permission_policies');
    await expect(section.getByText('Permission Policies', {exact: true})).toBeVisible();
    for (const [name, role] of [
        ['Admin posting', 'Team administrators'],
        ['Channel posting', 'Members'],
    ]) {
        const row = section.locator('.team-policy-list__row', {hasText: name});
        await expect(row).toContainText(role);
        await expect(row).toContainText('Channel Write Access');
    }
}

/**
 * @objective Verify the System Console team page lists the team's permission policies read-only to a system admin outside the team.
 */
test('lists the team permission policies on the System Console team page', {tag: '@system_console'}, async ({pw}) => {
    const {team, outsideAdmin} = await setupTeamWithPolicies(pw);

    // # Open the team's System Console page as a system admin outside the team
    const {systemConsolePage} = await pw.testBrowser.login(outsideAdmin);
    const {page} = systemConsolePage;
    await page.goto(`/admin_console/user_management/teams/${team.id}`);

    // * Verify both policies are listed with role and permissions, and nothing in the section edits them in place
    await expectSectionLists(page);
    const section = page.locator('#team_permission_policies');
    await expect(section.getByRole('button', {name: 'Open Team Settings'})).toBeEnabled();
    await expect(section.getByRole('button', {name: 'Edit Admin posting'})).toBeVisible();
    await expect(section.getByRole('button', {name: 'Edit Channel posting'})).toBeVisible();
    await expect(section.getByRole('textbox')).toHaveCount(0);
});

/**
 * @objective Verify Open Team Settings takes a system admin outside the team into the team, on the Permission Policies tab of Team Settings.
 */
test(
    'Open Team Settings joins the team and lands on its Permission Policies tab',
    {tag: '@system_console'},
    async ({pw}) => {
        const {adminClient, team, outsideAdmin} = await setupTeamWithPolicies(pw);
        await expectNotMember(adminClient, team.id, outsideAdmin.id);

        const {systemConsolePage} = await pw.testBrowser.login(outsideAdmin);
        const {page} = systemConsolePage;
        await page.goto(`/admin_console/user_management/teams/${team.id}`);

        // # Click Open Team Settings
        await page.locator('#team_permission_policies').getByRole('button', {name: 'Open Team Settings'}).click();

        // * Verify the team opens with Team Settings on its Permission Policies tab, listing the team's policies
        await expect(page).toHaveURL(new RegExp(`/${team.name}/`));
        const dialog = page.getByRole('dialog', {name: 'Team Settings'});
        await expect(dialog.getByRole('tab', {name: 'permission policies'})).toHaveAttribute('aria-selected', 'true');
        await expect(
            dialog.getByText(`These policies can restrict permissions across all channels in ${team.display_name}.`, {
                exact: false,
            }),
        ).toBeVisible();
        await expect(dialog.getByText('Channel posting')).toBeVisible();

        // * Verify the admin was added to the team
        await expectMember(adminClient, team.id, outsideAdmin.id);
    },
);

/**
 * @objective Verify a policy row's edit button opens that policy in the team's Team Settings, where a change saves.
 */
test('a policy row opens that policy in Team Settings, where it saves', {tag: '@system_console'}, async ({pw}) => {
    const {adminClient, team, outsideAdmin} = await setupTeamWithPolicies(pw);

    const {systemConsolePage} = await pw.testBrowser.login(outsideAdmin);
    const {page} = systemConsolePage;
    await page.goto(`/admin_console/user_management/teams/${team.id}`);

    // # Click the edit button of the Channel posting row
    await page.locator('#team_permission_policies').getByRole('button', {name: 'Edit Channel posting'}).click();

    // * Verify Team Settings opens with that policy in the editor
    await expect(page).toHaveURL(new RegExp(`/${team.name}/`));
    const dialog = page.getByRole('dialog', {name: 'Team Settings'});
    const nameInput = dialog.getByLabel('Access policy name:');
    await expect(nameInput).toHaveValue('Channel posting');

    // # Rename the policy and save
    await nameInput.fill('Member posting');
    await dialog.getByTestId('saveSetting').click();

    // * Verify the editor closes to the list and the stored rule is renamed, with the membership rule kept
    await expect(dialog.getByText('Member posting')).toBeVisible();
    const stored = await getTeamPolicy(adminClient, team.id);
    expect(stored.policy.rules.map((r: {name?: string}) => r.name).filter(Boolean)).toEqual([
        'Admin posting',
        'Member posting',
    ]);
    expect(stored.policy.rules.some((r: {actions: string[]}) => r.actions.includes('membership'))).toBe(true);
});

/**
 * @objective Verify a private team's permission policies are shown only to a system admin who meets its membership policy, and that one who does gets into the team.
 */
test(
    "shows a private team's permission policies only to a system admin who meets its membership policy",
    {tag: '@system_console'},
    async ({pw}) => {
        const {adminClient, field, team, outsideAdmin, member} = await setupTeamWithPolicies(pw, {
            membership: '== "Secret"',
            private: true,
        });

        // # Open the team's System Console page as a system admin without the attribute the team requires
        const {systemConsolePage} = await pw.testBrowser.login(outsideAdmin);
        const {page} = systemConsolePage;
        const checked = page.waitForResponse((r: any) =>
            r.url().includes('/access_control_policies/cel/validate_requester'),
        );
        await page.goto(`/admin_console/user_management/teams/${team.id}`);

        // * Verify the admin is checked against the membership policy, and the page shows no Permission Policies section
        expect((await (await checked).json()).requester_matches).toBe(false);
        await expect(page.locator('#team_level_access_rules')).toBeVisible();
        await expect(page.locator('#team_permission_policies')).toHaveCount(0);

        // # Give the admin the attribute the team requires
        await adminClient.updateUserCustomProfileAttributesValues(outsideAdmin.id, {[field.id]: 'Secret'});

        // # Have the server evaluate a policy, which refreshes the attribute view the requester check reads
        await expectPostRejected(pw, member, team.id);

        // * Verify the section shows after a reload
        await expect(async () => {
            await page.reload();
            await expectSectionLists(page);
        }).toPass({timeout: 30_000});

        // # Click Open Team Settings
        await page.locator('#team_permission_policies').getByRole('button', {name: 'Open Team Settings'}).click();

        // * Verify the admin gets into the team, on the Permission Policies tab of Team Settings
        await expect(page).toHaveURL(new RegExp(`/${team.name}/`));
        const dialog = page.getByRole('dialog', {name: 'Team Settings'});
        await expect(dialog.getByRole('tab', {name: 'permission policies'})).toHaveAttribute('aria-selected', 'true');
        await expectMember(adminClient, team.id, outsideAdmin.id);
    },
);

/**
 * @objective Verify clearing the membership rule on the System Console team page keeps the team permission policies and their enforcement.
 */
test('clearing the membership rule keeps the team permission policies', {tag: '@system_console'}, async ({pw}) => {
    const {adminUser, adminClient, team, member} = await setupTeamWithPolicies(pw);

    const {systemConsolePage} = await pw.testBrowser.login(adminUser);
    const {page} = systemConsolePage;
    await page.goto(`/admin_console/user_management/teams/${team.id}`);
    await expectSectionLists(page);

    // # Remove the only membership rule row and save
    await page.getByRole('button', {name: 'Remove row'}).click();
    await page.getByTestId('saveSetting').click();
    await page.waitForURL(/\/admin_console\/user_management\/teams$/);

    // * Verify the team is no longer membership-governed but keeps both permission rules
    const stored = await getTeamPolicy(adminClient, team.id);
    expect(stored.enforced).toBe(false);
    expect(stored.policy.rules.map((r: {name?: string}) => r.name).filter(Boolean)).toEqual([
        'Admin posting',
        'Channel posting',
    ]);

    // * Verify the section lists both policies after reload
    await page.goto(`/admin_console/user_management/teams/${team.id}`);
    await expectSectionLists(page);

    // * Verify the policies are still enforced
    await expectPostRejected(pw, member, team.id);
});

/**
 * @objective Verify assigning a parent membership policy on the System Console team page keeps the team permission policies and their enforcement.
 */
test(
    'assigning a parent membership policy keeps the team permission policies',
    {tag: '@system_console'},
    async ({pw}) => {
        const {adminUser, adminClient, field, team, member} = await setupTeamWithPolicies(pw);

        // # Create a parent membership policy the member passes
        const parent = await (adminClient as any).doFetch(`${adminClient.getBaseRoute()}/access_control_policies`, {
            method: 'put',
            body: JSON.stringify({
                name: `Parent ${pw.random.id()}`,
                type: 'parent',
                version: 'v0.3',
                revision: 0,
                imports: [],
                rules: [{actions: ['membership'], expression: `user.attributes.${field.name} != ""`}],
            }),
        });

        const {systemConsolePage} = await pw.testBrowser.login(adminUser);
        const {page} = systemConsolePage;
        await page.goto(`/admin_console/user_management/teams/${team.id}`);
        await expectSectionLists(page);

        // # Link the parent policy and save
        await page.getByRole('button', {name: 'Link to a policy'}).click();
        await page.getByText(parent.name).click();
        await page.getByTestId('saveSetting').click();
        await expect(page.getByText('Apply membership policy')).toBeVisible();
        await page.locator('#confirmModalButton').click();

        // * Verify the save succeeds without an error
        await page.waitForURL(/\/admin_console\/user_management\/teams$/);

        // * Verify the team imports the parent and keeps both permission rules
        const stored = await getTeamPolicy(adminClient, team.id);
        expect(stored.policy.imports).toEqual([parent.id]);
        expect(stored.policy.rules.map((r: {name?: string}) => r.name).filter(Boolean)).toEqual([
            'Admin posting',
            'Channel posting',
        ]);

        // * Verify the section lists both policies after reload and the parent is shown
        await page.goto(`/admin_console/user_management/teams/${team.id}`);
        await expect(page.locator('#team_access_control_with_policy').getByText(parent.name)).toBeVisible();
        await expectSectionLists(page);

        // * Verify the policies are still enforced
        await expectPostRejected(pw, member, team.id);
    },
);
