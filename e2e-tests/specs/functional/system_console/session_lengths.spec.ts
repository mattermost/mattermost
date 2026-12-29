// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import {expect, test, restoreConfigSectionsAfterEach} from '@mattermost/playwright-lib';

import {saveConsoleSettings} from './site_configuration/customization_helpers';

const tags = ['@enterprise', '@system_console'];

const helpText = {
    extendSessionLengthWithActivity: {
        false: 'When true, sessions will be automatically extended when the user is active in their Mattermost client. User sessions will only expire if they are not active in their Mattermost client for the entire duration of the session lengths defined in the fields below. When false, sessions will not extend with activity in Mattermost. User sessions will immediately expire at the end of the session length or idle timeouts defined below.',
        true: 'When true, sessions will be automatically extended when the user is active in their Mattermost client. User sessions will only expire if they are not active in their Mattermost client for the entire duration of the session lengths defined in the fields below. When false, sessions will not extend with activity in Mattermost. User sessions will immediately expire at the end of the session length or idle timeouts defined below.',
    },
    sessionLengthWebInHours: {
        false: "The number of hours from the last time a user entered their credentials to the expiry of the user's session. After changing this setting, the new session length will take effect after the next time the user enters their credentials.",
        true: "Set the number of hours from the last activity in Mattermost to the expiry of the user's session when using email and AD/LDAP authentication. After changing this setting, the new session length will take effect after the next time the user enters their credentials.",
    },
    sessionLengthMobileInHours: {
        false: "The number of hours from the last time a user entered their credentials to the expiry of the user's session. After changing this setting, the new session length will take effect after the next time the user enters their credentials.",
        true: "Set the number of hours from the last activity in Mattermost to the expiry of the user's session on mobile. After changing this setting, the new session length will take effect after the next time the user enters their credentials.",
    },
    sessionLengthSSOInHours: {
        false: "The number of hours from the last time a user entered their credentials to the expiry of the user's session. If the authentication method is SAML or GitLab, the user may automatically be logged back in to Mattermost if they are already logged in to SAML or GitLab. After changing this setting, the setting will take effect after the next time the user enters their credentials.",
        true: "Set the number of hours from the last activity in Mattermost to the expiry of the user's session for SSO authentication, such as SAML, GitLab and OAuth 2.0. If the authentication method is SAML or GitLab, the user may automatically be logged back in to Mattermost if they are already logged in to SAML or GitLab. After changing this setting, the setting will take effect after the next time the user enters their credentials.",
    },
    sessionCacheInMinutes: {
        false: 'The number of minutes to cache a session in memory:',
        true: 'The number of minutes to cache a session in memory:',
    },
    sessionIdleTimeoutInMinutes: {
        false: "The number of minutes from the last time a user was active on the system to the expiry of the user's session. Once expired, the user will need to log in to continue. Minimum is 5 minutes, and 0 is unlimited. Applies to the desktop app and browsers. For mobile apps, use an EMM provider to lock the app when not in use. In High Availability mode, enable IP hash load balancing for reliable timeout measurement.",
        true: undefined,
    },
};

test.describe('MM-T2574 Session Lengths', () => {
    restoreConfigSectionsAfterEach(['ServiceSettings']);

    test.beforeEach(async ({pw}) => {
        await pw.ensureLicense();
        await pw.skipIfNoLicense();
    });

    /**
     * @objective Verify "Extend session length with activity" is on by default and hides the idle timeout setting.
     */
    test('"Extend session length with activity" defaults to true', {tag: tags}, async ({pw}) => {
        const {adminClient, adminUser} = await pw.initSetup();
        await adminClient.patchConfig({ServiceSettings: {ExtendSessionLengthWithActivity: true}});
        const {page} = await pw.testBrowser.login(adminUser);

        // # Go to the Session Lengths page
        await page.goto('/admin_console/environment/session_lengths');

        // * Verify the radio is checked and the idle timeout setting does not exist
        await expect(page.locator('#extendSessionLengthWithActivitytrue')).toBeChecked();
        await expect(page.locator('#sessionIdleTimeoutInMinutes')).toHaveCount(0);
    });

    /**
     * @objective Verify turning "Extend session length with activity" off shows the "Session idle timeout" setting.
     */
    test(
        'Setting "Extend session length with activity" to false alters subsequent settings',
        {tag: tags},
        async ({pw}) => {
            const {adminUser} = await pw.initSetup();
            const {page} = await pw.testBrowser.login(adminUser);
            await page.goto('/admin_console/environment/session_lengths');

            // # Turn off session extension
            await page.locator('#extendSessionLengthWithActivityfalse').check();

            // * Verify the idle timeout setting exists in the enterprise edition
            await expect(page.locator('#sessionIdleTimeoutInMinutes')).toBeVisible();
        },
    );

    /**
     * @objective Verify the "Session Idle Timeout (minutes)" setting saves in the UI and in the server configuration.
     */
    test('Session Lengths settings should save successfully', {tag: tags}, async ({pw}) => {
        const {adminClient, adminUser} = await pw.initSetup();
        await adminClient.patchConfig({
            ServiceSettings: {ExtendSessionLengthWithActivity: true, SessionIdleTimeoutInMinutes: 43200},
        });
        const {page} = await pw.testBrowser.login(adminUser);
        await page.goto('/admin_console/environment/session_lengths');

        // # Turn off session extension and change the idle timeout
        await page.locator('#extendSessionLengthWithActivityfalse').check();
        const idleTimeout = page.locator('#sessionIdleTimeoutInMinutes');
        await expect(idleTimeout).toHaveValue('43200');
        await idleTimeout.fill('43201');
        await saveConsoleSettings(page);

        // * Verify the value is kept in the UI
        await expect(idleTimeout).toHaveValue('43201');

        // * Verify the value is saved in the server configuration
        const config = await adminClient.getConfig();
        expect(config.ServiceSettings.SessionIdleTimeoutInMinutes).toBe(43201);
    });

    /**
     * @objective Verify the help text of each session length setting matches the selected extension mode.
     */
    test('should match help text', {tag: tags}, async ({pw}) => {
        const {adminUser} = await pw.initSetup();
        const {page} = await pw.testBrowser.login(adminUser);
        await page.goto('/admin_console/environment/session_lengths');

        // # Turn off session extension
        await page.locator('#extendSessionLengthWithActivityfalse').check();

        // * Verify every setting shows its "false" help text
        for (const [key, value] of Object.entries(helpText)) {
            await expect(page.getByTestId(key)).toBeVisible();
            await expect(page.getByTestId(`${key}help-text`)).toHaveText(value.false);
        }

        // # Turn on session extension
        await page.locator('#extendSessionLengthWithActivitytrue').check();

        // * Verify every setting shows its "true" help text, and the idle timeout is hidden
        for (const [key, value] of Object.entries(helpText)) {
            if (value.true) {
                await expect(page.getByTestId(key)).toBeVisible();
                await expect(page.getByTestId(`${key}help-text`)).toHaveText(value.true);
            } else {
                await expect(page.getByTestId(key)).toHaveCount(0);
            }
        }
    });
});
