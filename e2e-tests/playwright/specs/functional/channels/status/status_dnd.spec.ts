// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import type {Page} from '@playwright/test';

import {expect, test} from '@mattermost/playwright-lib';
import type {ChannelsPage, PlaywrightClient4} from '@mattermost/playwright-lib';

const predefinedEnds = ["Don't clear", '30 mins', '1 hour', '2 hours', 'Tomorrow'];

/**
 * @objective Verify each predefined Do Not Disturb end time sets the account status.
 */
test('MM-8497_1 predefined Do Not Disturb end times', {tag: '@status'}, async ({pw}) => {
    const {user, team, userClient} = await pw.initSetup();

    // # Open a channel and set each predefined Do Not Disturb end time
    const {channelsPage, page} = await pw.testBrowser.login(user);
    await channelsPage.goto(team.name, 'off-topic');
    await channelsPage.toBeVisible();

    for (const endTime of predefinedEnds) {
        await chooseDndEnd(channelsPage, endTime);

        // * The account button describes Do not disturb, then the user returns online
        await expectStatus(channelsPage, 'Do not disturb');
        await resetOnline(userClient, user.id, page, channelsPage);
    }
});

/**
 * @objective Verify a custom Do Not Disturb end accepts the suggested time, a date, a time, and both.
 */
test('MM-8497_2 custom Do Not Disturb end time', {tag: '@status'}, async ({pw}) => {
    const {user, team, userClient} = await pw.initSetup();

    // # Open a channel
    const {channelsPage, page} = await pw.testBrowser.login(user);
    await channelsPage.goto(team.name, 'off-topic');
    await channelsPage.toBeVisible();

    // # Accept the suggested custom end time once it has rounded to a future slot
    await openCustomDnd(channelsPage);
    await confirmCustomDnd(page);

    // * The account button describes Do not disturb
    await expectStatus(channelsPage, 'Do not disturb');
    await resetOnline(userClient, user.id, page, channelsPage);

    // # Pick tomorrow in the date picker and accept
    await openCustomDnd(channelsPage);
    await pickTomorrow(page);
    await confirmCustomDnd(page);
    await expectStatus(channelsPage, 'Do not disturb');
    await resetOnline(userClient, user.id, page, channelsPage);

    // # Pick the last offered time and accept
    await openCustomDnd(channelsPage);
    await pickLastTime(page);
    await confirmCustomDnd(page);
    await expectStatus(channelsPage, 'Do not disturb');
    await resetOnline(userClient, user.id, page, channelsPage);

    // # Pick tomorrow and the last offered time, then accept
    await openCustomDnd(channelsPage);
    await pickTomorrow(page);
    await pickLastTime(page);
    await confirmCustomDnd(page);
    await expectStatus(channelsPage, 'Do not disturb');
});

async function chooseDndEnd(channelsPage: ChannelsPage, name: string) {
    const menu = await channelsPage.openUserAccountMenu();
    await menu.dnd.hover();
    const pattern = name === 'Tomorrow' ? /^Tomorrow/ : name;
    await channelsPage.page.getByRole('menuitem', {name: pattern, exact: name !== 'Tomorrow'}).click();
}

async function openCustomDnd(channelsPage: ChannelsPage) {
    const menu = await channelsPage.openUserAccountMenu();
    await menu.dnd.hover();
    await channelsPage.page.getByRole('menuitem', {name: 'Choose date and time'}).click();
    await expect(channelsPage.page.locator('#dndCustomTimePickerModal')).toBeVisible();
}

async function confirmCustomDnd(page: Page) {
    await expect(page.locator('#dndCustomTimePickerModal time')).toHaveText(/:(00|30) /);
    await page.getByRole('button', {name: 'Disable Notifications'}).click();
}

async function pickTomorrow(page: Page) {
    await page.locator('.dateTime__date .date-time-input').click();
    const picker = page.locator('.date-picker__popper');
    await expect(picker).toBeVisible();
    const cells = picker.getByRole('gridcell');
    const count = await cells.count();
    for (let index = 0; index < count; index++) {
        if ((await cells.nth(index).getAttribute('aria-selected')) === 'true') {
            await cells.nth(index + 1).click();
            return;
        }
    }
    throw new Error('today is not selected in the date picker');
}

async function pickLastTime(page: Page) {
    await page.locator('#time_button').click();
    const timeMenu = page.locator('#expiryTimeMenu');
    await expect(timeMenu).toBeVisible();
    await timeMenu.getByRole('menuitemradio').last().click();
}

function expectStatus(channelsPage: ChannelsPage, label: string) {
    return expect(channelsPage.page.locator('#userAccountMenuButtonDescribedBy')).toHaveText(`Status is "${label}".`);
}

async function resetOnline(userClient: PlaywrightClient4, userId: string, page: Page, channelsPage: ChannelsPage) {
    await userClient.updateStatus({user_id: userId, status: 'online'});
    await page.reload();
    await channelsPage.toBeVisible();
    await expectStatus(channelsPage, 'Online');
}
