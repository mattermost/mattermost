// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import {expect, test} from '@mattermost/playwright-lib';

import {
    EXPORT_IMAGE,
    deleteLastPost,
    downloadAndUnzipExportFile,
    editLastPost,
    postImage,
    setupComplianceExport,
} from './compliance_helpers';

test.describe('Compliance Export - download Actiance file', () => {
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
     * @objective Verify a deleted attachment is indicated in the Actiance XML export and the file is included.
     */
    test(
        'MM-T1173 - Compliance Export - Deleted file is indicated in Actiance XML File Export',
        {tag: ['@system_console', '@enterprise', '@compliance_export']},
        async ({pw}) => {
            const setup = await setupComplianceExport(pw, {format: 'actiance'});
            restoreConfig = setup.restoreConfig;
            const {adminClient, townSquare, systemConsolePage, complianceExport} = setup;

            // # Enable the Actiance export, post an attachment and export
            await complianceExport.goto();
            await postImage(adminClient, townSquare.id);
            await complianceExport.runExport();

            // # Delete the post and export again
            await deleteLastPost(adminClient, townSquare.id);
            await complianceExport.goto();
            const firstRow = await complianceExport.runExportAndWaitForFile();

            // # Download and extract the export
            const exported = await downloadAndUnzipExportFile(systemConsolePage, firstRow);

            try {
                // * The export marks the deleted file
                expect(exported.readFile('actiance_export.xml')).toContain(`delete file uploaded-${EXPORT_IMAGE}`);

                // * The image is part of the export
                expect(exported.findFiles(new RegExp(EXPORT_IMAGE)).length).not.toBe(0);
            } finally {
                exported.cleanup();
            }
        },
    );

    /**
     * @objective Verify an Actiance XML export is downloadable and contains the posted message and the attached file.
     */
    test(
        'MM-T3436 - Download Compliance Export Files - Actiance XML Format',
        {tag: ['@system_console', '@enterprise', '@compliance_export']},
        async ({pw}) => {
            const setup = await setupComplianceExport(pw, {format: 'actiance'});
            restoreConfig = setup.restoreConfig;
            const {adminClient, townSquare, systemConsolePage, complianceExport} = setup;

            // # Enable the Actiance export, post an attachment and export
            await complianceExport.goto();
            await postImage(adminClient, townSquare.id);
            const firstRow = await complianceExport.runExport();

            // * The download option is provided
            await expect(complianceExport.jobTable.downloadText(firstRow)).toBeVisible();

            // # Download and extract the export
            const exported = await downloadAndUnzipExportFile(systemConsolePage, firstRow);

            try {
                // * The export holds the posted message content
                expect(exported.readFile('actiance_export.xml')).toContain(`file uploaded-${EXPORT_IMAGE}`);

                // * The attached file is included
                expect(exported.findFiles(new RegExp(EXPORT_IMAGE)).length).not.toBe(0);
            } finally {
                exported.cleanup();
            }
        },
    );

    /**
     * @objective Verify an edited post is exported with its updated text.
     */
    test(
        'MM-T1176 - Compliance export should include updated post after editing',
        {tag: ['@system_console', '@enterprise', '@compliance_export']},
        async ({pw}) => {
            const setup = await setupComplianceExport(pw, {format: 'actiance'});
            restoreConfig = setup.restoreConfig;
            const {adminClient, townSquare, systemConsolePage, complianceExport} = setup;

            // # Enable the Actiance export, post a message and export
            await complianceExport.goto();
            await adminClient.createPost({channel_id: townSquare.id, message: 'Testing'});
            await complianceExport.runExport();

            // # Edit the post and export again
            await editLastPost(adminClient, townSquare.id, 'Hello');
            await complianceExport.goto();
            const firstRow = await complianceExport.runExportAndWaitForFile();

            // # Download and extract the export
            const exported = await downloadAndUnzipExportFile(systemConsolePage, firstRow);

            try {
                // * The export contains the edited text
                expect(exported.readFile('actiance_export.xml')).toContain('<Content>Hello</Content>');
            } finally {
                exported.cleanup();
            }
        },
    );
});
