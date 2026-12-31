// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import type {Locator, Page} from '@playwright/test';
import {expect} from '@playwright/test';

/**
 * The searchable policy DataGrid, whether it is the full Membership Policies page (scope = page) or
 * the "Select a Membership Policy" modal (scope = the modal).
 */
export default class PolicyDataGrid {
    readonly rows: Locator;
    readonly searchInput: Locator;

    constructor(scope: Page | Locator) {
        this.rows = scope.locator('.DataGrid_row');
        this.searchInput = scope.locator('[data-testid="searchInput"]');
    }

    rowFor(policyName: string): Locator {
        return this.rows.filter({hasText: policyName}).first();
    }

    /**
     * Search the grid and return the matching row.
     *
     * The PolicyList fires an unfiltered fetch on mount; wait for that to land before typing so the
     * search isn't overwritten by the late-resolving initial load (which would otherwise show the first
     * page of unrelated policies).
     */
    async findRow(policyName: string): Promise<Locator> {
        await this.rows
            .first()
            .waitFor({state: 'visible', timeout: 15000})
            .catch(() => {
                // Empty list is fine - the search below will populate it.
            });
        await this.searchInput.fill(policyName);
        const row = this.rowFor(policyName);
        await expect(row).toBeVisible({timeout: 15000});
        return row;
    }
}
