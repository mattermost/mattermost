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

    /**
     * Starts a job with `start` (a click on the page's run button) and waits until that job succeeded, then returns
     * its row. The job is found by the id in the response to the request that created it. Comparing table rows is not
     * enough: a refresh of the table changes the text of the newest row at once, and an older job already reads
     * "Success", so the wait would end before the new job even started.
     */
    async runAndWaitForSuccess(start: () => Promise<void>, timeout: number) {
        const page = this.container.page();
        const previousRow = await this.newestRowText();
        const created = page.waitForResponse(
            (response) => response.request().method() === 'POST' && new URL(response.url()).pathname === '/api/v4/jobs',
        );
        await start();
        const response = await created;
        const {id} = await response.json();

        // The browser's own request is used: the page has no client, and the session is the one that started the job
        const jobUrl = `${new URL(response.url()).origin}/api/v4/jobs/${id}`;
        await expect
            .poll(async () => (await (await page.request.get(jobUrl)).json()).status, {timeout, intervals: [1000]})
            .toBe('success');

        await this.expectNewestSucceeded(previousRow, 30000);
        return this.firstRow;
    }
}
