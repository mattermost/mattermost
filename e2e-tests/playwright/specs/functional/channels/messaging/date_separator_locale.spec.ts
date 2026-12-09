// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import {expect, test} from '@mattermost/playwright-lib';

const DAY = 24 * 60 * 60 * 1000;

/**
 * @objective Verify date separators follow the user's locale, including after an unsupported timezone is set.
 */
test('MM-21482 Date separators translate with the user locale', {tag: '@messaging'}, async ({pw}) => {
    const {adminClient, adminUser, team, user} = await pw.initSetup();
    if (!adminUser) {
        throw new Error('Admin user was not available');
    }
    const channel = await adminClient.createPublicChannel(team.id, 'Date Locale');
    await adminClient.addToTeam(team.id, adminUser.id);
    await adminClient.addToChannel(adminUser.id, channel.id);
    await adminClient.addToChannel(user.id, channel.id);

    // # Pin the viewer to English and UTC, then post across several dates
    await adminClient.patchUser({
        id: user.id,
        locale: 'en',
        timezone: {automaticTimezone: '', manualTimezone: 'UTC', useAutomaticTimezone: 'false'},
    });
    await adminClient.createPost({
        channel_id: channel.id,
        message: 'Hello from Jan 5, 2019 12:30pm',
        user_id: adminUser.id,
        create_at: Date.UTC(2019, 0, 5, 12, 30),
    });
    await adminClient.createPost({
        channel_id: channel.id,
        message: 'Hello from 4 days ago',
        user_id: adminUser.id,
        create_at: Date.now() - 4 * DAY,
    });
    await adminClient.createPost({
        channel_id: channel.id,
        message: 'Hello from yesterday',
        user_id: adminUser.id,
        create_at: Date.now() - DAY,
    });

    const {channelsPage, page} = await pw.testBrowser.login(user);
    await channelsPage.goto(team.name, channel.name);
    await channelsPage.toBeVisible();
    await channelsPage.postMessage('Hello from today');
    await page.reload();
    await channelsPage.toBeVisible();

    const separators = channelsPage.centerView.container.getByTestId('basicSeparator');

    // * Verify the English separators. Dates other than today and yesterday use a formatted date.
    await expect(separators).toHaveCount(4);
    await expect(separators.nth(0)).toHaveText(/January (05|06), 2019/);
    await expect(separators.nth(1)).not.toHaveText(/^(Today|Yesterday)$/);
    await expect(separators.nth(2)).toHaveText('Yesterday');
    await expect(separators.nth(3)).toHaveText('Today');

    // # Switch the locale to Spanish
    await adminClient.patchUser({id: user.id, locale: 'es'});
    await page.reload();
    await channelsPage.toBeVisible();

    // * Verify the separators are in Spanish
    await expect(separators.nth(0)).toHaveText(/(04|05|06) de enero de 2019/);
    await expect(separators.nth(1)).not.toHaveText(/^(Hoy|Ayer)$/);
    await expect(separators.nth(2)).toHaveText('Ayer');
    await expect(separators.nth(3)).toHaveText('Hoy');

    // # Set a timezone react-intl does not support
    await adminClient.patchUser({
        id: user.id,
        timezone: {automaticTimezone: '', manualTimezone: 'NZ-CHAT', useAutomaticTimezone: 'false'},
    });
    await page.reload();
    await channelsPage.toBeVisible();

    // * Verify the January separator still renders in Spanish
    await expect(separators.nth(0)).toHaveText(/(04|05|06) de enero de 2019/);
});
