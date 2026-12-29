// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import {expect, test} from '@mattermost/playwright-lib';

import {
    doInitialExport,
    downloadAndUnzipExportFile,
    goToComplianceAndExport,
    postImage,
    setupComplianceExport,
} from './compliance_helpers';

/**
 * @objective Verify a compliance export can be downloaded when file storage is an S3 (Minio) bucket.
 *
 * @precondition
 * A Minio instance reachable by the server (started by pw.ensureMinio()). Not applicable to Cloud.
 */
test(
    'MM-T3439 - Download Compliance Export Files - S3 Bucket Storage',
    {tag: ['@system_console', '@enterprise', '@compliance_export']},
    async ({pw}) => {
        // # Point the server at Minio before anything is uploaded
        await pw.ensureMinio();

        const {adminClient, townSquare, page, restoreConfig} = await setupComplianceExport(pw);

        try {
            await doInitialExport(page, adminClient, townSquare.id);

            // # Go to file storage settings and test the S3 connection
            await page.goto('/admin_console/environment/file_storage');
            await expect(page.locator('.admin-console__header')).toHaveText('File Storage');
            await page.getByRole('button', {name: 'Test Connection'}).click();

            // * The connection is successful
            await expect(page.getByText('Connection was successful')).toBeVisible();

            // # Post an attachment and export
            await postImage(adminClient, townSquare.id);
            const firstRow = await goToComplianceAndExport(page);

            // * The export can be downloaded from the S3 bucket
            const exported = await downloadAndUnzipExportFile(page, firstRow);
            exported.cleanup();
        } finally {
            await restoreConfig();
        }
    },
);
