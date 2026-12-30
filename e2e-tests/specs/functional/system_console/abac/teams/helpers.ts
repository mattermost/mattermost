// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import {ClientError} from '@mattermost/client';
import type {Client4} from '@mattermost/client';
import type {Locator, Page} from '@playwright/test';

import {expect, PolicyDataGrid, setFeatureFlags, TeamMembershipPolicy} from '@mattermost/playwright-lib';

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
    await new TeamMembershipPolicy(page).openTeamConfig(teamDisplayName);
}

/**
 * Search a policy DataGrid (modal or full page) and return the matching row.
 */
export async function findPolicyRow(scope: Page | Locator, policyName: string): Promise<Locator> {
    return new PolicyDataGrid(scope).findRow(policyName);
}

export async function setToggle(page: Page, on: boolean): Promise<void> {
    await new TeamMembershipPolicy(page).setEnforceToggle(on);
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
    await new TeamMembershipPolicy(page).switchRulesMode();
}

export async function typeTeamRulesCel(page: Page, expression: string): Promise<void> {
    await new TeamMembershipPolicy(page).typeRulesCel(expression);
}

export async function waitForTeamRulesValidation(page: Page, state: 'validated' | 'error'): Promise<void> {
    await new TeamMembershipPolicy(page).expectRulesValidation(state);
}
