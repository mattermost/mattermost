// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import type {ChannelsPage, PlaywrightExtended} from '@mattermost/playwright-lib';
import {expect, test} from '@mattermost/playwright-lib';

import {openDisplaySettings} from './helpers';

const dates = [
    Date.UTC(2020, 0, 5, 4, 30), // Jan 5, 2020 04:30
    Date.UTC(2020, 0, 5, 12, 30), // Jan 5, 2020 12:30
    Date.UTC(2020, 0, 5, 20, 30), // Jan 5, 2020 20:30
    Date.UTC(2020, 0, 6, 0, 30), // Jan 6, 2020 00:30
];

// The browser's timezone, used by the "Automatic" timezone setting.
const browserTz = 'Asia/Tokyo';
const browserTzLabel = '(UTC+09:00) Osaka, Sapporo, Tokyo';
const hongKongLabel = '(UTC+08:00) Beijing, Chongqing, Hong Kong, Urumqi';
const hongKongTz = 'Asia/Hong_Kong';
const lisbonLabel = '(UTC) Dublin, Lisbon';
const lisbonTz = 'UTC';

test.use({timezoneId: browserTz});

function formatTime(date: number, timeZone: string, hour12: boolean) {
    const parts = new Intl.DateTimeFormat('en-US', {
        timeZone,
        hour: hour12 ? 'numeric' : '2-digit',
        minute: '2-digit',
        hourCycle: hour12 ? 'h12' : 'h23',
    })
        .format(date)
        .replace(/[\u00a0\u202f]/g, ' ');
    return parts;
}

async function setup(pw: PlaywrightExtended) {
    const {adminClient, team, user, userClient} = await pw.initSetup();
    const channel = await adminClient.getChannelByName(team.id, 'off-topic');

    // # Post messages from the past, and one from now
    for (const [index, createAt] of dates.entries()) {
        await adminClient.createPost({
            channel_id: channel.id,
            message: `Hello from ${index}`,
            create_at: createAt,
        } as any);
    }

    const {channelsPage, page} = await pw.testBrowser.login(user);
    await channelsPage.goto(team.name, 'off-topic');
    await channelsPage.toBeVisible();
    await channelsPage.postMessage('Hello from now');

    return {user, userClient, channelsPage, page};
}

async function openTimezoneSection(channelsPage: ChannelsPage) {
    const {modal, display} = await openDisplaySettings(channelsPage);
    await display.timezoneEditButton.scrollIntoViewIfNeeded();
    await display.timezoneEditButton.click();
    await display.verifySectionIsExpanded('timezone');
    return {modal, display};
}

async function setTimezone(channelsPage: ChannelsPage, mode: {automatic: true} | {automatic: false; label: string}) {
    const {modal, display} = await openTimezoneSection(channelsPage);
    const automatic = display.container.locator('#automaticTimezoneInput');
    const timezoneSelect = display.container.getByRole('combobox', {name: 'Timezone'});

    // # Uncheck the automatic timezone checkbox
    await automatic.uncheck({force: true});
    await expect(automatic).not.toBeChecked();

    // * Changing the timezone is enabled
    await expect(timezoneSelect).toBeEnabled();

    if (mode.automatic) {
        // # Check the automatic timezone checkbox
        await automatic.check({force: true});
        await expect(automatic).toBeChecked();

        // * The timezone select is not offered while the timezone is automatic
        await expect(timezoneSelect).toHaveCount(0);
    } else {
        // # Type the new timezone and select it
        await timezoneSelect.fill(mode.label);
        await timezoneSelect.press('Enter');
    }

    // # Save
    await display.container.getByRole('button', {name: 'Save', exact: true}).click();

    // * The description shows the timezone
    const expectedLabel = mode.automatic ? browserTzLabel : mode.label;
    await expect(display.container.locator('#timezoneDesc')).toContainText(expectedLabel);

    // # Close the Settings modal
    await modal.close();
}

async function verifyPostTimes(channelsPage: ChannelsPage, timeZone: string) {
    for (const [index, date] of dates.entries()) {
        const post = channelsPage.centerView.container.getByTestId('postView').filter({hasText: `Hello from ${index}`});
        await expect
            .poll(async () =>
                ((await post.locator('time').first().textContent()) ?? '').replace(/[\u00a0\u202f]/g, ' '),
            )
            .toBe(formatTime(date, timeZone, true).replace(/^0/, ''));
    }
}

async function verifyPostTimes24(channelsPage: ChannelsPage, timeZone: string) {
    for (const [index, date] of dates.entries()) {
        const post = channelsPage.centerView.container.getByTestId('postView').filter({hasText: `Hello from ${index}`});
        await expect
            .poll(async () =>
                ((await post.locator('time').first().textContent()) ?? '').replace(/[\u00a0\u202f]/g, ' '),
            )
            .toBe(formatTime(date, timeZone, false));
    }
}

async function setClock24(
    userClient: Awaited<ReturnType<PlaywrightExtended['initSetup']>>['userClient'],
    userId: string,
    is24: boolean,
) {
    await userClient.savePreferences(userId, [
        {user_id: userId, category: 'display_settings', name: 'use_military_time', value: String(is24)},
    ]);
}

async function verifyBothClocks(
    channelsPage: ChannelsPage,
    userClient: Awaited<ReturnType<PlaywrightExtended['initSetup']>>['userClient'],
    userId: string,
    timeZone: string,
) {
    // # Save the clock display mode to 12-hour
    await setClock24(userClient, userId, false);

    // * Post times are timezone formatted 12-hour
    await verifyPostTimes(channelsPage, timeZone);

    // # Save the clock display mode to 24-hour
    await setClock24(userClient, userId, true);

    // * Post times are timezone formatted 24-hour
    await verifyPostTimes24(channelsPage, timeZone);
}

/**
 * @objective Verify automatic timezone formats post times in the browser's timezone, in both clock modes.
 */
test('MM-T301_1 Change timezone automatically', {tag: '@account_setting'}, async ({pw}) => {
    const {user, userClient, channelsPage} = await setup(pw);

    // # Reset to manual UTC
    await userClient.patchMe({
        timezone: {automaticTimezone: '', manualTimezone: 'UTC', useAutomaticTimezone: 'false'},
    } as any);
    await channelsPage.page.reload();
    await channelsPage.toBeVisible();

    // # Set timezone display to automatic
    await setTimezone(channelsPage, {automatic: true});

    // * Times use the browser timezone in both clock modes
    await verifyBothClocks(channelsPage, userClient, user.id, browserTz);
});

/**
 * @objective Verify a manually selected timezone formats post times accordingly, and invalid input leaves the timezone unchanged.
 */
test('MM-T301_2 Change timezone manually', {tag: '@account_setting'}, async ({pw}) => {
    const {user, userClient, channelsPage} = await setup(pw);

    for (const tz of [
        {label: hongKongLabel, expectedTz: hongKongTz},
        {label: lisbonLabel, expectedTz: lisbonTz},
    ]) {
        // # Reset to automatic
        await userClient.patchMe({
            timezone: {automaticTimezone: '', manualTimezone: '', useAutomaticTimezone: 'true'},
        } as any);
        await channelsPage.page.reload();
        await channelsPage.toBeVisible();

        // # Set the timezone manually
        await setTimezone(channelsPage, {automatic: false, label: tz.label});

        // * Times use the selected timezone in both clock modes
        await verifyBothClocks(channelsPage, userClient, user.id, tz.expectedTz);
    }

    // # Enter an invalid timezone
    const savedTimezone = (await userClient.getMe()).timezone?.manualTimezone;
    expect(savedTimezone).toBeTruthy();
    const {modal, display} = await openTimezoneSection(channelsPage);
    await display.container.locator('#automaticTimezoneInput').uncheck({force: true});
    const timezoneSelect = display.container.getByRole('combobox', {name: 'Timezone'});
    await expect(timezoneSelect).toBeEnabled();
    await timezoneSelect.fill('invalid');
    await display.container.getByRole('button', {name: 'Save', exact: true}).click();

    // * The timezone is unchanged
    const me = await userClient.getMe();
    expect(me.timezone?.manualTimezone).toBe(savedTimezone);
    await modal.close();
});
