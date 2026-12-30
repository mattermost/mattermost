// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import {expect, test} from '@mattermost/playwright-lib';

/**
 * @objective Verify the Database query timeout and max open connections can be edited and saved
 */
test('MM-T991 Database fields can be edited and saved', {tag: '@system_console'}, async ({pw}) => {
    const {adminUser, adminClient} = await pw.initSetup();
    const original = (await adminClient.getConfig()).SqlSettings;

    try {
        const {systemConsolePage} = await pw.testBrowser.login(adminUser);
        const {databaseSettings} = systemConsolePage;

        // # Open Environment > Database
        await databaseSettings.goto();

        // # Edit the query timeout and max open connections, then save
        await databaseSettings.queryTimeoutInput.fill('100');
        await databaseSettings.maxOpenConnsInput.fill('1000');
        await systemConsolePage.saveButton.click();

        // * Verify the values were saved
        await expect.poll(async () => (await adminClient.getConfig()).SqlSettings.QueryTimeout).toBe(100);
        expect((await adminClient.getConfig()).SqlSettings.MaxOpenConns).toBe(1000);
    } finally {
        await adminClient.patchConfig({
            SqlSettings: {QueryTimeout: original.QueryTimeout, MaxOpenConns: original.MaxOpenConns},
        });
    }
});

/**
 * @objective Verify the minimum hashtag length is saved when at least 2 and falls back to the default of 3 below that
 */
test('MM-T993 Minimum hashtag length at least 2', {tag: '@system_console'}, async ({pw}) => {
    const defaultHashtagLength = 3;
    const minimumHashtagLength = 2;

    const {adminUser, adminClient} = await pw.initSetup();
    const original = (await adminClient.getConfig()).ServiceSettings.MinimumHashtagLength;

    try {
        const {systemConsolePage} = await pw.testBrowser.login(adminUser);
        const {databaseSettings} = systemConsolePage;

        // # Open Environment > Database
        await databaseSettings.goto();

        for (const length of [4, 1, 2]) {
            // # Set the minimum hashtag length and save
            await databaseSettings.minimumHashtagLengthInput.fill(String(length));
            await systemConsolePage.saveButton.click();

            // * Verify the saved value, falling back to the default when below the minimum
            const expectedLength = length < minimumHashtagLength ? defaultHashtagLength : length;
            await expect
                .poll(async () => (await adminClient.getConfig()).ServiceSettings.MinimumHashtagLength)
                .toBe(expectedLength);
        }
    } finally {
        await adminClient.patchConfig({ServiceSettings: {MinimumHashtagLength: original}});
    }
});
