// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import {test, restoreConfigSectionsAfterEach} from '@mattermost/playwright-lib';

import {verifyExtendedSession, verifyNotExtendedSession} from './session_db';

const sessionLengthInHours = 1;
const tags = ['@enterprise', '@extend_session'];

test.describe('Extended Session Length - email login', () => {
    restoreConfigSectionsAfterEach(['ServiceSettings']);

    test.beforeEach(async ({pw}) => {
        await pw.ensureLicense();
        await pw.skipIfNoLicense();
    });

    /**
     * @objective Verify an email user's session is extended by activity when session extension is enabled.
     */
    test(
        'MM-T4045_1 Email user session should have extended due to user activity when enabled',
        {tag: tags},
        async ({pw}) => {
            const {adminClient, user, team} = await pw.initSetup();

            // # Enable ExtendSessionLengthWithActivity
            await adminClient.patchConfig({
                ServiceSettings: {SessionLengthWebInHours: sessionLengthInHours, ExtendSessionLengthWithActivity: true},
            });

            // # Log in as the email user
            await adminClient.revokeAllSessionsForUser(user.id);
            const {channelsPage} = await pw.testBrowser.login(user);

            // * Verify the session is extended
            await verifyExtendedSession(
                adminClient,
                channelsPage,
                user.id,
                sessionLengthInHours,
                (message) => channelsPage.postMessage(message),
                async () => {
                    await channelsPage.goto(team.name, 'off-topic');
                    await channelsPage.toBeVisible();
                },
            );
        },
    );

    /**
     * @objective Verify an email user's session is not extended by activity when session extension is disabled.
     */
    test(
        'MM-T4045_2 Email user session should not extend even with user activity when disabled',
        {tag: tags},
        async ({pw}) => {
            const {adminClient, user, team} = await pw.initSetup();

            // # Disable ExtendSessionLengthWithActivity
            await adminClient.patchConfig({
                ServiceSettings: {
                    SessionLengthWebInHours: sessionLengthInHours,
                    ExtendSessionLengthWithActivity: false,
                },
            });

            // # Log in as the email user
            await adminClient.revokeAllSessionsForUser(user.id);
            const {channelsPage} = await pw.testBrowser.login(user);

            // * Verify the session is not extended
            await verifyNotExtendedSession(
                adminClient,
                channelsPage,
                user.id,
                (message) => channelsPage.postMessage(message),
                async () => {
                    await channelsPage.goto(team.name, 'off-topic');
                    await channelsPage.toBeVisible();
                },
            );
        },
    );
});
