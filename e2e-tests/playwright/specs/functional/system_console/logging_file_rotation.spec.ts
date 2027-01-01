// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import {expect, test} from '@mattermost/playwright-lib';

/**
 * @objective Verify the maximum log file size and age can be set from Environment > Logging, and that the server rejects a size below 1
 */
test(
    'sets the maximum log file size and age from the Logging page',
    {tag: ['@system_console', '@logging']},
    async ({pw}) => {
        const {adminUser, adminClient} = await pw.initSetup();
        const {LogSettings: original} = await adminClient.getConfig();

        try {
            // # Log in as a system admin and open Environment > Logging
            const {systemConsolePage} = await pw.testBrowser.login(adminUser);
            const page = systemConsolePage.page;
            await page.goto('/admin_console/environment/logging');

            const container = page.locator('#adminConsoleWrapper');
            const size = container.getByRole('spinbutton', {name: 'Maximum Log File Size (MB):'});
            const age = container.getByRole('spinbutton', {name: 'Maximum Log File Age (days):'});
            const save = page.getByRole('button', {name: 'Save'});

            // * Verify both settings show the server's values
            await expect(size).toHaveValue(String(original.FileMaxSizeMB));
            await expect(age).toHaveValue(String(original.FileMaxAgeDays));

            // * Verify the file help text no longer claims a fixed size or a restart
            const fileHelp = container.getByText(/logged events are written to the mattermost\.log file/);
            await expect(fileHelp).toContainText('mattermost-2017-03-31T15-04-05.000.log.gz');
            await expect(fileHelp).not.toContainText('100 MB');
            await expect(fileHelp).not.toContainText('restart');

            // # Save a size of 0
            await size.fill('0');
            await save.click();

            // * Verify the server rejects it and keeps the stored size
            await expect(page.getByText('LogSettings.FileMaxSizeMB must be a positive number.')).toBeVisible();
            expect((await adminClient.getConfig()).LogSettings.FileMaxSizeMB).toBe(original.FileMaxSizeMB);

            // # Save a valid size and age
            await size.fill('300');
            await age.fill('30');
            await save.click();

            // * Verify the server stores both
            await expect(save).toBeDisabled();
            const {LogSettings: saved} = await adminClient.getConfig();
            expect(saved.FileMaxSizeMB).toBe(300);
            expect(saved.FileMaxAgeDays).toBe(30);

            // * Verify the page shows the saved values after a reload
            await page.reload();
            await expect(size).toHaveValue('300');
            await expect(age).toHaveValue('30');
        } finally {
            await adminClient.patchConfig({
                LogSettings: {FileMaxSizeMB: original.FileMaxSizeMB, FileMaxAgeDays: original.FileMaxAgeDays},
            });
        }
    },
);
