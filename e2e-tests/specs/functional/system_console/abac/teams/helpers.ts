// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import {ClientError} from '@mattermost/client';
import type {Client4} from '@mattermost/client';
import type {Locator, Page} from '@playwright/test';

import {expect, setFeatureFlags} from '@mattermost/playwright-lib';

/**
 * Enable team-membership ABAC end to end: the umbrella attribute-based access
 * control setting plus the `TeamMembershipAccessControl` feature flag that gates
 * the per-team System Console section. Both must be on for the team page to
 * render the membership-policy toggle — mirroring the server enforcement gate.
 */
export async function enableTeamMembershipPolicies(client: Client4): Promise<void> {
    await setFeatureFlags(client, {TeamMembershipAccessControl: true});
    await client.patchConfig({
        AccessControlSettings: {
            EnableAttributeBasedAccessControl: true,
            EnableUserManagedAttributes: true,
        },
    } as any);
}

/**
 * Create a parent membership policy that can be assigned to a TEAM.
 *
 * Team assignment runs `child.Inherit(parent)` with the child at v0.3, which
 * requires the parent to also be v0.3 — so (unlike the channel-side
 * createParentPolicy, which is v0.2) this helper stamps v0.3 and a membership
 * action. Returns the created policy (carries `id` and `name`).
 */
export async function createTeamMembershipParentPolicy(
    client: Client4,
    name: string,
    expression: string,
): Promise<{id: string; name: string}> {
    return client.updateOrCreateAccessControlPolicy({
        id: '',
        name,
        type: 'parent',
        version: 'v0.3',
        revision: 0,
        rules: [{expression, actions: ['membership']}],
    } as any);
}

/**
 * Trigger an access_control_team_sync job and poll that specific job until it
 * finishes. Polling by ID (not list position) avoids a race where older jobs
 * occupy jobs[0] and the newly created one is never checked.
 *
 * Both `success` and `warning` are terminal completions: the worker reports
 * `warning` (not `success`) whenever the mass-removal guardrail trips — i.e. a
 * sync that drops >50% of a team. The sync still ran to completion, so callers
 * that exercise removals must accept it. The final status is returned so a
 * caller can assert on it (e.g. expecting the warning state).
 */
export async function triggerSyncJobAndPoll(
    client: Client4,
    policyId = '',
    timeoutMs = 90_000,
    pollIntervalMs = 3_000,
): Promise<string> {
    // Scope the sync to the team's policy (team policies are keyed by team id),
    // mirroring the product trigger createAccessControlTeamSyncJob({policy_id}).
    // A scoped sync also chains a scoped channel sync, so the chained job is
    // created deterministically rather than skipped by the unscoped dedupe.
    const job = await client.createAccessControlTeamSyncJob(policyId ? {policy_id: policyId} : {});
    const jobId: string = job.id;

    let current: any;
    await expect
        .poll(
            async () => {
                current = await client.getJob(jobId);
                return current.status;
            },
            {
                message: 'access_control_team_sync job did not finish',
                timeout: timeoutMs,
                intervals: [pollIntervalMs],
            },
        )
        .toMatch(/^(success|warning|error)$/);

    if (current.status === 'error') {
        throw new Error(`access_control_team_sync job failed: ${JSON.stringify(current)}`);
    }
    return current.status;
}

/**
 * Navigate to a team's configuration page from the Teams list and wait for it to load.
 */
export async function openTeamConfig(page: Page, teamDisplayName: string): Promise<void> {
    await page.goto('/admin_console/user_management/teams');

    // Let the unfiltered first load land, so it can't overwrite the search results.
    const rows = page.locator('.DataGrid_row');
    await expect(rows.first()).toBeVisible({timeout: 15_000});

    await page.locator('input[placeholder*="Search" i]').first().fill(teamDisplayName);

    const row = rows.filter({hasText: teamDisplayName}).first();
    await expect(row).toBeVisible({timeout: 15_000});
    await row.getByText('Edit').click();

    await page.waitForURL(/\/admin_console\/user_management\/teams\/[a-z0-9]+$/, {timeout: 15_000});
    await expect(page.getByText('Team Management', {exact: true})).toBeVisible({timeout: 15_000});
}

/**
 * Search a policy DataGrid (modal or full page) and return the matching row.
 *
 * The PolicyList fires an unfiltered fetch on mount; we wait for that to land
 * before typing so our search isn't overwritten by the late-resolving initial
 * load (which would otherwise show the first page of unrelated policies).
 */
export async function findPolicyRow(scope: Page | Locator, policyName: string): Promise<Locator> {
    await scope
        .locator('.DataGrid_row')
        .first()
        .waitFor({state: 'visible', timeout: 15000})
        .catch(() => {
            // Empty list is fine — the search below will populate it.
        });
    await scope.locator('[data-testid="searchInput"]').fill(policyName);
    const row = scope.locator('.DataGrid_row').filter({hasText: policyName}).first();
    await expect(row).toBeVisible({timeout: 15000});
    return row;
}

export async function setToggle(page: Page, on: boolean): Promise<void> {
    const toggle = page.locator('[data-testid="policy-enforce-toggle-button"]');
    await toggle.waitFor({state: 'visible', timeout: 10000});
    if (on) {
        await toggle.check({force: true});
    } else {
        await toggle.uncheck({force: true});
    }
}

/**
 * Add a user to a team and return the HTTP status plus the server error message, so tests can assert on
 * both success (201) and rejection (e.g. 403) without the client's thrown error ending the test.
 * Pass a client logged in as the requesting user to test a self-join with that user's own session.
 */
export async function tryAddTeamMember(
    client: Client4,
    teamId: string,
    userId: string,
): Promise<{status: number; body: {id?: string; message?: string}}> {
    try {
        await client.addToTeam(teamId, userId);
        return {status: 201, body: {}};
    } catch (error) {
        if (error instanceof ClientError) {
            return {status: error.status_code ?? 0, body: {id: error.server_error_id, message: error.message}};
        }
        throw error;
    }
}

export async function switchTeamRulesMode(page: Page): Promise<void> {
    const toggle = page.getByTestId('team-rules-editor-mode-toggle');
    await expect(toggle).toBeEnabled({timeout: 60_000});
    await toggle.click();
}

export async function typeTeamRulesCel(page: Page, expression: string): Promise<void> {
    const panel = page.locator('#team_level_access_rules');
    await panel.locator('.monaco-editor').waitFor({state: 'visible', timeout: 10_000});
    await panel.locator('.monaco-editor .view-lines').click({force: true});
    await page.keyboard.press('ControlOrMeta+a');
    await page.keyboard.type(expression, {delay: 10});
}

export async function waitForTeamRulesValidation(page: Page, state: 'validated' | 'error'): Promise<void> {
    await expect(page.locator('#team_level_access_rules .cel-editor__status-bar')).toHaveAttribute(
        'data-validation-state',
        state,
        {timeout: 10_000},
    );
}
