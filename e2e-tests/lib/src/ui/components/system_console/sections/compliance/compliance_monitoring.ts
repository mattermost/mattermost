// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import type {Locator} from '@playwright/test';

/**
 * System Console -> Compliance -> Compliance Monitoring
 */
export default class ComplianceMonitoring {
    readonly container: Locator;

    readonly enableTrue: Locator;
    readonly descriptionInput: Locator;
    readonly toDateInput: Locator;
    readonly fromDateInput: Locator;
    readonly runReportButton: Locator;
    readonly reloadReportsButton: Locator;

    constructor(container: Locator) {
        this.container = container;

        this.enableTrue = container.getByTestId('ComplianceSettings.Enabletrue');
        this.descriptionInput = container.locator('#desc');
        this.toDateInput = container.locator('#to');
        this.fromDateInput = container.locator('#from');
        this.runReportButton = container.getByRole('button', {name: 'Run Compliance Report'});
        this.reloadReportsButton = container.getByRole('button', {name: 'Reload Completed Compliance Reports'});
    }

    async goto() {
        await this.container.page().goto('/admin_console/compliance/monitoring');
    }

    /** The row of a report in the completed reports table, found by the report name. */
    reportRow(reportName: string): Locator {
        return this.container.locator('.compliance-panel__table tbody tr', {hasText: reportName});
    }

    /** Fills in the report job, runs it and reloads the list of completed reports. */
    async runReport(name: string, fromDate: string, toDate: string) {
        await this.descriptionInput.fill(name);
        await this.toDateInput.fill(toDate);
        await this.fromDateInput.fill(fromDate);
        await this.runReportButton.click();
        await this.reloadReportsButton.click();
    }
}
