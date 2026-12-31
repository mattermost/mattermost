// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import {expect, test} from '@mattermost/playwright-lib';

import {deleteLastPost, downloadAndUnzipExportFile, postImage, setupComplianceExport} from './compliance_helpers';

test.describe('Compliance Export - download CSV file', () => {
    let restoreConfig: (() => Promise<void>) | undefined;

    // Each export waits for the server's job scheduler
    test.beforeEach(() => {
        test.slow();
    });

    test.afterEach(async () => {
        await restoreConfig?.();
        restoreConfig = undefined;
    });

    /**
     * @objective Verify a deleted attachment is indicated in the CSV export.
     */
    test(
        'MM-T1172 - Compliance Export - Deleted file is indicated in CSV File Export',
        {tag: ['@system_console', '@enterprise', '@compliance_export']},
        async ({pw}) => {
            const setup = await setupComplianceExport(pw, {format: 'csv'});
            restoreConfig = setup.restoreConfig;
            const {adminClient, townSquare, systemConsolePage, complianceExport} = setup;

            // # Enable the export, post an attachment and export
            await complianceExport.goto();
            await postImage(adminClient, townSquare.id);
            await complianceExport.gotoAndExport();

            // # Delete the post and export again
            await deleteLastPost(adminClient, townSquare.id);
            const firstRow = await complianceExport.gotoAndExport();

            // # Download and extract the export
            const exported = await downloadAndUnzipExportFile(systemConsolePage, firstRow);

            try {
                // * The export marks the deleted attachment
                expect(exported.readFile('posts.csv')).toContain('deleted attachment');
            } finally {
                exported.cleanup();
            }
        },
    );
});
