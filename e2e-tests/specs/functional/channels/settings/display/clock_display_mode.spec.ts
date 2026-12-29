// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import type {Locator} from '@playwright/test';
import dayjs from 'dayjs';

import type {ChannelsPage, PlaywrightExtended} from '@mattermost/playwright-lib';
import {expect, test} from '@mattermost/playwright-lib';

import {openDisplaySettings} from './helpers';

const TIME_12_HOUR = 'h:mm A';
const TIME_24_HOUR = 'HH:mm';

const mainMessage = 'Test for clock display mode';
const replyMessage1 = 'Reply 1 for clock display mode';
const replyMessage2 = 'Reply 2 for clock display mode';

async function setClockDisplay(channelsPage: ChannelsPage, format: '12' | '24') {
    // # Open Settings > Display > Clock Display
    const {modal, display} = await openDisplaySettings(channelsPage);
    await display.clockDisplayEditButton.scrollIntoViewIfNeeded();
    await display.clockDisplayEditButton.click();
    await display.verifySectionIsExpanded('clockDisplay');

    // # Select the format and save
    const radio = display.container.getByRole('radio', {name: format === '12' ? /12-hour clock/ : /24-hour clock/});
    await radio.check({force: true});
    await expect(radio).toBeChecked();
    await display.container.getByRole('button', {name: 'Save', exact: true}).click();

    // * The description shows the new format
    await expect(display.container.locator('#clockDesc')).toHaveText(
        format === '12' ? '12-hour clock (example: 4:00 PM)' : '24-hour clock (example: 16:00)',
    );

    // # Close the Settings modal
    await modal.close();
}

// The RHS thread shows relative times ("now", "5 minutes ago"), so its clock format is read from the time tooltip,
// which also shows the seconds.
async function expectTooltipClockFormat(post: Locator, message: string, timeFormat: string) {
    await expect(post.locator('.post-message__text').first()).toHaveText(message);
    const time = post.locator('time').first();
    await expect(time).toHaveAttribute('datetime', /.+/);
    const datetime = (await time.getAttribute('datetime')) as string;
    const expected = dayjs(datetime).format(timeFormat.replace('mm', 'mm:ss'));
    await time.hover();
    await expect(post.page().getByRole('tooltip').last()).toContainText(expected.replace(/\u202f|\u00a0/g, ' '));
}

async function expectClockFormat(post: Locator, message: string, timeFormat: string) {
    await expect(post.locator('.post-message__text').first()).toHaveText(message);
    const time = post.locator('time').first();
    await expect(time).toHaveAttribute('datetime', /.+/);
    const datetime = (await time.getAttribute('datetime')) as string;
    const expected = dayjs(datetime).format(timeFormat);
    await expect.poll(async () => ((await time.textContent()) ?? '').replace(/[\u00a0\u202f]/g, ' ')).toBe(expected);
}

async function setup(pw: PlaywrightExtended) {
    const {team, user, userClient, adminClient, adminUser} = await pw.initSetup();
    const {channelsPage, page} = await pw.testBrowser.login(user);
    await channelsPage.goto(team.name, 'off-topic');
    await channelsPage.toBeVisible();
    await channelsPage.postMessage(mainMessage);

    // # Post two consecutive replies to the main message
    const rootPost = await channelsPage.getLastPost();
    const rootId = await rootPost.getId();
    const channel = await userClient.getChannelByName(team.id, 'off-topic');
    for (const message of [replyMessage1, replyMessage2]) {
        await userClient.createPost({channel_id: channel.id, message, root_id: rootId} as any);
    }

    // # Open the thread in the RHS
    await rootPost.reply();
    await channelsPage.sidebarRight.toBeVisible();
    await expect(channelsPage.sidebarRight.container.getByTestId('rhsPostView')).toHaveCount(3);

    return {team, user, adminClient, adminUser, channel, channelsPage, page};
}

async function verifyThread(channelsPage: ChannelsPage, timeFormat: string) {
    const center = channelsPage.centerView.container.getByTestId('postView').filter({hasText: mainMessage});
    const rhsPosts = channelsPage.sidebarRight.container.getByTestId('rhsPostView');

    // * The main message in the center channel uses the format
    await expectClockFormat(center.last(), mainMessage, timeFormat);

    // * The main message and both replies in the RHS use the format
    await expectTooltipClockFormat(rhsPosts.filter({hasText: mainMessage}), mainMessage, timeFormat);
    await expectTooltipClockFormat(rhsPosts.filter({hasText: replyMessage1}), replyMessage1, timeFormat);
    await expectTooltipClockFormat(rhsPosts.filter({hasText: replyMessage2}), replyMessage2, timeFormat);
}

/**
 * @objective Verify switching the clock display to 12-hour formats timestamps in the center channel and RHS.
 */
test('MM-T2098 Clock display mode setting to "12-hour clock"', {tag: '@account_setting'}, async ({pw}) => {
    const {channelsPage} = await setup(pw);

    // # Set clock display to 12-hour
    await setClockDisplay(channelsPage, '12');

    // * Timestamps are 12-hour
    await verifyThread(channelsPage, TIME_12_HOUR);
});

/**
 * @objective Verify switching the clock display from 12-hour to 24-hour formats timestamps in the center channel and RHS.
 */
test('MM-T2096_1 Clock Display - Can switch from 12-hr to 24-hr', {tag: '@account_setting'}, async ({pw}) => {
    const {channelsPage} = await setup(pw);

    // # Set clock display to 12-hour, then 24-hour
    await setClockDisplay(channelsPage, '12');
    await setClockDisplay(channelsPage, '24');

    // * Timestamps are 24-hour
    await verifyThread(channelsPage, TIME_24_HOUR);
});

test.describe('24-hour clock after 1pm', () => {
    test.use({timezoneId: 'UTC'});

    /**
     * @objective Verify a message posted after 1pm is shown in 24-hour format (14:37) when 24-hour clock is selected.
     */
    test('MM-T2096_2 Clock Display - 24-hr - post message after 1pm', {tag: '@account_setting'}, async ({pw}) => {
        const {team, adminClient, channelsPage} = await setup(pw);

        // # Set clock display to 24-hour
        await setClockDisplay(channelsPage, '24');

        // # Post a message dated Jan 5, 2:37pm next year
        const nextYear = new Date().getFullYear() + 1;
        const createAt = Date.UTC(nextYear, 0, 5, 14, 37);
        const channel = await adminClient.getChannelByName(team.id, 'off-topic');
        await adminClient.createPost({
            channel_id: channel.id,
            message: 'Hello from Jan 5, 2:37pm',
            create_at: createAt,
        } as any);

        // * The message shows a 24-hour timestamp
        const lastPost = await channelsPage.getLastPost();
        await expect(lastPost.container).toContainText('Hello from Jan 5, 2:37pm');
        const time = lastPost.container.locator('time').first();
        await expect(time).toContainText('14:37');
        await expect(time).toHaveAttribute('datetime', `${nextYear}-01-05T14:37:00.000`);
    });
});
