// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import type {Locator, Page} from '@playwright/test';
import type {Client4} from '@mattermost/client';
import type {Team} from '@mattermost/types/teams';
import type {UserProfile} from '@mattermost/types/users';
import type {UserPropertyField} from '@mattermost/types/properties_user';

import type {ChannelsPage, PlaywrightExtended} from '@mattermost/playwright-lib';
import {expect} from '@mattermost/playwright-lib';

import {createUserAttributeField, createUserForABAC, fillSingleConditionValue} from '../../system_console/abac/support';

// Every file passes the same combination: only TeamPermissionPolicies is off by default.
export const TEAM_PERMISSION_POLICY_FLAGS = {
    PermissionPolicies: true,
    TeamPermissionPolicies: true,
    ChannelPermissionActions: true,
    PolicySimulation: true,
};

export const CLEARANCE_FIELD = 'TeamPolicyClearance';

export const secretOnly = `user.attributes.${CLEARANCE_FIELD} == "Secret"`;

export type TeamPermissionRule = {
    name: string;
    role: 'team_user' | 'team_admin' | 'team_guest' | 'system_bot';
    expression: string;
    actions: string[];
};

export type TestUser = UserProfile & {password: string};

/**
 * Reuses one attribute field across tests and specs: the server caps the number of user
 * attribute fields, and tests don't delete the ones they create.
 */
export async function ensureClearanceField(adminClient: Client4): Promise<UserPropertyField> {
    const fields: UserPropertyField[] = await adminClient.getCustomProfileAttributeFields();
    return fields.find((f) => f.name === CLEARANCE_FIELD) ?? createUserAttributeField(adminClient, CLEARANCE_FIELD);
}

/** Creates a user holding `clearance` and adds them to `teamId` when given. */
export async function createClearanceUser(
    adminClient: Client4,
    field: UserPropertyField,
    clearance: string,
    teamId?: string,
): Promise<TestUser> {
    const user = await createUserForABAC(adminClient, {[field.id]: field}, [
        {name: field.name, value: clearance, type: 'text'},
    ]);
    if (teamId) {
        await adminClient.addToTeam(teamId, user.id);
    }
    return user as TestUser;
}

export async function setClearance(adminClient: Client4, field: UserPropertyField, userId: string, value: string) {
    await adminClient.updateUserCustomProfileAttributesValues(userId, {[field.id]: value});
}

/** Promotes an existing team member to team admin. */
export async function makeTeamAdmin(adminClient: Client4, teamId: string, userId: string) {
    await adminClient.updateTeamMemberSchemeRoles(teamId, userId, true, true);
}

export async function getTeamPolicy(client: Client4, teamId: string): Promise<{policy: any; enforced?: boolean}> {
    return (client as any).doFetch(`${client.getBaseRoute()}/teams/${teamId}/access_control/policy`, {method: 'get'});
}

export function permissionRuleNames(policy: any): string[] {
    return (policy?.rules ?? []).map((r: {name?: string}) => r.name).filter(Boolean);
}

/** The stored permission rules, reduced to the fields a test compares. */
export function permissionRules(policy: any): TeamPermissionRule[] {
    return (policy?.rules ?? [])
        .filter((r: {name?: string}) => r.name)
        .map(({name, role, expression, actions}: TeamPermissionRule) => ({name, role, expression, actions}));
}

export function membershipRule(policy: any): {expression: string; actions: string[]} | undefined {
    return (policy?.rules ?? []).find((r: {actions?: string[]}) => r.actions?.includes('membership'));
}

export function hasMembershipRule(policy: any): boolean {
    return (policy?.rules ?? []).some((r: {actions?: string[]}) => r.actions?.includes('membership'));
}

/**
 * Replaces the team's permission rules, keeping its membership rule and imports, the way the
 * Permission Policies tab rebuilds the team row.
 */
export async function saveTeamPermissionRules(client: Client4, team: Team, rules: TeamPermissionRule[]) {
    const stored = (await getTeamPolicy(client, team.id))?.policy;
    const kept = (stored?.rules ?? []).filter((r: {name?: string}) => !r.name);
    return (client as any).doFetch(`${client.getBaseRoute()}/access_control_policies`, {
        method: 'put',
        body: JSON.stringify({
            id: team.id,
            name: team.display_name,
            type: 'team',
            version: 'v0.4',
            revision: 0,
            imports: stored?.imports ?? [],
            rules: [...kept, ...rules],
        }),
    });
}

export async function loginClient(pw: PlaywrightExtended, user: TestUser): Promise<Client4> {
    const {client} = await pw.makeClient({username: user.username, password: user.password}, {useCache: false});
    return client;
}

/** Asserts a post through the API is refused by the channel write access policy. */
export async function expectPostDenied(client: Client4, channelId: string) {
    await expect(client.createPost({channel_id: channelId, message: 'blocked post'} as any)).rejects.toMatchObject({
        status_code: 403,
    });
}

export async function expectPostAllowed(client: Client4, channelId: string) {
    const post = await client.createPost({channel_id: channelId, message: `allowed post ${Date.now()}`} as any);
    expect(post.id).toBeTruthy();
}

const WRITE_DENIED_PLACEHOLDER = 'You do not have permission to post in this channel.';

export async function expectComposerDenied(channelsPage: ChannelsPage, timeout = 30_000) {
    const {postCreate} = channelsPage.centerView;
    await expect(postCreate.input).toHaveAttribute('placeholder', WRITE_DENIED_PLACEHOLDER, {timeout});
    await expect(postCreate.sendMessageButton).toHaveCount(0);
}

export async function expectComposerAllowed(channelsPage: ChannelsPage, timeout = 30_000) {
    const {postCreate} = channelsPage.centerView;
    await expect(postCreate.input).not.toHaveAttribute('placeholder', WRITE_DENIED_PLACEHOLDER, {timeout});
    await expect(postCreate.sendMessageButton).toBeVisible({timeout});
}

/** Opens Team Settings on the Permission Policies tab and waits for its list. */
export async function openPermissionPoliciesTab(channelsPage: ChannelsPage) {
    const teamSettings = await channelsPage.openTeamSettings();
    await teamSettings.container.getByTestId('permission_policies-tab-button').click();
    const tab = teamSettings.container.locator('#permissionPoliciesSettings');
    await expect(tab.getByRole('heading', {name: 'Permission Policies'})).toBeVisible({timeout: 10_000});
    return {teamSettings, tab};
}

/**
 * Fills the open permission rule editor: name, role, one attribute condition in the simple
 * editor, and the permissions. Leaves saving to the caller.
 */
export async function fillPermissionRule(
    tab: Locator,
    page: Page,
    rule: {name: string; role?: TeamPermissionRule['role']; value?: string; permissions: string[]},
) {
    await tab.getByPlaceholder('Add a unique policy name').fill(rule.name);
    if (rule.role && rule.role !== 'team_user') {
        await tab.locator('#pp-role-selector-btn').click();
        await page.locator(`#pp-role-option-${rule.role}`).click();
    }
    if (rule.value) {
        await tab.getByRole('button', {name: /Add attribute/}).click();
        const attributeMenu = page.locator('[id^="attribute-selector-menu"]');
        await attributeMenu.waitFor({state: 'visible', timeout: 5000});
        await attributeMenu.locator('li').filter({hasText: CLEARANCE_FIELD}).first().click();
        await fillSingleConditionValue(page, rule.value);
    }
    for (const permission of rule.permissions) {
        await tab.getByRole('button', {name: 'Add permission'}).click();
        await page.locator(`#pp-add-permission-${permission}`).click();
    }
}

export function ruleRow(tab: Locator, name: string) {
    return tab.locator('.DataGrid_row').filter({hasText: name});
}
