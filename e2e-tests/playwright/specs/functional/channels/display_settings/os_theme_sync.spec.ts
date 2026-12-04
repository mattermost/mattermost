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

/**
 * @objective Apply the restored manual theme to all teams when explicitly requested while disabling sync.
 */
test('Applies a scope-only theme change when disabling sync', {tag: '@display_settings'}, async ({pw}) => {
    const {user, userClient, team, adminClient} = await pw.initSetup();
    const otherTeam = await adminClient.createTeam(await pw.random.team());
    await adminClient.addToTeam(otherTeam.id, user.id);
    const manual = '#d8eaff';
    await userClient.savePreferences(user.id, [
        {user_id: user.id, category: 'display_settings', name: 'sync_theme_with_os', value: 'true'},
        {
            user_id: user.id,
            category: 'theme',
            name: team.id,
            value: JSON.stringify({type: 'custom', centerChannelBg: manual}),
        },
    ]);

    // # Disable sync and change the scope without changing the restored palette.
    const {page, channelsPage} = await pw.testBrowser.login(user);
    await channelsPage.goto(team.name, 'town-square');
    await channelsPage.toBeVisible();
    const modal = await channelsPage.openSettings();
    const display = await modal.openDisplayTab();
    await display.themeEditButton.click();
    await display.container.getByLabel('Sync with OS appearance').uncheck();
    const allTeams = display.container.getByRole('checkbox', {name: /all my teams/});
    await expect(allTeams).not.toBeChecked();
    await allTeams.check();
    await display.container.getByRole('button', {name: 'Save', exact: true}).click();
    await expect(display.themeEditButton).toBeVisible();
    await modal.close();

    // * The other team now uses the same palette, and there is no stale team override.
    await channelsPage.goto(otherTeam.name, 'town-square');
    await channelsPage.toBeVisible();
    await expect(page.locator(':root')).toHaveCSS('--center-channel-bg', manual);
    const prefs = await userClient.getUserPreferences(user.id);
    expect(prefs.filter((pref) => pref.category === 'theme').map((pref) => pref.name)).toEqual(['']);
});
