// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import {expect, test} from '@mattermost/playwright-lib';

import {downloadAndUnzipExportFile, setupComplianceExport} from './compliance_helpers';

test.describe('Compliance Export - Actiance file and deactivated users', () => {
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
     * @objective Verify deactivated users are left out of and reactivated users are back in the Actiance export.
     */
    test(
        'MM-T3305 - Verify Deactivated users are displayed properly in Compliance Exports',
        {tag: ['@system_console', '@enterprise', '@compliance_export']},
        async ({pw}) => {
            const setup = await setupComplianceExport(pw, {format: 'actiance'});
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
            let firstRow = await complianceExport.runExportAndWaitForFile();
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
            firstRow = await complianceExport.runExportAndWaitForFile();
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
            firstRow = await complianceExport.runExportAndWaitForFile();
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
