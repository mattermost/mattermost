// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import type {Locator} from '@playwright/test';
import {expect} from '@playwright/test';

/**
 * The "Access History" modal opened from Profile > Security.
 */
export default class AccessHistoryModal {
    readonly container: Locator;

    readonly table;
    readonly columnHeaders;
    readonly rows;

    constructor(container: Locator) {
        this.container = container;

        this.table = container.getByRole('table');
        this.columnHeaders = this.table.getByRole('columnheader');
        this.rows = container.getByTestId('auditTableBody').getByRole('row');
    }

    async toBeVisible() {
        await expect(this.container).toBeVisible();
    }
}
