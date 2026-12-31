// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import {expect, test} from '@mattermost/playwright-lib';

import {
    doInitialExport,
    downloadAndUnzipExportFile,
    exportAndExpectMessagesCount,
    postImage,
    setupComplianceExport,
} from './compliance_helpers';

test.describe('Compliance Export - UI', () => {
    let restoreConfig: (() => Promise<void>) | undefined;

    test.afterEach(async () => {
        await restoreConfig?.();
        restoreConfig = undefined;
    });

    /**
     * @objective Verify a CSV compliance export with an attachment offers a downloadable zip file.
     */
    test(
        'MM-T3435 - Download Compliance Export Files - CSV Format',
        {tag: ['@system_console', '@enterprise', '@compliance_export']},
        async ({pw}) => {
            const setup = await setupComplianceExport(pw);
            restoreConfig = setup.restoreConfig;
            const {adminClient, townSquare, systemConsolePage, complianceExport} = setup;
            await doInitialExport(complianceExport, adminClient, townSquare.id);

            // # Post an attachment and export
            await postImage(adminClient, townSquare.id);
            const firstRow = await complianceExport.gotoAndExport();

            // * The export can be downloaded as a zip file
            const exported = await downloadAndUnzipExportFile(systemConsolePage, firstRow);
            exported.cleanup();
        },
    );

    /**
     * @objective Verify an export without new messages has no download link.
     */
    test(
        'MM-T3438 - Download Compliance Export Files when 0 messages exported',
        {tag: ['@system_console', '@enterprise', '@compliance_export']},
        async ({pw}) => {
            const setup = await setupComplianceExport(pw);
            restoreConfig = setup.restoreConfig;
            const {adminClient, townSquare, systemConsolePage, complianceExport} = setup;
            await doInitialExport(complianceExport, adminClient, townSquare.id);

            // # Post an attachment and export
            await postImage(adminClient, townSquare.id);
            const firstRow = await complianceExport.gotoAndExport();

            // * The export can be downloaded as a zip file
            const exported = await downloadAndUnzipExportFile(systemConsolePage, firstRow);
            exported.cleanup();

            // # Export again without new posts
            const secondRow = await complianceExport.gotoAndExport();

            // * The download link does not exist this time
            await expect(complianceExport.jobTable.downloadText(secondRow)).toHaveCount(0);
        },
    );

    /**
     * @objective Verify a compliance export run shows its entry in the job table.
     */
    test(
        'MM-T1168 - Compliance Export - Run Now, entry appears in job table',
        {tag: ['@system_console', '@enterprise', '@compliance_export']},
        async ({pw}) => {
            const setup = await setupComplianceExport(pw);
            restoreConfig = setup.restoreConfig;
            const {adminClient, townSquare, complianceExport} = setup;
            await doInitialExport(complianceExport, adminClient, townSquare.id);

            // # Post an attachment and export
            await postImage(adminClient, townSquare.id);
            await complianceExport.goto();
            const firstRow = await complianceExport.runExportAndWaitForFile();

            // * The table header is correct
            const headers = complianceExport.jobTable.headerCells;
            await expect(headers.nth(0)).toHaveText('Status');
            await expect(headers.nth(1)).toHaveText('Finish Time');
            await expect(headers.nth(2)).toHaveText('Run Time');
            await expect(headers.nth(3)).toHaveText('Files');
            await expect(headers.nth(4)).toHaveText('Details');

            // * The newest row describes the finished job
            const cells = complianceExport.jobTable.cells(firstRow);
            await expect(cells.nth(0)).toHaveText('Success');
            await expect(cells.nth(2)).toContainText('seconds');
            await expect(cells.nth(3)).toHaveText('Download');
            await expect(cells.nth(4)).toHaveText('1 message exported.');
        },
    );

    /**
     * @objective Verify an export with an attachment and nine text messages exports ten messages.
     */
    test(
        'MM-T1169 - Compliance Export - CSV and Global Relay',
        {tag: ['@system_console', '@enterprise', '@compliance_export']},
        async ({pw}) => {
            const setup = await setupComplianceExport(pw);
            restoreConfig = setup.restoreConfig;
            const {adminClient, townSquare, complianceExport} = setup;
            await doInitialExport(complianceExport, adminClient, townSquare.id);

            // # Post an attachment and nine text messages
            await postImage(adminClient, townSquare.id);
            for (let i = 0; i < 9; i++) {
                await adminClient.createPost({channel_id: townSquare.id, message: `This is the post ${i}`});
            }

            // # Export
            // * 10 messages are exported
            await exportAndExpectMessagesCount(complianceExport, 10);
        },
    );

    /**
     * @objective Verify the export job button is disabled when compliance export is disabled.
     */
    test(
        'MM-T1165 - Compliance Export - Fields disabled when disabled',
        {tag: ['@system_console', '@enterprise', '@compliance_export']},
        async ({pw}) => {
            const setup = await setupComplianceExport(pw);
            restoreConfig = setup.restoreConfig;
            const {adminClient, townSquare, complianceExport} = setup;
            await doInitialExport(complianceExport, adminClient, townSquare.id);

            // # Go to the compliance page and disable the export
            await complianceExport.goto();
            await complianceExport.enableFalse.click();

            // * The run export button is disabled
            await expect(complianceExport.runJobButton).toBeDisabled();
        },
    );

    /**
     * @objective Verify a running compliance export job can be canceled.
     */
    test(
        'MM-T1167 - Compliance Export job can be canceled',
        {tag: ['@system_console', '@enterprise', '@compliance_export']},
        async ({pw}) => {
            const setup = await setupComplianceExport(pw);
            restoreConfig = setup.restoreConfig;
            const {adminClient, townSquare, complianceExport} = setup;
            await doInitialExport(complianceExport, adminClient, townSquare.id);

            // # Go to the compliance page, enable the export and start a job
            await complianceExport.goto();
            await complianceExport.enable();
            await complianceExport.runJobButton.click();

            // # Cancel the job
            await complianceExport.cancelJob();

            // * The newest row shows the canceled status
            await expect(complianceExport.jobTable.statusCell(complianceExport.jobTable.firstRow)).toHaveText(
                'Canceled',
            );
        },
    );
});
