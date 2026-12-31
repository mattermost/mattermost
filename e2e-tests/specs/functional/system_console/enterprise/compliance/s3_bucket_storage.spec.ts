// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import {expect, test} from '@mattermost/playwright-lib';

import {doInitialExport, downloadAndUnzipExportFile, postImage, setupComplianceExport} from './compliance_helpers';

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

        const {adminClient, townSquare, systemConsolePage, complianceExport, restoreConfig} =
            await setupComplianceExport(pw);

        try {
            await doInitialExport(complianceExport, adminClient, townSquare.id);

            // # Go to file storage settings and test the S3 connection
            await systemConsolePage.fileStorage.goto();
            await expect(systemConsolePage.header.title).toHaveText('File Storage');
            await systemConsolePage.fileStorage.runTestConnection();

            // * The connection is successful
            await expect(systemConsolePage.fileStorage.connectionMessage('Connection was successful')).toBeVisible();

            // # Post an attachment and export
            await postImage(adminClient, townSquare.id);
            const firstRow = await complianceExport.gotoAndExport();

            // * The export can be downloaded from the S3 bucket
            const exported = await downloadAndUnzipExportFile(systemConsolePage, firstRow);
            exported.cleanup();
        } finally {
            await restoreConfig();
        }
    },
);
