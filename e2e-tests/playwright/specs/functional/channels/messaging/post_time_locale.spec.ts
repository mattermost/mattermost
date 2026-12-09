// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import {expect, test} from '@mattermost/playwright-lib';

test.use({timezoneId: 'UTC'});

const stamps = [
    Date.UTC(2020, 0, 5, 4, 30),
    Date.UTC(2020, 0, 5, 12, 30),
    Date.UTC(2020, 0, 5, 20, 30),
    Date.UTC(2020, 0, 6, 0, 30),
];

const cases = [
    {
        locale: 'en',
        sidebar: /channels/i,
        timezone: 'UTC',
        standard: ['4:30 AM', '12:30 PM', '8:30 PM', '12:30 AM'],
        military: ['04:30', '12:30', '20:30', '00:30'],
    },
    {
        locale: 'es',
        sidebar: /canales/i,
        timezone: 'UTC',
        standard: ['4:30 a. m.', '12:30 p. m.', '8:30 p. m.', '12:30 a. m.'],
        military: ['4:30', '12:30', '20:30', '0:30'],
    },
    {
        locale: 'en',
        sidebar: /channels/i,
        timezone: 'NZ-CHAT',
        standard: ['6:15 PM', '2:15 AM', '10:15 AM', '2:15 PM'],
        military: ['18:15', '02:15', '10:15', '14:15'],
    },
];

/**
 * @objective Verify post times follow the user's locale, 12-hour or 24-hour clock, and manual timezone, including an uncommon timezone.
 */
test('MM-T713 Post time should render correct format and locale', {tag: '@messaging'}, async ({pw}) => {
    test.setTimeout(180000);
    const {adminClient, user, userClient, team} = await pw.initSetup();
    const channel = await adminClient.createPublicChannel(team.id, `Times ${pw.random.id()}`);
    await adminClient.addToChannel(user.id, channel.id);

    // # Post messages at fixed UTC instants, then one from now
    for (let index = 0; index < stamps.length; index++) {
        await adminClient.createPost({
            channel_id: channel.id,
            message: `Hello from ${index}`,
            create_at: stamps[index],
        });
    }
    await userClient.createPost({channel_id: channel.id, message: 'Hello from now'});

    const {channelsPage, page} = await pw.testBrowser.login(user);
    await channelsPage.goto(team.name, 'off-topic');
    await channelsPage.toBeVisible();
    await channelsPage.sidebarLeft.goToItem(channel.name);
    await channelsPage.toBeVisible();

    for (const testCase of cases) {
        for (const military of [false, true]) {
            // # Set the clock, locale, and manual timezone, then reload
            await userClient.savePreferences(user.id, [
                {
                    user_id: user.id,
                    category: 'display_settings',
                    name: 'use_military_time',
                    value: military ? 'true' : 'false',
                },
            ]);
            await adminClient.patchUser({
                id: user.id,
                locale: testCase.locale,
                timezone: {automaticTimezone: '', manualTimezone: testCase.timezone, useAutomaticTimezone: 'false'},
            });
            await page.reload();
            await channelsPage.toBeVisible();

            // * The sidebar follows the locale
            await expect(page.getByText(testCase.sidebar).first()).toBeVisible();

            // * Each historical post shows the expected local time
            const expected = military ? testCase.military : testCase.standard;
            for (let index = 0; index < expected.length; index++) {
                const post = channelsPage.centerView.container
                    .getByTestId('postView')
                    .filter({hasText: `Hello from ${index}`});
                await expect
                    .poll(async () => normalizeTime(await post.locator('.post__time').innerText()))
                    .toBe(normalizeTime(expected[index]));
            }
        }
    }
});

function normalizeTime(value: string) {
    return value
        .replace(/[\u00a0\u202f]/g, ' ')
        .replace(/\s+/g, ' ')
        .trim();
}
