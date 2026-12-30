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

const tags = ['@system_console', '@enterprise', '@compliance_export'];

test.describe('Compliance Export - download files', () => {
    let restoreConfig: (() => Promise<void>) | undefined;

    // Each export waits for the server's job scheduler, and a repeated export can take another round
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
    test('MM-T1172 - Compliance Export - Deleted file is indicated in CSV File Export', {tag: tags}, async ({pw}) => {
        const setup = await setupComplianceExport(pw);
        restoreConfig = setup.restoreConfig;
        const {adminClient, townSquare, systemConsolePage, complianceExport} = setup;

        // # Enable the export, post an attachment and export
        await complianceExport.goto();
        await complianceExport.enable();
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
    });

    /**
     * @objective Verify a deleted attachment is indicated in the Actiance XML export and the file is included.
     */
    test(
        'MM-T1173 - Compliance Export - Deleted file is indicated in Actiance XML File Export',
        {tag: tags},
        async ({pw}) => {
            const setup = await setupComplianceExport(pw);
            restoreConfig = setup.restoreConfig;
            const {adminClient, townSquare, systemConsolePage, complianceExport} = setup;

            // # Enable the Actiance export, post an attachment and export
            await complianceExport.goto();
            await complianceExport.enable('actiance');
            await postImage(adminClient, townSquare.id);
            await complianceExport.runExport();

            // # Delete the post and export again
            await deleteLastPost(adminClient, townSquare.id);
            await complianceExport.goto();
            const firstRow = await complianceExport.runExportUntilFileAvailable();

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
    test('MM-T3436 - Download Compliance Export Files - Actiance XML Format', {tag: tags}, async ({pw}) => {
        const setup = await setupComplianceExport(pw);
        restoreConfig = setup.restoreConfig;
        const {adminClient, townSquare, systemConsolePage, complianceExport} = setup;

        // # Enable the Actiance export, post an attachment and export
        await complianceExport.goto();
        await complianceExport.enable('actiance');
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
    });

    /**
     * @objective Verify an edited post is exported with its updated text.
     */
    test('MM-T1176 - Compliance export should include updated post after editing', {tag: tags}, async ({pw}) => {
        const setup = await setupComplianceExport(pw);
        restoreConfig = setup.restoreConfig;
        const {adminClient, townSquare, systemConsolePage, complianceExport} = setup;

        // # Enable the Actiance export, post a message and export
        await complianceExport.goto();
        await complianceExport.enable('actiance');
        await adminClient.createPost({channel_id: townSquare.id, message: 'Testing'});
        await complianceExport.runExport();

        // # Edit the post and export again
        await editLastPost(adminClient, townSquare.id, 'Hello');
        await complianceExport.goto();
        const firstRow = await complianceExport.runExportUntilFileAvailable();

        // # Download and extract the export
        const exported = await downloadAndUnzipExportFile(systemConsolePage, firstRow);

        try {
            // * The export contains the edited text
            expect(exported.readFile('actiance_export.xml')).toContain('<Content>Hello</Content>');
        } finally {
            exported.cleanup();
        }
    });

    /**
     * @objective Verify deactivated users are left out of and reactivated users are back in the Actiance export.
     */
    test(
        'MM-T3305 - Verify Deactivated users are displayed properly in Compliance Exports',
        {tag: tags},
        async ({pw}) => {
            const setup = await setupComplianceExport(pw);
            restoreConfig = setup.restoreConfig;
            const {adminClient, user, team, systemConsolePage, complianceExport} = setup;

            const channel = await adminClient.createChannel(
                pw.random.channel({
                    teamId: team.id,
                    name: 'export-channel',
                    displayName: 'Export Channel',
                    unique: true,
                }),
            );
            await adminClient.addToChannel(user.id, channel.id);
            const loginName = `<LoginName>${user.username}@sample.mattermost.com</LoginName>`;

            // # Post a message mentioning the user and deactivate the user
            await adminClient.createPost({channel_id: channel.id, message: `@${user.username} : Admin 1`});
            await adminClient.updateUserActive(user.id, false);

            // # Enable the Actiance export and export
            await complianceExport.goto();
            await complianceExport.enable('actiance');
            let firstRow = await complianceExport.runExportUntilFileAvailable();
            let exported = await downloadAndUnzipExportFile(systemConsolePage, firstRow);
            try {
                // * The export contains the deactivated user
                expect(exported.readFile('actiance_export.xml')).toContain(loginName);
            } finally {
                exported.cleanup();
            }

            // # Post another message and export
            await adminClient.createPost({channel_id: channel.id, message: `@${user.username} : Admin2`});
            await complianceExport.goto();
            firstRow = await complianceExport.runExportUntilFileAvailable();
            exported = await downloadAndUnzipExportFile(systemConsolePage, firstRow);
            try {
                // * The export does not contain the deactivated user
                expect(exported.readFile('actiance_export.xml')).not.toContain(loginName);
            } finally {
                exported.cleanup();
            }

            // # Reactivate the user, post another message and export
            await adminClient.updateUserActive(user.id, true);
            await adminClient.createPost({channel_id: channel.id, message: `@${user.username} : Admin3`});
            await complianceExport.goto();
            firstRow = await complianceExport.runExportUntilFileAvailable();
            exported = await downloadAndUnzipExportFile(systemConsolePage, firstRow);
            try {
                // * The export contains the reactivated user
                expect(exported.readFile('actiance_export.xml')).toContain(loginName);
            } finally {
                exported.cleanup();
            }
        },
    );
});
