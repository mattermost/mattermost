// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import type {PlaywrightExtended} from '@mattermost/playwright-lib';
import {test, restoreConfigSectionsAfterEach} from '@mattermost/playwright-lib';

import {verifyExtendedSession, verifyNotExtendedSession} from './session_db';

const sessionLengthInHours = 1;
const tags = ['@enterprise', '@extend_session', '@saml', '@keycloak'];

async function provisionSamlUser(pw: PlaywrightExtended, extendSession: boolean) {
    const {adminClient} = await pw.getAdminClient();
    const team = await pw.createNewTeam(adminClient);
    await pw.ensureKeycloak();
    await adminClient.patchConfig({
        ServiceSettings: {
            SessionLengthSSOInHours: sessionLengthInHours,
            ExtendSessionLengthWithActivity: extendSession,
        },
    });

    // # Create the Keycloak user and log in through SAML for the first time to provision the account
    const keycloakUser = pw.generateKeycloakUser('samlsession');
    await pw.createKeycloakUser(keycloakUser);

    await pw.hasSeenLandingPage();
    await pw.loginPage.goto();
    await pw.loginPage.toBeVisible();
    await pw.loginPage.samlLoginButton.click();
    await pw.keycloakLoginPage.login(keycloakUser.username, keycloakUser.password);
    await pw.loginPage.expectNotOnLoginPage();

    // # Add the provisioned user to the team and drop the session the first login created
    const samlUser = await adminClient.getUserByUsername(keycloakUser.username);
    await adminClient.addToTeam(team.id, samlUser.id);
    await adminClient.revokeAllSessionsForUser(samlUser.id);

    // # Log in through SAML again
    await pw.loginPage.goto();
    await pw.loginPage.toBeVisible();
    await pw.loginPage.samlLoginButton.click();
    await pw.keycloakLoginPage.loginIfFormShown(keycloakUser.username, keycloakUser.password);
    await pw.loginPage.expectNotOnLoginPage();

    return {adminClient, team, samlUser};
}

test.describe('Extended Session Length - SAML login', () => {
    restoreConfigSectionsAfterEach(['ServiceSettings', 'SamlSettings']);

    test.beforeEach(async ({pw}) => {
        await pw.ensureLicense();
        await pw.skipIfNoLicense();
    });

    /**
     * @objective Verify a SAML user's session is extended by activity when session extension is enabled.
     *
     * @precondition
     * A Keycloak realm reachable at SamlSettings.IdpURL, with a SAML client matching
     * ServiceProviderIdentifier.
     */
    test(
        'MM-T4047_1 SAML/SSO user session should have extended due to user activity when enabled',
        {tag: tags},
        async ({pw}) => {
            const {adminClient, team, samlUser} = await provisionSamlUser(pw, true);

            // * Verify the session is extended
            await verifyExtendedSession(
                adminClient,
                pw.loginPage.page,
                samlUser.id,
                sessionLengthInHours,
                (message) => pw.channelsPage.postMessage(message),
                async () => {
                    await pw.channelsPage.goto(team.name, 'off-topic');
                    await pw.channelsPage.toBeVisible();
                },
            );
        },
    );

    /**
     * @objective Verify a SAML user's session is not extended by activity when session extension is disabled.
     *
     * @precondition
     * A Keycloak realm reachable at SamlSettings.IdpURL, with a SAML client matching
     * ServiceProviderIdentifier.
     */
    test(
        'MM-T4047_2 SAML/SSO user session should not extend even with user activity when disabled',
        {tag: tags},
        async ({pw}) => {
            const {adminClient, team, samlUser} = await provisionSamlUser(pw, false);

            // * Verify the session is not extended
            await verifyNotExtendedSession(
                adminClient,
                pw.loginPage.page,
                samlUser.id,
                (message) => pw.channelsPage.postMessage(message),
                async () => {
                    await pw.channelsPage.goto(team.name, 'off-topic');
                    await pw.channelsPage.toBeVisible();
                },
            );
        },
    );
});
