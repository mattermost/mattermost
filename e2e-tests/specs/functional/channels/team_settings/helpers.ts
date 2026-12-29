// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import type {Locator, Page} from '@playwright/test';
import {expect} from '@playwright/test';
import type {Client4} from '@mattermost/client';
import type {UserProfile} from '@mattermost/types/users';
import type {UserPropertyField} from '@mattermost/types/properties_user';

import type {ChannelsPage, PlaywrightClient4} from '@mattermost/playwright-lib';
import {
    createLdapGroup,
    createLdapUser,
    linkLdapGroupToChannel,
    newTestPassword,
    setFeatureFlags,
} from '@mattermost/playwright-lib';

import {runLdapSyncAndWait} from '../../saml/ldap_sync_wait';

export async function enableABACConfig(client: Client4) {
    await client.patchConfig({
        AccessControlSettings: {
            EnableAttributeBasedAccessControl: true,
            EnableUserManagedAttributes: true,
        },
    });
}

/**
 * Enable `ServiceSettings.EnableAPIUserDeletion` so test cleanup can permanently
 * delete the throwaway users it created. Without this, test cleanup spams the
 * console with "Permanent user deletion feature is not enabled" errors and leaks
 * disabled-but-not-deleted test users on the server.
 */
export async function enableAPIUserDeletion(client: Client4) {
    await client.patchConfig({
        ServiceSettings: {
            EnableAPIUserDeletion: true,
        },
    });
}

export async function ensureDepartmentAttribute(client: Client4) {
    let fields: UserPropertyField[] = [];
    try {
        fields = await client.getCustomProfileAttributeFields();
    } catch {
        // May not exist yet
    }
    if (!fields.find((f) => f.name === 'Department')) {
        try {
            await client.createCustomProfileAttributeField({
                name: 'Department',
                type: 'text',
                attrs: {visibility: 'when_set'},
            } as any);
        } catch {
            // Another parallel worker may have created the field between our GET and POST.
            // Re-fetch to confirm it now exists before propagating any error.
            const recheck = await client.getCustomProfileAttributeFields();
            if (!recheck.find((f) => f.name === 'Department')) {
                throw new Error('Failed to create Department custom profile attribute field');
            }
        }
    }
}

export async function createParentPolicy(client: Client4, name: string) {
    return client.updateOrCreateAccessControlPolicy({
        id: '',
        name,
        type: 'parent',
        version: 'v0.2',
        revision: 0,
        rules: [{expression: 'true', actions: ['*']}],
    } as any);
}

// Parent policy with a real membership expression, assignable to a team (v0.3).
export async function createParentMembershipPolicy(client: Client4, name: string, expression: string) {
    return client.updateOrCreateAccessControlPolicy({
        id: '',
        name,
        type: 'parent',
        version: 'v0.3',
        revision: 0,
        rules: [{expression, actions: ['membership']}],
    } as any);
}

export async function searchPolicies(client: Client4, teamId: string): Promise<any[]> {
    const result = await client.searchAccessControlPolicies('', 'parent', '', 100, teamId);
    return result.policies || [];
}

export async function setUserAttribute(adminClient: Client4, userId: string, fieldName: string, value: string) {
    // Get all fields to find the field ID
    const fields = await adminClient.getCustomProfileAttributeFields();
    const field = fields.find((f) => f.name === fieldName);
    if (!field) {
        throw new Error(`Field "${fieldName}" not found`);
    }
    await adminClient.updateUserCustomProfileAttributesValues(userId, {[field.id]: value});
}

/**
 * Wait until all `expectedUserIds` show up as matching `expression` via the
 * access-control CEL test endpoint.
 *
 * Why this exists: ABAC queries (validateExpressionAgainstRequester,
 * calculateMembershipChanges) read from a Postgres materialized view
 * (`UserAttributeView`). The enterprise access-control service refreshes that view
 * at most once every 30 seconds — so freshly-written CPA values are not visible
 * until the next refresh tick. A test that writes a brand-new CPA value and
 * then immediately clicks "Save" on a rule referencing that value will hit
 * `requester_matches: false` and surface the self-exclusion modal instead of
 * the membership-changes confirmation modal.
 *
 * Polling forces wall-clock time to advance; the next CEL query after the 30s
 * gate elapses will refresh the view and pick up the new attribute values.
 * Default timeout 45s = 30s gate + 15s headroom.
 */
export async function waitForAttributeViewToInclude(
    adminClient: Client4,
    expression: string,
    expectedUserIds: string[],
    timeoutMs = 45_000,
    pollIntervalMs = 1_000,
): Promise<void> {
    const deadline = Date.now() + timeoutMs;
    let lastSeen = new Set<string>();
    while (Date.now() < deadline) {
        const response = await adminClient.testAccessControlExpression(expression, '', '', 1000);
        lastSeen = new Set<string>((response?.users || []).map((u: any) => u.id));
        if (expectedUserIds.every((id) => lastSeen.has(id))) {
            return;
        }
        await new Promise((resolve) => setTimeout(resolve, pollIntervalMs));
    }
    const missing = expectedUserIds.filter((id) => !lastSeen.has(id));
    throw new Error(
        `UserAttributeView did not include users [${missing.join(', ')}] for expression "${expression}" within ${timeoutMs}ms`,
    );
}

export async function waitForAttributeViewToExclude(
    adminClient: Client4,
    expression: string,
    excludedUserIds: string[],
    timeoutMs = 45_000,
    pollIntervalMs = 1_000,
): Promise<void> {
    const deadline = Date.now() + timeoutMs;
    let lastSeen = new Set<string>();
    while (Date.now() < deadline) {
        const response = await adminClient.testAccessControlExpression(expression, '', '', 1000);
        lastSeen = new Set<string>((response?.users || []).map((u: any) => u.id));
        if (excludedUserIds.every((id) => !lastSeen.has(id))) {
            return;
        }
        await new Promise((resolve) => setTimeout(resolve, pollIntervalMs));
    }
    const stillPresent = excludedUserIds.filter((id) => lastSeen.has(id));
    throw new Error(
        `UserAttributeView still includes users [${stillPresent.join(', ')}] for expression "${expression}" after ${timeoutMs}ms`,
    );
}

export async function createPrivateChannel(client: Client4, teamId: string) {
    const id = Date.now().toString(36) + Math.random().toString(36).substring(2, 7);
    return client.createChannel({team_id: teamId, name: `abac-${id}`, display_name: `ABAC-${id}`, type: 'P'} as any);
}

/**
 * Group-constrains the channel while keeping `member` in it. The server refuses the constraint on a
 * channel with no linked groups, and enabling it removes members outside them. So `member` is moved
 * to LDAP auth, with the same username and password, put in the linked LDAP group, and synced first.
 * Requires `pw.ensureOpenldap()`.
 */
export async function makeChannelGroupConstrained(
    adminClient: PlaywrightClient4,
    channelId: string,
    member: UserProfile & {password: string},
) {
    await createLdapUser({
        username: member.username,
        password: member.password,
        email: member.email,
        firstname: member.first_name || member.username,
        lastname: member.last_name || member.username,
    });
    await adminClient.updateUserAuth(member.id, {auth_service: 'ldap', auth_data: member.username});

    const groupName = await createLdapGroup([member.username]);
    await linkLdapGroupToChannel(groupName, channelId);
    await runLdapSyncAndWait(adminClient);

    await adminClient.patchChannel(channelId, {group_constrained: true} as any);
}

export async function createGroupConstrainedPrivateChannel(client: Client4, teamId: string) {
    const id = Date.now().toString(36) + Math.random().toString(36).substring(2, 7);
    return client.createChannel({
        team_id: teamId,
        name: `gc-${id}`,
        display_name: `GC-${id}`,
        type: 'P',
        group_constrained: true,
    } as any);
}

export async function createTeamAdmin(adminClient: Client4, teamId: string) {
    const id = Date.now().toString(36) + Math.random().toString(36).substring(2, 7);
    const password = newTestPassword();
    const user = await adminClient.createUser(
        {
            email: `teamadmin-${id}@sample.mattermost.com`,
            username: `teamadmin${id}`,
            password,
        } as any,
        '',
        '',
    );
    user.password = password;

    await adminClient.savePreferences(user.id, [
        {user_id: user.id, category: 'tutorial_step', name: user.id, value: '999'},
        {user_id: user.id, category: 'onboarding', name: 'complete', value: 'true'},
        // Suppress the onboarding task-list overlay — without these two prefs the
        // overlay appears on first login and blocks hover/click interactions.
        {user_id: user.id, category: 'onboarding_task_list', name: 'onboarding_task_list_show', value: 'false'},
        {user_id: user.id, category: 'onboarding_task_list', name: 'onboarding_task_list_open', value: 'false'},
    ]);
    await adminClient.addToTeam(teamId, user.id);
    await adminClient.updateTeamMemberSchemeRoles(teamId, user.id, true, true);

    return user;
}

/**
 * Adds an attribute rule row in the policy editor and fills in a value.
 * Handles the auto-opening attribute selector menu.
 */
export async function addAttributeRule(container: Locator, page: Page, value: string, attributeName = 'Department') {
    const addAttrBtn = container.getByRole('button', {name: /Add attribute/});
    await expect(addAttrBtn).toBeEnabled({timeout: 10000});
    await addAttrBtn.click();

    // The attribute selector menu auto-opens — select by name, not by position.
    // Clicking the first item is unreliable when multiple attributes exist (e.g. Location
    // sorts before Department and gets picked instead, causing self-inclusion to fail).
    const attributeMenu = page.locator('[id^="attribute-selector-menu"]');
    await attributeMenu.waitFor({state: 'visible', timeout: 5000});

    // Fill value in the simple input (text-type attribute renders direct input). The menu can re-render while the
    // attributes load and swallow the click, so pick the item again while the menu is still open.
    const valueInput = container.locator('.values-editor__simple-input').first();
    await expect(async () => {
        if (await attributeMenu.isVisible()) {
            await attributeMenu.locator('li').filter({hasText: attributeName}).first().click();
        }
        await expect(valueInput).toBeVisible({timeout: 3000});
    }).toPass({timeout: 15000});
    await valueInput.fill(value);

    // Blur the input so React commits the onChange before the caller proceeds
    await valueInput.press('Tab');
}

export async function enableTeamMembershipABACConfig(client: Client4) {
    await setFeatureFlags(client, {TeamMembershipAccessControl: true});
    await client.patchConfig({
        AccessControlSettings: {
            EnableAttributeBasedAccessControl: true,
            EnableUserManagedAttributes: true,
        },
    } as any);
}

export async function createTeamMembershipPolicy(client: Client4, teamId: string, expression: string, autoAdd = false) {
    return client.updateOrCreateAccessControlPolicy({
        id: teamId,
        name: `team-policy-${teamId}`,
        type: 'team',
        revision: 0,

        // Auto-add lives on the membership rule as a mode; the policy-level
        // `active` field no longer drives the sync job's add pass.
        rules: [{expression, actions: ['membership'], metadata: {auto_add: autoAdd ? 'always' : ''}}],
        imports: [],
    } as any);
}

/**
 * Reads the auto-add mode off the team child policy's membership rule, which is
 * where the setting lives. Returns undefined when auto-add is off, since the key
 * is absent rather than empty once stored.
 */
export async function getTeamAutoAddMode(client: Client4, teamId: string): Promise<string | undefined> {
    const response: any = await client.getTeamAccessControlPolicy(teamId);
    const membershipRule = response?.policy?.rules?.find(
        (rule: any) => rule.actions?.includes('membership') && !rule.name,
    );
    return membershipRule?.metadata?.auto_add;
}

export async function createPublicTeam(client: Client4, suffix: string) {
    return client.createTeam({
        name: `pub-team-${suffix}`,
        display_name: `Pub Team ${suffix}`,
        type: 'O',
        allow_open_invite: true,
    } as any);
}

export async function createPrivateTeam(client: Client4, suffix: string) {
    return client.createTeam({
        name: `priv-team-${suffix}`,
        display_name: `Priv Team ${suffix}`,
        type: 'I',
        allow_open_invite: false,
    } as any);
}

/**
 * Adds a channel to the policy via the channel selector modal.
 */
export async function addChannelToPolicy(container: Locator, page: Page, channelDisplayName: string) {
    await container.getByRole('button', {name: /Add channels/}).click();
    const channelModal = page.locator('.channel-selector-modal');
    await channelModal.waitFor();
    await expect(channelModal.locator('.more-modal__row').first()).toBeVisible({timeout: 10000});
    await channelModal.locator('.more-modal__row').filter({hasText: channelDisplayName}).click();
    await channelModal.getByRole('button', {name: 'Add'}).click();

    // Wait for the modal to fully close before returning — callers must not proceed
    // until the channel is committed to form state, otherwise a save click races
    // against the React state update and the confirmation modal never appears.
    await channelModal.waitFor({state: 'hidden', timeout: 20000});
}

export async function openTeamMembershipTab(channelsPage: ChannelsPage) {
    const teamSettings = await channelsPage.openTeamSettings();
    await teamSettings.container.getByTestId('team_membership-tab-button').click();
    const tab = teamSettings.container.locator('.TeamMembershipTab');
    await expect(tab).toBeVisible({timeout: 10000});
    return {teamSettings, tab};
}
