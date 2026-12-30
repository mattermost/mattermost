// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import type {Page} from '@playwright/test';

import {MembershipPolicyForm, PolicyRuleEditor} from '@mattermost/playwright-lib';

// The page and component abstractions live in the shared lib (MembershipPolicyForm, PolicyRuleEditor).
// These wrappers keep the existing helper signatures for the specs that import them from ./support.

/**
 * Fill a single-value condition in the table editor's value cell (inline input or value dropdown).
 */
export async function fillSingleConditionValue(page: Page, value: string): Promise<void> {
    await new PolicyRuleEditor(page).fillSingleConditionValue(value);
}

/**
 * Create basic policy using Table Editor (Simple mode).
 *
 * Returns the sync job ID triggered by the "Apply policy" confirmation, or null
 * when no channels are assigned (no sync is triggered). Pass the returned ID to
 * waitForLatestSyncJob so you get race-safe job polling instead of UI table scraping.
 */
export async function createBasicPolicy(
    page: Page,
    options: {
        name: string;
        attribute: string;
        operator: string;
        value: string;
        autoSync?: boolean;
        channels?: string[];
    },
): Promise<string | null> {
    return new MembershipPolicyForm(page).createBasicPolicy(options);
}

/**
 * Create policy with multiple attribute rules (Table Editor mode)
 */
export async function createMultiAttributePolicy(
    page: Page,
    options: {
        name: string;
        rules: Array<{attribute: string; operator: string; value: string}>;
        autoSync?: boolean;
        channels?: string[];
    },
): Promise<string | null> {
    return new MembershipPolicyForm(page).createMultiAttributePolicy(options);
}

/**
 * Create advanced policy using CEL Editor (Advanced mode).
 * Returns the sync job ID triggered by "Apply policy", or null when no channels
 * are assigned. Pass to waitForLatestSyncJob for race-safe job polling.
 */
export async function createAdvancedPolicy(
    page: Page,
    options: {
        name: string;
        celExpression: string;
        autoSync?: boolean;
        channels?: string[];
    },
): Promise<string | null> {
    return new MembershipPolicyForm(page).createAdvancedPolicy(options);
}
