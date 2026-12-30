// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import type {Locator} from '@playwright/test';
import {expect} from '@playwright/test';

import JobTable from './job_table';

import {saveSettingButton} from '@/ui/components/system_console/base_components';

const FIVE_MINUTES = 5 * 60 * 1000;
const TWO_MINUTES = 2 * 60 * 1000;

export type ExportFormat = 'csv' | 'actiance';

/**
 * System Console -> Compliance -> Compliance Export
 */
export default class ComplianceExport {
    readonly container: Locator;

    readonly header: Locator;
    readonly jobTable: JobTable;
    readonly enableLabel: Locator;
    readonly exportTimeLabel: Locator;
    readonly exportFormatLabel: Locator;
    readonly enableFalse: Locator;
    readonly enableTrue: Locator;
    readonly exportFormatDropdown: Locator;
    readonly saveButton: Locator;
    readonly runJobButton: Locator;
    readonly cancelJobButton: Locator;

    constructor(container: Locator) {
        this.container = container;

        this.header = container.locator('.admin-console__header');
        this.jobTable = new JobTable(container);
        this.enableLabel = container.getByText('Enable Compliance Export:');
        this.exportTimeLabel = container.getByText('Compliance Export Time:');
        this.exportFormatLabel = container.getByText('Export Format:');
        this.enableFalse = container.getByTestId('enableComplianceExportfalse');
        this.enableTrue = container.getByTestId('enableComplianceExporttrue');
        this.exportFormatDropdown = container.getByTestId('exportFormatdropdown');
        this.saveButton = saveSettingButton(container);
        this.runJobButton = container.getByRole('button', {name: /run compliance export job now/i});
        this.cancelJobButton = container.getByTitle(/cancel/i);
    }

    async goto() {
        await this.container.page().goto('/admin_console/compliance/export');
        await expect(this.header).toContainText('Compliance Export', {timeout: TWO_MINUTES});
    }

    /** Enables compliance export in the given format and saves the settings. */
    async enable(format: ExportFormat = 'csv') {
        await expect(this.enableLabel).toBeVisible();
        await expect(this.exportTimeLabel).toBeVisible();
        await expect(this.exportFormatLabel).toBeVisible();

        // Toggle off and on again, so the dependent fields are (re)enabled
        await this.enableFalse.check();
        await this.enableTrue.check();
        await this.exportFormatDropdown.selectOption(format);

        await expect(this.saveButton).toBeEnabled();
        await this.saveButton.click();
        await expect(this.saveButton).toHaveText('Save');
    }

    /** Runs a compliance export job and waits until it finished successfully. Returns the newest job row. */
    async runExport() {
        const previousRow = await this.jobTable.newestRowText();
        await this.runJobButton.click();
        await this.jobTable.expectNewestSucceeded(previousRow, FIVE_MINUTES);
        return this.jobTable.firstRow;
    }

    /**
     * Runs the export until the newest job has a file to download. A job that started right after a post
     * was created can finish with no messages; exports are incremental, so the next job picks the post up.
     */
    async runExportUntilFileAvailable() {
        let firstRow = this.jobTable.firstRow;
        await expect(async () => {
            firstRow = await this.runExport();
            await expect(this.jobTable.downloadLink(firstRow)).toBeVisible({timeout: 2000});
        }).toPass({timeout: FIVE_MINUTES});
        return firstRow;
    }

    /** Opens the compliance page, optionally enables the export in the format, and runs it. */
    async gotoAndExport(format?: ExportFormat) {
        await this.goto();
        if (format) {
            await this.enable(format);
        }
        return this.runExport();
    }

    /** Cancels the running export job. */
    async cancelJob() {
        await this.cancelJobButton.first().click();
    }
}
