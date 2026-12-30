// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import type {Locator} from '@playwright/test';
import {expect} from '@playwright/test';

/**
 * The jobs table that the Data Retention and Compliance Export pages share. Rows are listed newest first.
 */
export default class JobTable {
    readonly container: Locator;

    readonly rows: Locator;
    readonly headerCells: Locator;

    constructor(container: Locator) {
        this.container = container;

        this.rows = container.locator('.job-table__table tbody tr');
        this.headerCells = container.locator('.job-table__table thead tr').first().locator('th');
    }

    /** The newest job. */
    get firstRow(): Locator {
        return this.rows.first();
    }

    /** The cells of a job row. */
    cells(row: Locator): Locator {
        return row.locator('td');
    }

    /** The status cell (first column) of a job row. */
    statusCell(row: Locator): Locator {
        return this.cells(row).first();
    }

    /** The Download link of a job row. */
    downloadLink(row: Locator): Locator {
        return row.getByRole('link', {name: 'Download'});
    }

    /** The Download text of a job row. */
    downloadText(row: Locator): Locator {
        return row.getByText('Download');
    }

    /** The text of the newest job row, or an empty string when there are no jobs yet. */
    async newestRowText(): Promise<string> {
        return (await this.rows.count()) > 0 ? this.rows.first().innerText() : '';
    }

    /** Waits for the newest job row to finish successfully; ignores a finished row left by an earlier run. */
    async expectNewestSucceeded(previousRowText: string, timeout: number) {
        const firstRow = this.firstRow;
        if (previousRowText) {
            await expect(firstRow).not.toHaveText(previousRowText, {timeout});
        }
        await expect(this.statusCell(firstRow)).toHaveText('Success', {timeout});
    }
}
