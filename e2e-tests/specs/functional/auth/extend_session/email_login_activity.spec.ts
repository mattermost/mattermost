// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import {expect, test, restoreConfigSectionsAfterEach} from '@mattermost/playwright-lib';

import {expireSessionAt, getActiveSessions, getSession} from './session_db';

const ONE_DAY = 24 * 60 * 60 * 1000;

const tags = ['@enterprise', '@extend_session'];

test.describe('MM-T2575 Extend Session - Email Login', () => {
    restoreConfigSectionsAfterEach(['ServiceSettings']);

    test.beforeEach(async ({pw}) => {
        await pw.ensureLicense();
        await pw.skipIfNoLicense();
    });

    /**
     * @objective Verify a user whose session expired while "Extend session length with activity" is on is
     * redirected to the login page, and the expired session is not extended.
     */
    test('should redirect to login page when session expired', {tag: tags}, async ({pw}) => {
        const {adminClient, user, team, offTopicUrl} = await pw.initSetup();

        // # Enable session extension with a one hour session
        await adminClient.patchConfig({
            ServiceSettings: {ExtendSessionLengthWithActivity: true, SessionLengthWebInHours: 1},
        });

        // # Log in as the test user and go to the off-topic channel
        await adminClient.revokeAllSessionsForUser(user.id);
        const {channelsPage, page} = await pw.testBrowser.login(user);
        await channelsPage.goto(team.name, 'off-topic');
        await channelsPage.toBeVisible();

        // # Get the active session as baseline reference
        const initialSessions = await getActiveSessions(user.id);
        expect(initialSessions).toHaveLength(1);
        const initialSession = initialSessions[0];

        // # Post a message to the channel
        await channelsPage.postMessage(`${Date.now()}`);

        // # Expire the session just after it was created, then drop the cache and reload
        const expiredSession = initialSession.createAt + 1;
        const updatedSession = await expireSessionAt(adminClient, initialSession.id, expiredSession);
        expect(updatedSession.expiresAt).toBe(expiredSession);
        await channelsPage.reload();

        // * Verify the user is redirected to the login page due to the expired session
        await channelsPage.gotoUrl(offTopicUrl);
        await expect(page).toHaveURL(new RegExp(`/login\\?redirect_to=${offTopicUrl.replace(/\//g, '%2F')}`));

        // * Verify the user has no active session and the expired session was not extended
        expect(await getActiveSessions(user.id)).toHaveLength(0);
        const unExtendedSession = await getSession(initialSession.id);
        expect(unExtendedSession.expiresAt).toBe(expiredSession);
    });

    const testCases = [
        {name: 'on visit to a channel', action: 'visit', sessionLengthInHours: 24},
        {name: 'on posting a message', action: 'post', sessionLengthInHours: 48},
        {name: 'on visit to a channel', action: 'visit', sessionLengthInHours: 74},
        {name: 'on posting a message', action: 'post', sessionLengthInHours: 96},
    ] as const;

    for (const testCase of testCases) {
        /**
         * @objective Verify the session is not extended by activity when less than 1% of the session length
         * has elapsed.
         */
        test(
            `with SessionLengthWebInHours ${testCase.sessionLengthInHours} and threshold not met, should not extend session ${testCase.name}`,
            {tag: tags},
            async ({pw}) => {
                const {adminClient, user, team} = await pw.initSetup();

                // # Enable session extension with the configured session length
                await adminClient.patchConfig({
                    ServiceSettings: {
                        ExtendSessionLengthWithActivity: true,
                        SessionLengthWebInHours: testCase.sessionLengthInHours,
                    },
                });

                // # Log in as the test user and go to the off-topic channel
                await adminClient.revokeAllSessionsForUser(user.id);
                const {channelsPage, page} = await pw.testBrowser.login(user);
                await channelsPage.goto(team.name, 'off-topic');
                await channelsPage.toBeVisible();

                // # Get the active session as baseline reference
                const initialSessions = await getActiveSessions(user.id);
                const initialSession = initialSessions[0];

                // # Post a message to the channel
                await channelsPage.postMessage(`${Date.now()}`);

                // # Simulate an elapsed time just below 1% of the session length, then drop the cache and reload
                const elapsedBelowThreshold =
                    initialSession.expiresAt - testCase.sessionLengthInHours * ONE_DAY * 0.0004;
                const updatedSession = await expireSessionAt(adminClient, initialSession.id, elapsedBelowThreshold);
                await channelsPage.reload();

                // # Visit a channel or post a message
                if (testCase.action === 'visit') {
                    await channelsPage.goto(team.name, 'off-topic');
                    await channelsPage.toBeVisible();
                    await expect(page).not.toHaveURL(/\/login\?redirect_to/);
                } else {
                    const message = `${Date.now()}`;
                    await channelsPage.postMessage(message);
                    const lastPost = await channelsPage.getLastPost();
                    await lastPost.toContainText(message);
                }

                // * Verify the session remained the same and was not extended
                const unExtendedSessions = await getActiveSessions(user.id);
                expect(unExtendedSessions[0].id).toBe(initialSession.id);
                expect(unExtendedSessions[0].expiresAt).toBe(updatedSession.expiresAt);
            },
        );
    }

    for (const testCase of testCases) {
        /**
         * @objective Verify the session is extended by activity once more than 1% of the session length has
         * elapsed.
         */
        test(
            `with SessionLengthWebInHours ${testCase.sessionLengthInHours} and threshold met, should extend session ${testCase.name}`,
            {tag: tags},
            async ({pw}) => {
                const {adminClient, user, team} = await pw.initSetup();

                // # Enable session extension with the configured session length
                await adminClient.patchConfig({
                    ServiceSettings: {
                        ExtendSessionLengthWithActivity: true,
                        SessionLengthWebInHours: testCase.sessionLengthInHours,
                    },
                });

                // # Log in as the test user and go to the off-topic channel
                await adminClient.revokeAllSessionsForUser(user.id);
                const {channelsPage, page} = await pw.testBrowser.login(user);
                await channelsPage.goto(team.name, 'off-topic');
                await channelsPage.toBeVisible();

                // # Get the active session as baseline reference
                const initialSessions = await getActiveSessions(user.id);
                const initialSession = initialSessions[0];

                // # Post a message to the channel
                await channelsPage.postMessage(`${Date.now()}`);

                // # Simulate an elapsed time just above 1% of the session length, then drop the cache and reload
                const elapsedAboveThreshold =
                    initialSession.expiresAt - testCase.sessionLengthInHours * ONE_DAY * 0.011;
                const updatedSession = await expireSessionAt(adminClient, initialSession.id, elapsedAboveThreshold);
                await channelsPage.reload();

                // # Visit a channel or post a message
                if (testCase.action === 'visit') {
                    await channelsPage.goto(team.name, 'off-topic');
                    await channelsPage.toBeVisible();
                    await expect(page).not.toHaveURL(/\/login\?redirect_to/);
                } else {
                    const message = `${Date.now()}`;
                    await channelsPage.postMessage(message);
                    const lastPost = await channelsPage.getLastPost();
                    await lastPost.toContainText(message);
                }

                // * Verify the session was extended according to the session length setting
                await expect
                    .poll(async () => (await getActiveSessions(user.id))[0]?.expiresAt ?? 0)
                    .toBeGreaterThan(updatedSession.expiresAt);
                const extendedSession = (await getActiveSessions(user.id))[0];
                expect(extendedSession.id).toBe(updatedSession.id);

                const twentySeconds = 20000;
                const expectedExpiry = new Date().setHours(new Date().getHours() + testCase.sessionLengthInHours);
                expect(Math.abs(extendedSession.expiresAt - expectedExpiry)).toBeLessThan(twentySeconds);
            },
        );
    }
});
