// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import type {ChannelsPage, PlaywrightExtended} from '@mattermost/playwright-lib';
import {expect, test} from '@mattermost/playwright-lib';

const statuses = [
    {
        text: 'Online',
        description: 'Status is "Online".',
        iconClass: 'userAccountMenu_onlineMenuItem_icon',
        badgeClass: 'userAccountMenu_statusBadge--online',
    },
    {
        text: 'Away',
        description: 'Status is "Away".',
        iconClass: 'userAccountMenu_awayMenuItem_icon',
        badgeClass: 'userAccountMenu_statusBadge--away',
    },
    {
        text: 'Do not disturb',
        description: 'Status is "Do not disturb".',
        iconClass: 'userAccountMenu_dndMenuItem_icon',
        badgeClass: 'userAccountMenu_statusBadge--do-not-disturb',
    },
    {
        text: 'Offline',
        description: 'Status is "Offline".',
        iconClass: 'userAccountMenu_offlineMenuItem_icon',
        badgeClass: 'userAccountMenu_statusBadge--offline',
    },
];

async function openOffTopic(pw: PlaywrightExtended) {
    const data = await pw.initSetup();
    const {channelsPage, page} = await pw.testBrowser.login(data.user);
    await channelsPage.goto(data.team.name, 'off-topic');
    await channelsPage.toBeVisible();
    await channelsPage.postMessage('hello');
    return {...data, channelsPage, page};
}

async function stepThroughStatuses(channelsPage: ChannelsPage) {
    for (const status of statuses) {
        // # Open the user menu and choose the status
        const menu = await channelsPage.openUserAccountMenu();
        if (status.text === 'Do not disturb') {
            await menu.dnd.hover();
            await channelsPage.page.getByRole('menuitem', {name: '30 mins'}).click();
        } else {
            await menu.container.getByRole('menuitemradio', {name: status.text}).click();
        }

        // * The status shown on the user's avatar button changes
        await expect(channelsPage.userAccountMenuButton).toHaveAccessibleDescription(status.description);
        await expect(channelsPage.userAccountMenuButton.locator(`.${status.badgeClass}`)).toHaveCount(1);
    }
}

/**
 * @objective Verify the user menu lists every availability status with its icon.
 */
test('MM-T2927_1 Should show all available statuses with their icons', {tag: '@status_menu'}, async ({pw}) => {
    const {channelsPage} = await openOffTopic(pw);

    // # Open the user menu
    const menu = await channelsPage.openUserAccountMenu();

    // * Every status is listed with an icon
    for (const status of statuses) {
        const item =
            status.text === 'Do not disturb'
                ? menu.dnd
                : menu.container.getByRole('menuitemradio', {name: status.text});
        await expect(item).toBeVisible();
        await expect(menu.container.locator(`.${status.iconClass}`)).toHaveCount(1);
    }
});

/**
 * @objective Verify selecting each status changes the user's active status.
 */
test(
    "MM-T2927_2 Should select each status, and have the user's active status change",
    {tag: '@status_menu'},
    async ({pw}) => {
        const {channelsPage} = await openOffTopic(pw);

        // * Every status gets set correctly
        await stepThroughStatuses(channelsPage);
    },
);

/**
 * @objective Verify status icons are visible and selectable in a dark theme.
 */
test('MM-T2927_3 Icons are visible in dark mode', {tag: '@status_menu'}, async ({pw}) => {
    const {user, userClient, team} = await pw.initSetup();

    // # Use a dark palette regardless of OS appearance
    await userClient.savePreferences(user.id, [
        {user_id: user.id, category: 'display_settings', name: 'sync_theme_with_os', value: 'false'},
        {user_id: user.id, category: 'theme', name: '', value: JSON.stringify({type: 'Onyx'})},
    ]);
    const {channelsPage, page} = await pw.testBrowser.login(user);
    await channelsPage.goto(team.name, 'off-topic');
    await channelsPage.toBeVisible();
    await expect(page.locator(':root')).toHaveCSS('--center-channel-bg', '#191b1f');

    // * Every status gets set correctly
    await stepThroughStatuses(channelsPage);
});

/**
 * @objective Verify the "Set custom status" menu item is clickable.
 */
test('MM-T2927_4 "Set a Custom Header Status" is clickable', {tag: '@status_menu'}, async ({pw}) => {
    const {channelsPage} = await openOffTopic(pw);

    // # Open the user menu
    const menu = await channelsPage.openUserAccountMenu();

    // * The custom status item shows a pointer cursor
    await expect(menu.setCustomStatus).toHaveCSS('cursor', 'pointer');
});

/**
 * @objective Verify the status menu still opens when custom statuses are disabled.
 */
test(
    'MM-T2927_5 When custom status is disabled, status menu is displayed when status icon is clicked',
    {tag: '@status_menu'},
    async ({pw}) => {
        const {adminClient, adminUser} = await pw.initSetup();
        const {channelsPage} = await pw.testBrowser.login(adminUser!);
        await channelsPage.goto();

        // # Disable custom statuses
        const config = await adminClient.getConfig();
        const original = config.TeamSettings.EnableCustomUserStatuses;
        await adminClient.patchConfig({TeamSettings: {EnableCustomUserStatuses: false}});

        try {
            await channelsPage.page.reload();
            await channelsPage.toBeVisible();

            // # Open the user menu
            const menu = await channelsPage.openUserAccountMenu();

            // * The menu is visible
            await expect(menu.container).toBeVisible();
        } finally {
            await adminClient.patchConfig({TeamSettings: {EnableCustomUserStatuses: original}});
        }
    },
);

/**
 * @objective Verify the profile menu header is clickable and opens Profile settings.
 */
test('MM-T4914 Profile menu header is clickable, opens Profile settings', {tag: '@status_menu'}, async ({pw}) => {
    const {channelsPage} = await openOffTopic(pw);

    // # Open the user menu
    const menu = await channelsPage.openUserAccountMenu();

    // * The header is clickable
    const header = menu.container.locator('li').first();
    await expect(header).toHaveCSS('cursor', 'pointer');

    // # Click the header
    await header.click();

    // * Profile settings opens
    await expect(channelsPage.profileModal.container).toBeVisible();
});
