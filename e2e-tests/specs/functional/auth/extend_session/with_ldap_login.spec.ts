// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import {test, restoreConfigSectionsAfterEach} from '@mattermost/playwright-lib';

import {verifyExtendedSession, verifyNotExtendedSession} from './session_db';

const sessionLengthInHours = 1;
test.describe('Extended Session Length - LDAP login', () => {
    restoreConfigSectionsAfterEach(['ServiceSettings']);

    test.beforeEach(async ({pw}) => {
        await pw.ensureLicense();
        await pw.skipIfNoLicense();
    });

    /**
     * @objective Verify an LDAP user's session is extended by activity when session extension is enabled.
     *
     * @precondition
     * An LDAP directory reachable at the configured LdapSettings.LdapServer/LdapPort.
     */
    test(
        'MM-T4046_1 LDAP user session should have extended due to user activity when enabled',
        {tag: ['@enterprise', '@extend_session', '@ldap']},
        async ({pw}) => {
            const {adminClient, team} = await pw.initSetup();
            await pw.ensureOpenldap();

            // # Create an LDAP user, provision it by logging in once and add it to the team
            const ldapUser = await pw.createLdapUser(pw.generateLdapUser('ldapsession'));
            const {user: ldapProfile} = await pw.makeClient(
                {username: ldapUser.username, password: ldapUser.password},
                {useCache: false},
            );
            if (!ldapProfile) {
                throw new Error('LDAP user could not log in');
            }
            await adminClient.addToTeam(team.id, ldapProfile.id);

            // # Enable ExtendSessionLengthWithActivity
            await adminClient.patchConfig({
                ServiceSettings: {SessionLengthWebInHours: sessionLengthInHours, ExtendSessionLengthWithActivity: true},
            });

            // # Log in as the LDAP user with only one active session
            await adminClient.revokeAllSessionsForUser(ldapProfile.id);
            const {channelsPage} = await pw.testBrowser.login(ldapProfile);

            // * Verify the session is extended
            await verifyExtendedSession(
                adminClient,
                channelsPage,
                ldapProfile.id,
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
     * @objective Verify an LDAP user's session is not extended by activity when session extension is disabled.
     *
     * @precondition
     * An LDAP directory reachable at the configured LdapSettings.LdapServer/LdapPort.
     */
    test(
        'MM-T4046_2 LDAP user session should not extend even with user activity when disabled',
        {tag: ['@enterprise', '@extend_session', '@ldap']},
        async ({pw}) => {
            const {adminClient, team} = await pw.initSetup();
            await pw.ensureOpenldap();

            // # Create an LDAP user, provision it by logging in once and add it to the team
            const ldapUser = await pw.createLdapUser(pw.generateLdapUser('ldapsession'));
            const {user: ldapProfile} = await pw.makeClient(
                {username: ldapUser.username, password: ldapUser.password},
                {useCache: false},
            );
            if (!ldapProfile) {
                throw new Error('LDAP user could not log in');
            }
            await adminClient.addToTeam(team.id, ldapProfile.id);

            // # Disable ExtendSessionLengthWithActivity
            await adminClient.patchConfig({
                ServiceSettings: {
                    SessionLengthWebInHours: sessionLengthInHours,
                    ExtendSessionLengthWithActivity: false,
                },
            });

            // # Log in as the LDAP user with only one active session
            await adminClient.revokeAllSessionsForUser(ldapProfile.id);
            const {channelsPage} = await pw.testBrowser.login(ldapProfile);

            // * Verify the session is not extended
            await verifyNotExtendedSession(
                adminClient,
                channelsPage,
                ldapProfile.id,
                (message) => channelsPage.postMessage(message),
                async () => {
                    await channelsPage.goto(team.name, 'off-topic');
                    await channelsPage.toBeVisible();
                },
            );
        },
    );
});
