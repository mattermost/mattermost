// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import type {Page} from '@playwright/test';
import type {Client4} from '@mattermost/client';

import {expect, PermissionPolicyForm} from '@mattermost/playwright-lib';
import type {PermissionPolicyPermission, PermissionPolicyRole} from '@mattermost/playwright-lib';

import {ensureUserAttributes} from './attribute_support';
import {getPolicyIdByName} from './policy_api_support';

/**
 * Create a permission policy using the CEL (Advanced) editor.
 * Navigates to the Permission Policies list page itself; the form lives in PermissionPolicyForm (lib).
 * Available permissions: 'Download Files' | 'Upload Files' | 'Channel Read Access' | 'Channel Write Access' | 'Manage Channel' | 'Create Burn-on-Read Message'
 * Available roles: 'system_guest' | 'system_user' | 'system_admin' | 'system_bot' (Bot accounts)
 */
export async function createPermissionPolicy(
    page: Page,
    options: {
        name: string;
        celExpression: string;
        permissions: PermissionPolicyPermission[];
        role?: PermissionPolicyRole;
        adminClient?: Client4;
    },
): Promise<void> {
    // Ensure user attributes exist - a parallel test may have deleted all CPA fields,
    // which disables the "Switch to Advanced Mode" button in the permission policy editor.
    const {adminClient} = options;
    if (adminClient) {
        await ensureUserAttributes(adminClient);
    }

    await new PermissionPolicyForm(page).createPolicy({
        name: options.name,
        celExpression: options.celExpression,
        permissions: options.permissions,
        role: options.role,
        ensureAttributes: adminClient ? () => ensureUserAttributes(adminClient) : undefined,
    });
}

/**
 * Navigate to Permission Policies and ensure the route is available.
 * Throws a clear error when the webapp bundle does not include this page.
 */
export async function navigateToPermissionPoliciesPage(page: Page): Promise<void> {
    await new PermissionPolicyForm(page).goto();
}

/**
 * Rewrite the CEL expression on every rule of an existing permission policy.
 *
 * API rather than the CEL editor: SavePolicy publishes permission_policy_updated whichever
 * surface issued the change, and driving the admin UI would test the editor instead.
 *
 * Revoke by narrowing the expression, never by removing an action. An action no rule grants is
 * implicitly allowed, so dropping one widens access instead of withdrawing it.
 */
export async function updatePermissionPolicyExpression(
    client: Client4,
    policyName: string,
    expression: string,
): Promise<void> {
    const policyId = await getPolicyIdByName(client, policyName);
    expect(policyId, `Could not find permission policy "${policyName}" to update`).toBeTruthy();

    const policy = await client.getAccessControlPolicy(policyId!);

    policy.rules = (policy.rules || []).map((rule: any) => ({...rule, expression}));

    await client.updateOrCreateAccessControlPolicy(policy);
}

/**
 * Delete a permission policy by name using the API.
 * Searches for the policy by name, then deletes it by ID.
 * Safe to call even if the policy does not exist (no-op).
 */
export async function deletePermissionPolicyByName(client: Client4, policyName: string): Promise<void> {
    try {
        const result = await client.searchPermissionPolicies(policyName, '', 100);

        // Response may be the array directly or wrapped in {policies: [...]}
        const policies: any[] = Array.isArray(result) ? result : result?.policies || [];
        const match = policies.find((p: any) => p.name === policyName && p.type === 'permission');

        if (match?.id) {
            await client.deleteAccessControlPolicy(match.id);
        }
    } catch {
        // Policy may not exist or deletion may have already occurred — safe to ignore
    }
}

/**
 * Delete ALL permission policies in the system.
 * Call this at the start of file-permission E2E tests to ensure no stale
 * policies from previous runs interfere with the "no-policy = implicit allow" assertions.
 * Safe to call when no policies exist.
 */
export async function cleanupAllPermissionPolicies(client: Client4): Promise<void> {
    let cursor = '';
    const limit = 100;

    while (true) {
        let policies: any[] = [];
        try {
            const result = await client.searchPermissionPolicies('', cursor, limit);
            policies = result?.policies || [];
        } catch {
            break;
        }

        if (policies.length === 0) {
            break;
        }

        await Promise.all(
            policies.map(async (policy: any) => {
                if (policy?.id) {
                    try {
                        await client.deleteAccessControlPolicy(policy.id);
                    } catch {
                        // ignore individual delete failures
                    }
                }
            }),
        );

        if (policies.length < limit) {
            break;
        }

        cursor = policies[policies.length - 1].id;
    }
}
