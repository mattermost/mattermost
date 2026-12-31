// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import {expect, getRandomId, test, type ExportFormat, type PlaywrightExtended} from '@mattermost/playwright-lib';

import {createPostWithToken, downloadAndUnzipExportFile, setupComplianceExport} from './compliance_helpers';

async function setupBot(pw: PlaywrightExtended, format: ExportFormat) {
    const setup = await setupComplianceExport(pw, {
        format,
        config: {ServiceSettings: {EnforceMultifactorAuthentication: false}},
    });
    const {adminClient, team, user, complianceExport} = setup;

    try {
        // # Create a bot with system admin roles and a channel it can post in
        const bot = await adminClient.createBot({username: `bot${getRandomId()}`, display_name: 'Export Bot'});
        await adminClient.updateUserRoles(bot.user_id, 'system_admin system_user');
        await adminClient.addToTeam(team.id, bot.user_id);
        const channel = await adminClient.createChannel(
            pw.random.channel({teamId: team.id, name: 'bot-channel', displayName: 'Bot Channel', unique: true}),
        );
        await adminClient.addToChannel(bot.user_id, channel.id);
        await adminClient.addToChannel(user.id, channel.id);
        const {token} = await adminClient.createUserAccessToken(bot.user_id, 'compliance export e2e');
        if (!token) {
            throw new Error('Expected a token secret from createUserAccessToken');
        }

        // # Do an initial export, so later exports only hold new posts
        await complianceExport.gotoAndExport();

        return {...setup, bot, channel, token};
    } catch (error) {
        await setup.restoreConfig();
        throw error;
    }
}

test.describe('Compliance Export - bot posts', () => {
    let restoreConfig: (() => Promise<void>) | undefined;

    test.afterEach(async () => {
        await restoreConfig?.();
        restoreConfig = undefined;
    });

    /**
     * @objective Verify the CSV export identifies a message posted by a bot with the bot user type.
     */
    test(
        'MM-T1175_1 - UserType identifies that the message is posted by a bot',
        {tag: ['@system_console', '@enterprise', '@compliance_export']},
        async ({pw}) => {
            const setup = await setupBot(pw, 'csv');
            restoreConfig = setup.restoreConfig;
            const {channelsPage, systemConsolePage, complianceExport, bot, channel, token, team} = setup;
            const message = `This is CSV bot message from ${bot.display_name} at ${Date.now()}`;

            // # Post a message as the bot and verify it is visible
            await createPostWithToken(token, {
                channel_id: channel.id,
                message,
                props: {attachments: [{pretext: 'Look some text', text: 'This is text'}]},
            });
            await channelsPage.goto(team.name, channel.name);
            await expect(channelsPage.messageWithText(message)).toBeVisible();

            // # Run the export and download it
            await complianceExport.goto();
            const firstRow = await complianceExport.runExportAndWaitForFile();
            const exported = await downloadAndUnzipExportFile(systemConsolePage, firstRow);

            try {
                // * The export marks the message as posted by a bot
                expect(exported.readFile('posts.csv')).toContain(`${message},message,bot`);
            } finally {
                exported.cleanup();
            }
        },
    );

    /**
     * @objective Verify the Actiance XML export identifies a message posted by a bot with the bot user type.
     */
    test(
        'MM-T1175_2 - UserType identifies that the message is posted by a bot',
        {tag: ['@system_console', '@enterprise', '@compliance_export']},
        async ({pw}) => {
            const setup = await setupBot(pw, 'actiance');
            restoreConfig = setup.restoreConfig;
            const {channelsPage, systemConsolePage, complianceExport, bot, channel, token, team} = setup;
            const message = `This is XML bot message from ${bot.display_name} at ${Date.now()}`;

            // # Post a message as the bot and verify it is visible
            await createPostWithToken(token, {
                channel_id: channel.id,
                message,
                props: {attachments: [{pretext: 'Look some text', text: 'This is text'}]},
            });
            await channelsPage.goto(team.name, channel.name);
            await expect(channelsPage.messageWithText(message)).toBeVisible();

            // # Run the export and download it
            await complianceExport.goto();
            const firstRow = await complianceExport.runExportAndWaitForFile();
            const exported = await downloadAndUnzipExportFile(systemConsolePage, firstRow);

            try {
                // * The export has the message and marks it as posted by a bot
                const xml = exported.readFile('actiance_export.xml');
                expect(xml).toContain(message);
                expect(xml).toContain('<UserType>bot</UserType>');
            } finally {
                exported.cleanup();
            }
        },
    );
});
