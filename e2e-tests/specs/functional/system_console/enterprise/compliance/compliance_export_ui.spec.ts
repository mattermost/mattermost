// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import {expect, test} from '@mattermost/playwright-lib';

import {
    doInitialExport,
    downloadAndUnzipExportFile,
    enableComplianceExport,
    expectExportedMessagesCount,
    exportJobRows,
    goToComplianceAndExport,
    gotoCompliancePage,
    postImage,
    setupComplianceExport,
} from './compliance_helpers';

const tags = ['@system_console', '@enterprise', '@compliance_export'];

test.describe('Compliance Export - UI', () => {
    let restoreConfig: (() => Promise<void>) | undefined;

    test.afterEach(async () => {
        await restoreConfig?.();
        restoreConfig = undefined;
    });

    /**
     * @objective Verify a CSV compliance export with an attachment offers a downloadable zip file.
     */
    test('MM-T3435 - Download Compliance Export Files - CSV Format', {tag: tags}, async ({pw}) => {
        const setup = await setupComplianceExport(pw);
        restoreConfig = setup.restoreConfig;
        const {adminClient, townSquare, page} = setup;
        await doInitialExport(page, adminClient, townSquare.id);

        // # Post an attachment and export
        await postImage(adminClient, townSquare.id);
        const firstRow = await goToComplianceAndExport(page);

        // * The export can be downloaded as a zip file
        const exported = await downloadAndUnzipExportFile(page, firstRow);
        exported.cleanup();
    });

    /**
     * @objective Verify an export without new messages has no download link.
     */
    test('MM-T3438 - Download Compliance Export Files when 0 messages exported', {tag: tags}, async ({pw}) => {
        const setup = await setupComplianceExport(pw);
        restoreConfig = setup.restoreConfig;
        const {adminClient, townSquare, page} = setup;
        await doInitialExport(page, adminClient, townSquare.id);

        // # Post an attachment and export
        await postImage(adminClient, townSquare.id);
        const firstRow = await goToComplianceAndExport(page);

        // * The export can be downloaded as a zip file
        const exported = await downloadAndUnzipExportFile(page, firstRow);
        exported.cleanup();

        // # Export again without new posts
        const secondRow = await goToComplianceAndExport(page);

        // * The download link does not exist this time
        await expect(secondRow.getByText('Download')).toHaveCount(0);
    });

    /**
     * @objective Verify a compliance export run shows its entry in the job table.
     */
    test('MM-T1168 - Compliance Export - Run Now, entry appears in job table', {tag: tags}, async ({pw}) => {
        const setup = await setupComplianceExport(pw);
        restoreConfig = setup.restoreConfig;
        const {adminClient, townSquare, page} = setup;
        await doInitialExport(page, adminClient, townSquare.id);

        // # Post an attachment and export
        await postImage(adminClient, townSquare.id);
        const firstRow = await goToComplianceAndExport(page);

        // * The table header is correct
        const headers = page.locator('.job-table__table thead tr').first().locator('th');
        await expect(headers.nth(0)).toHaveText('Status');
        await expect(headers.nth(1)).toHaveText('Finish Time');
        await expect(headers.nth(2)).toHaveText('Run Time');
        await expect(headers.nth(3)).toHaveText('Files');
        await expect(headers.nth(4)).toHaveText('Details');

        // * The newest row describes the finished job
        const cells = firstRow.locator('td');
        await expect(cells.nth(0)).toHaveText('Success');
        await expect(cells.nth(2)).toContainText('seconds');
        await expect(cells.nth(3)).toHaveText('Download');
        await expect(cells.nth(4)).toHaveText('1 message exported.');
    });

    /**
     * @objective Verify an export with an attachment and nine text messages exports ten messages.
     */
    test('MM-T1169 - Compliance Export - CSV and Global Relay', {tag: tags}, async ({pw}) => {
        const setup = await setupComplianceExport(pw);
        restoreConfig = setup.restoreConfig;
        const {adminClient, townSquare, page} = setup;
        await doInitialExport(page, adminClient, townSquare.id);

        // # Post an attachment and nine text messages
        await postImage(adminClient, townSquare.id);
        for (let i = 0; i < 9; i++) {
            await adminClient.createPost({channel_id: townSquare.id, message: `This is the post ${i}`});
        }

        // # Export
        const firstRow = await goToComplianceAndExport(page);

        // * 10 messages are exported
        await expectExportedMessagesCount(firstRow, 10);
    });

    /**
     * @objective Verify the export job button is disabled when compliance export is disabled.
     */
    test('MM-T1165 - Compliance Export - Fields disabled when disabled', {tag: tags}, async ({pw}) => {
        const setup = await setupComplianceExport(pw);
        restoreConfig = setup.restoreConfig;
        const {adminClient, townSquare, page} = setup;
        await doInitialExport(page, adminClient, townSquare.id);

        // # Go to the compliance page and disable the export
        await gotoCompliancePage(page);
        await page.getByTestId('enableComplianceExportfalse').click();

        // * The run export button is disabled
        await expect(page.getByRole('button', {name: /run compliance export job now/i})).toBeDisabled();
    });

    /**
     * @objective Verify a running compliance export job can be canceled.
     */
    test('MM-T1167 - Compliance Export job can be canceled', {tag: tags}, async ({pw}) => {
        const setup = await setupComplianceExport(pw);
        restoreConfig = setup.restoreConfig;
        const {adminClient, townSquare, page} = setup;
        await doInitialExport(page, adminClient, townSquare.id);

        // # Go to the compliance page, enable the export and start a job
        await gotoCompliancePage(page);
        await enableComplianceExport(page);
        await page.getByRole('button', {name: /run compliance export job now/i}).click();

        // # Cancel the job
        await page
            .getByTitle(/cancel/i)
            .first()
            .click();

        // * The newest row shows the canceled status
        await expect(exportJobRows(page).first().locator('td').first()).toHaveText('Canceled');
    });
});
