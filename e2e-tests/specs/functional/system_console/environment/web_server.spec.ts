// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import {getAsset} from '@/asset';
import {ChannelsPage, expect, test} from '@mattermost/playwright-lib';
import type {PlaywrightExtended} from '@mattermost/playwright-lib';

type WebserverMode = 'gzip' | 'uncompressed' | 'disabled';

/**
 * Runs the shared flow: pick a Web Server mode in the System Console (when `mode` is given), save it,
 * then upload a team icon and verify the icon image is served.
 */
async function verifyTeamIconWorksInMode(pw: PlaywrightExtended, mode?: {label: string; value: WebserverMode}) {
    const {adminUser, adminClient, team} = await pw.initSetup();
    const originalMode = (await adminClient.getConfig()).ServiceSettings.WebserverMode;

    try {
        const {page} = await pw.testBrowser.login(adminUser);

        // # Open Environment > Web Server
        await page.goto('/admin_console/environment/web_server');
        const modeDropdown = page.getByTestId('ServiceSettings.WebserverModedropdown');
        await expect(modeDropdown).toBeVisible();

        if (mode) {
            // # Pick the Web Server mode and save
            await modeDropdown.selectOption({label: mode.label});
            await page.getByTestId('saveSetting').click();

            // * Verify the mode was saved
            await expect
                .poll(async () => (await adminClient.getConfig()).ServiceSettings.WebserverMode)
                .toBe(mode.value);
        } else {
            // * Verify the default mode is gzip
            await expect(modeDropdown).toHaveValue('gzip');
        }

        // # Open the team settings modal from the team's town square
        const channelsPage = new ChannelsPage(page);
        await channelsPage.goto(team.name, 'town-square');
        await channelsPage.toBeVisible();
        const teamSettings = await channelsPage.openTeamSettings();

        // # Upload a team icon and save
        await teamSettings.infoSettings.uploadIcon(getAsset('mattermost-icon_128x128.png'));
        await teamSettings.save();

        // * Verify the settings were saved
        await teamSettings.verifySavedMessage();

        // # Close the modal
        await teamSettings.close();

        // * Verify the team icon image is displayed and its URL responds successfully with content
        const icon = page.locator(`#${team.name}TeamButton`).getByTestId('teamIconImage');
        await expect(icon).toBeVisible();
        const backgroundImage = await icon.evaluate((el) => getComputedStyle(el).backgroundImage);
        const url = backgroundImage.split('"')[1];
        expect(url).toBeTruthy();

        const response = await page.request.get(url);
        expect(response.status()).toBe(200);
        expect((await response.body()).length).toBeGreaterThan(0);
    } finally {
        await adminClient.patchConfig({ServiceSettings: {WebserverMode: originalMode}});
    }
}

/**
 * @objective Verify the default gzip Web Server mode serves the team icon image
 */
test('MM-T959 Web server mode - Webserver gzip', {tag: '@system_console'}, async ({pw}) => {
    // # Keep the default gzip mode, then upload a team icon
    // * Verify the icon is served
    await verifyTeamIconWorksInMode(pw);
});

/**
 * @objective Verify the Uncompressed Web Server mode serves the team icon image
 */
test('MM-T960 Web server mode - Webserver Uncompressed', {tag: '@system_console'}, async ({pw}) => {
    // # Switch to Uncompressed mode, then upload a team icon
    // * Verify the icon is served
    await verifyTeamIconWorksInMode(pw, {label: 'Uncompressed', value: 'uncompressed'});
});

/**
 * @objective Verify the Disabled Web Server mode still serves the team icon image
 */
test('MM-T961 Web server mode - Webserver Disabled', {tag: '@system_console'}, async ({pw}) => {
    // # Switch to Disabled mode, then upload a team icon
    // * Verify the icon is served
    await verifyTeamIconWorksInMode(pw, {label: 'Disabled', value: 'disabled'});
});

/**
 * @objective Verify the Web Server mode can be set back to gzip and persists across a reload
 */
test('Web server mode can be set back to gzip and persists', {tag: '@system_console'}, async ({pw}) => {
    const {adminUser, adminClient} = await pw.initSetup();
    const originalMode = (await adminClient.getConfig()).ServiceSettings.WebserverMode;

    try {
        // # Start from uncompressed mode
        await adminClient.patchConfig({ServiceSettings: {WebserverMode: 'uncompressed'}});
        const {page} = await pw.testBrowser.login(adminUser);
        await page.goto('/admin_console/environment/web_server');

        // # Select gzip and save
        const modeDropdown = page.getByTestId('ServiceSettings.WebserverModedropdown');
        await expect(modeDropdown).toHaveValue('uncompressed');
        await modeDropdown.selectOption('gzip');
        await page.getByTestId('saveSetting').click();

        // # Reload the page
        await expect.poll(async () => (await adminClient.getConfig()).ServiceSettings.WebserverMode).toBe('gzip');
        await page.reload();

        // * Verify gzip persisted in the UI and the config
        await expect(modeDropdown).toHaveValue('gzip');
        expect((await adminClient.getConfig()).ServiceSettings.WebserverMode).toBe('gzip');
    } finally {
        await adminClient.patchConfig({ServiceSettings: {WebserverMode: originalMode}});
    }
});

/**
 * @objective Verify purging all caches from Web Server settings leaves the console working after a reload
 */
test('MM-T963 Configuration - Purge caches', {tag: '@system_console'}, async ({pw}) => {
    const {adminUser} = await pw.initSetup();
    const {systemConsolePage, page} = await pw.testBrowser.login(adminUser);

    // # Open Environment > Web Server and purge all caches
    await page.goto('/admin_console/environment/web_server');
    await page.getByRole('button', {name: 'Purge All Caches'}).click();

    // # Reload the page
    await page.reload();

    // * Verify the console keeps working and shows the Web Server header
    await systemConsolePage.header.toHaveTitle('Web Server');
});
