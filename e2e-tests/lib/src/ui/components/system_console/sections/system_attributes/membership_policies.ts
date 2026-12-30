// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import type {Locator} from '@playwright/test';
import {expect} from '@playwright/test';

import PolicyDataGrid from './policy_data_grid';

export const MEMBERSHIP_POLICIES_PATH = '/admin_console/system_attributes/membership_policies';

/**
 * System Console -> System Attributes -> Membership Policies (policy list)
 *
 * The list is paginated (10 per page) and ordered by policy id, so a newly created
 * policy can land on any page. Search by name to bring a given policy into view.
 */
export default class MembershipPolicies {
    readonly container: Locator;
    readonly searchInput: Locator;

    constructor(container: Locator) {
        this.container = container.getByRole('region', {name: 'Membership Policies', exact: true});
        this.searchInput = this.container.getByRole('textbox', {name: 'Search'});
    }

    async toBeVisible() {
        await expect(this.container).toBeVisible();
    }

    /** Open the policy list, unless the page is already on it. */
    async gotoList() {
        const page = this.container.page();
        if (!page.url().includes('/membership_policies')) {
            await page.goto(MEMBERSHIP_POLICIES_PATH);
            await page.waitForLoadState('networkidle');
        }
    }

    /** Open the policy list (always navigates). */
    async goto() {
        const page = this.container.page();
        await page.goto(MEMBERSHIP_POLICIES_PATH);
        await page.waitForLoadState('networkidle');
    }

    /** Search the policy grid by name and return the matching row. */
    async findPolicyRow(name: string): Promise<Locator> {
        return new PolicyDataGrid(this.container.page()).findRow(name);
    }

    /** The "Policy Name" cell of a list or detail row that carries this policy name. */
    policyNameCell(name: string): Locator {
        return this.container.page().locator('.policy-name').filter({hasText: name});
    }

    policyName(name: string): Locator {
        return this.container.getByText(name, {exact: true});
    }

    async searchPolicy(name: string): Promise<Locator> {
        const page = this.container.page();
        await Promise.all([
            page.waitForResponse(
                (resp) =>
                    resp.url().endsWith('/api/v4/access_control_policies/search') && resp.request().method() === 'POST',
            ),
            this.searchInput.fill(name),
        ]);

        const policy = this.policyName(name);
        await expect(policy).toBeVisible();
        return policy;
    }
}
