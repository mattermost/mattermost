// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import {expect, test} from '@mattermost/playwright-lib';

/**
 * @objective Follow OS appearance on first sign-in and keep the theme on screen at an explicit opt-out.
 */
test('New accounts follow the OS until they opt out', {tag: '@display_settings'}, async ({pw}) => {
    test.slow();
    const {adminClient} = await pw.getAdminClient();
    const user = await pw.createNewUserProfile(adminClient);
    const readSync = async () => {
        const prefs = await adminClient.getUserPreferences(user.id);
        return prefs.find((pref) => pref.category === 'display_settings' && pref.name === 'sync_theme_with_os')?.value;
    };
    // * The preference exists at creation, before the user has ever signed in.
    expect(await readSync()).toBe('true');

    const team = await pw.createNewTeam(adminClient);
    await adminClient.addToTeam(team.id, user.id);
    const openDarkDevice = async () => {
        const device = await pw.testBrowser.login(user);
        await device.page.emulateMedia({colorScheme: 'dark'});
        await device.channelsPage.goto(team.name, 'town-square');
        await device.channelsPage.toBeVisible();
        return device;
    };
    const {page, channelsPage} = await openDarkDevice();
    await expect(page.locator(':root')).toHaveCSS('--center-channel-bg', '#191b1f');

    // # Opt out on the dark device without changing either palette.
    const modal = await channelsPage.openSettings();
    const display = await modal.openDisplayTab();
    await display.themeEditButton.click();
    const sync = display.container.getByLabel('Sync with OS appearance');
    await expect(sync).toBeChecked();
    await sync.uncheck();

    // * The account has no theme of its own, so opting out keeps the one already on screen.
    await expect(page.locator(':root')).toHaveCSS('--center-channel-bg', '#191b1f');
    await display.container.getByRole('button', {name: 'Save', exact: true}).click();
    await expect(display.themeEditButton).toBeVisible();
    await modal.close();
    await expect(page.locator(':root')).toHaveCSS('--center-channel-bg', '#191b1f');
    await expect.poll(readSync).toBe('false');

    // * A second dark device uses that theme instead of turning sync on again.
    const otherDevice = await openDarkDevice();
    await expect(otherDevice.page.locator(':root')).toHaveCSS('--center-channel-bg', '#191b1f');
    expect(await readSync()).toBe('false');

    // * The theme no longer follows the OS, so a light device keeps it too.
    await otherDevice.page.emulateMedia({colorScheme: 'light'});
    await expect(otherDevice.page.locator(':root')).toHaveCSS('--center-channel-bg', '#191b1f');
});

/**
 * @objective Follow this device's OS appearance without losing an existing team-specific theme.
 */
test('Follows OS appearance and restores the manual team theme', {tag: '@display_settings'}, async ({pw}) => {
    test.slow();
    const {user, userClient, team} = await pw.initSetup();
    // # Simulate a pre-upgrade account: the new preference is absent, not explicitly false.
    await userClient.deletePreferences(user.id, [
        {user_id: user.id, category: 'display_settings', name: 'sync_theme_with_os', value: 'true'},
    ]);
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
 * @objective Finish an all-teams save when the user closes Settings while the request is in flight.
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
    const preferencesUrl = `**/api/v4/users/${user.id}/preferences`;
    let pauseReached!: () => void;
    const savePaused = new Promise<void>((resolve) => {
        pauseReached = resolve;
    });
    let releaseSave!: () => void;
    const saving = new Promise<void>((resolve) => {
        releaseSave = resolve;
    });
    await page.route(preferencesUrl, async (route) => {
        const request = route.request();
        if (
            request.method() === 'PUT' &&
            request
                .postDataJSON()
                .some(
                    (pref: {name: string; value: string}) =>
                        pref.name === 'sync_theme_with_os' && pref.value === 'false',
                )
        ) {
            pauseReached();
            await saving;
        }
        await route.continue();
    });
    try {
        await display.container.getByRole('button', {name: 'Save', exact: true}).click();
        await savePaused;
        await modal.close();
        await expect(page.getByRole('button', {name: 'Yes, Discard'})).not.toBeVisible();
    } finally {
        releaseSave();
    }

    // * Sync is off on the server and only the global theme remains.
    await expect
        .poll(async () => {
            const prefs = await userClient.getUserPreferences(user.id);
            return {
                sync: prefs.find((pref) => pref.category === 'display_settings' && pref.name === 'sync_theme_with_os')
                    ?.value,
                themeScopes: prefs.filter((pref) => pref.category === 'theme').map((pref) => pref.name),
            };
        })
        .toEqual({sync: 'false', themeScopes: ['']});
    await channelsPage.goto(otherTeam.name, 'town-square');
    await channelsPage.toBeVisible();
    await expect(page.locator(':root')).toHaveCSS('--center-channel-bg', manual);
});

/**
 * @objective Prompt before discarding a draft that becomes active again after another device enables sync.
 */
test('Keeps the discard prompt for a draft reactivated by a remote save', {tag: '@display_settings'}, async ({pw}) => {
    const {user, userClient, team} = await pw.initSetup();
    await userClient.savePreferences(user.id, [
        {user_id: user.id, category: 'display_settings', name: 'sync_theme_with_os', value: 'false'},
    ]);
    const {page, channelsPage} = await pw.testBrowser.login(user);
    await channelsPage.goto(team.name, 'town-square');
    await channelsPage.toBeVisible();
    const modal = await channelsPage.openSettings();
    const display = await modal.openDisplayTab();
    await display.themeEditButton.click();

    // # Draft a synced light theme, return to manual mode, then enable sync from another client.
    const sync = display.container.getByLabel('Sync with OS appearance');
    await sync.check();
    const quartz = display.container
        .getByRole('group', {name: 'Choose a light theme'})
        .getByRole('button', {name: 'Quartz'});
    await quartz.click();
    await sync.uncheck();
    await userClient.savePreferences(user.id, [
        {user_id: user.id, category: 'display_settings', name: 'sync_theme_with_os', value: 'true'},
    ]);

    // * The draft is active again, so closing the editor must ask before discarding it.
    await expect(quartz).toHaveAttribute('aria-pressed', 'true');
    await modal.closeButton.click();
    const discard = page.getByRole('button', {name: 'Yes, Discard'});
    await expect(discard).toBeVisible();
    await discard.click();
    await expect(modal.container).not.toBeVisible();
});

/**
 * @objective Refresh the manual preview when another device changes the team theme before sync is disabled.
 */
test('Updates the team theme preview while disabling sync', {tag: '@display_settings'}, async ({pw}) => {
    const {user, userClient, team} = await pw.initSetup();
    const setTeamTheme = (type: string) =>
        userClient.savePreferences(user.id, [
            {user_id: user.id, category: 'theme', name: team.id, value: JSON.stringify({type})},
        ]);
    await setTeamTheme('Sapphire');
    const {page, channelsPage} = await pw.testBrowser.login(user);
    await page.emulateMedia({colorScheme: 'dark'});
    await channelsPage.goto(team.name, 'town-square');
    await channelsPage.toBeVisible();
    const root = page.locator(':root');
    await expect(root).toHaveCSS('--center-channel-bg', '#191b1f');

    // # Preview manual mode without saving, then change the team preference from another client.
    const modal = await channelsPage.openSettings();
    const display = await modal.openDisplayTab();
    await display.themeEditButton.click();
    await display.container.getByLabel('Sync with OS appearance').uncheck();
    await expect(display.container.getByRole('button', {name: 'Sapphire', pressed: true})).toBeVisible();
    await setTeamTheme('Indigo');

    // * The page and picker agree, and cancel still restores the committed synced appearance.
    await expect(display.container.getByRole('button', {name: 'Indigo', pressed: true})).toBeVisible();
    await expect(root).toHaveCSS('--center-channel-bg', '#111827');
    await modal.closeButton.click();
    await page.getByRole('button', {name: 'Yes, Discard'}).click();
    await expect(modal.container).not.toBeVisible();
    await expect(root).toHaveCSS('--center-channel-bg', '#191b1f');
});
