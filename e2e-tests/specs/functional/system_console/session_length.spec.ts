// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import type {Locator} from '@playwright/test';

import {expect, restoreConfigSectionsAfterEach, test} from '@mattermost/playwright-lib';
import type {PlaywrightExtended, SystemConsolePage} from '@mattermost/playwright-lib';

type SessionLengthsPage = SystemConsolePage['sessionLengths'];

type ServiceSettings = {
    ExtendSessionLengthWithActivity: boolean;
    SessionLengthWebInHours: number;
    SessionLengthMobileInHours: number;
    SessionLengthSSOInHours: number;
    SessionCacheInMinutes: number;
};

async function setup(pw: PlaywrightExtended) {
    const {adminClient, adminUser} = await pw.initSetup();

    // # Go to Environment > Session Lengths as the system admin
    const {systemConsolePage} = await pw.testBrowser.login(adminUser);
    const {sessionLengths} = systemConsolePage;
    await sessionLengths.goto();
    await expect(systemConsolePage.saveButton).toBeVisible();

    return {adminClient, sessionLengths, saveSettings: () => systemConsolePage.save()};
}

test.describe('Session Lengths - toggle and persistence', () => {
    restoreConfigSectionsAfterEach(['ServiceSettings']);

    /**
     * @objective Verify Extend session length with activity can be toggled, and the Session idle timeout
     * setting is not shown on Team Edition
     */
    test(
        'MM-T2574 "Extend session length with activity" radio toggles and hides idle timeout in team edition',
        {tag: ['@system_console']},
        async ({pw}) => {
            const {adminClient, sessionLengths} = await setup(pw);

            // The idle timeout is a licensed setting, covered on licensed servers by session_lengths.spec.ts
            const license = await adminClient.getClientLicenseOld();
            test.skip(license.IsLicensed === 'true', 'The idle timeout is only hidden on team edition');

            // * Verify the setting can be set to true
            await sessionLengths.extendWithActivityTrue.check();
            await expect(sessionLengths.extendWithActivityTrue).toBeChecked();

            // # Set it to false
            await sessionLengths.extendWithActivityFalse.check();

            // * Verify the Session idle timeout setting is not shown in team edition
            await expect(sessionLengths.idleTimeoutInput).toHaveCount(0);
        },
    );

    /**
     * @objective Verify Extend session length with activity saves through the UI and is stored in the server configuration
     */
    for (const value of [true, false]) {
        test(
            `MM-T2574 setting "Extend session length with activity" to ${value} saves in the UI and the server configuration`,
            {tag: ['@system_console']},
            async ({pw}) => {
                const {adminClient, sessionLengths, saveSettings} = await setup(pw);

                // # Start from the opposite value so setting the target is always a change
                await adminClient.patchConfig({ServiceSettings: {ExtendSessionLengthWithActivity: !value}});
                await sessionLengths.goto();
                await expect(sessionLengths.extendWithActivity(!value)).toBeChecked();

                // # Set the target value and save
                await sessionLengths.extendWithActivity(value).check();
                await saveSettings();

                // * Verify the UI and the server configuration
                await expect(sessionLengths.extendWithActivity(value)).toBeChecked();
                const config = await adminClient.getConfig();
                expect(config.ServiceSettings.ExtendSessionLengthWithActivity).toBe(value);
            },
        );
    }

    const numericSettings: Array<{
        name: string;
        locator: (sessionLengths: SessionLengthsPage) => Locator;
        key: keyof ServiceSettings;
        newValue: number;
    }> = [
        {
            name: 'Session Length AD/LDAP and Email (hours)',
            locator: (sessionLengths) => sessionLengths.webSessionLengthInput,
            key: 'SessionLengthWebInHours',
            newValue: 744,
        },
        {
            name: 'Session Length Mobile (hours)',
            locator: (sessionLengths) => sessionLengths.mobileSessionLengthInput,
            key: 'SessionLengthMobileInHours',
            newValue: 744,
        },
        {
            name: 'Session Length SSO (hours)',
            locator: (sessionLengths) => sessionLengths.ssoSessionLengthInput,
            key: 'SessionLengthSSOInHours',
            newValue: 744,
        },
        {
            name: 'Session Cache (minutes)',
            locator: (sessionLengths) => sessionLengths.sessionCacheInput,
            key: 'SessionCacheInMinutes',
            newValue: 11,
        },
    ];

    for (const setting of numericSettings) {
        /**
         * @objective Verify the session setting saves through the UI and is stored in the server configuration
         */
        test(
            `MM-T2574 setting "${setting.name}" saves in the UI and the server configuration`,
            {tag: ['@system_console']},
            async ({pw}) => {
                const {adminClient, sessionLengths, saveSettings} = await setup(pw);
                // # Set a new value and save
                const input = setting.locator(sessionLengths);
                await input.fill(String(setting.newValue));
                await saveSettings();

                // * Verify the UI and the server configuration
                await expect(input).toHaveValue(String(setting.newValue));
                const config = await adminClient.getConfig();
                expect(config.ServiceSettings[setting.key]).toBe(setting.newValue);
            },
        );
    }
});
