// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import {expect, test} from '@mattermost/playwright-lib';

/**
 * @objective Follow this device's OS appearance without losing an existing team-specific theme.
 */
test('Follows OS appearance and restores the manual team theme', {tag: '@display_settings'}, async ({pw}) => {
    test.slow();
    const {user, userClient, team} = await pw.initSetup();
    const light = '#fbf7f0';
    const indigoBackground = '#111827';
    const manual = '#d8eaff';
    await userClient.savePreferences(
        user.id,
        [
            {category: 'theme', name: '', color: light},
            {category: 'theme', name: team.id, color: manual},
        ].map(({category, name, color}) => ({
            user_id: user.id,
            category,
            name,
            value: JSON.stringify({type: 'custom', centerChannelBg: color}),
        })),
    );

    const {page, channelsPage} = await pw.testBrowser.login(user);
    await page.emulateMedia({colorScheme: 'dark'});
    await channelsPage.goto(team.name, 'town-square');
    await channelsPage.toBeVisible();
    const root = page.locator(':root');
    await expect(root).toHaveCSS('--center-channel-bg', manual);

    async function setSync(enabled: boolean) {
        const modal = await channelsPage.openSettings();
        const display = await modal.openDisplayTab();
        await display.themeEditButton.click();
        await display.container.getByLabel('Sync with OS appearance').setChecked(enabled);
        if (enabled) {
            const picker = display.container.getByRole('group', {name: 'Choose a dark theme'});
            await expect(picker.getByRole('button', {name: 'Onyx'})).toHaveAttribute('aria-pressed', 'true');
            await picker.getByRole('button', {name: 'Indigo'}).click();
        }
        await display.container.getByRole('button', {name: 'Save', exact: true}).click();
        await expect(display.themeEditButton).toBeVisible();
        await modal.close();
    }

    // # Enable sync on a dark device, then open the same account on a light device.
    await setSync(true);
    await expect(root).toHaveCSS('--center-channel-bg', indigoBackground);
    const otherDevice = await pw.testBrowser.login(user);
    await otherDevice.page.emulateMedia({colorScheme: 'light'});
    await otherDevice.channelsPage.goto(team.name, 'town-square');
    await otherDevice.channelsPage.toBeVisible();
    const otherRoot = otherDevice.page.locator(':root');
    await expect(otherRoot).toHaveCSS('--center-channel-bg', light);

    // * A device change updates its own theme without changing the other device's theme.
    await page.emulateMedia({colorScheme: 'light'});
    await expect(root).toHaveCSS('--center-channel-bg', light, {timeout: 1000});
    await page.emulateMedia({colorScheme: 'dark'});
    await expect(root).toHaveCSS('--center-channel-bg', indigoBackground, {timeout: 1000});
    await expect(otherRoot).toHaveCSS('--center-channel-bg', light);
    await page.reload();
    await channelsPage.toBeVisible();
    await expect(root).toHaveCSS('--center-channel-bg', indigoBackground);

    // * Disabling the account preference restores the saved team override on both devices.
    await setSync(false);
    await expect(root).toHaveCSS('--center-channel-bg', manual);
    await expect(otherRoot).toHaveCSS('--center-channel-bg', manual);
    await page.emulateMedia({colorScheme: 'light'});
    await page.reload();
    await channelsPage.toBeVisible();
    await expect(root).toHaveCSS('--center-channel-bg', manual);
});
