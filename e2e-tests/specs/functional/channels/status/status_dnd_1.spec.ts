// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import type {Locator, Page} from '@playwright/test';

import {expect, getDayPickerDayCell, goToDisplayedMonth, test, type ChannelsPage} from '@mattermost/playwright-lib';

const dndPredefinedTimes = [
    'userAccountMenu.dndSubMenuItem.doNotClear',
    'userAccountMenu.dndSubMenuItem.30Minutes',
    'userAccountMenu.dndSubMenuItem.1Hour',
    'userAccountMenu.dndSubMenuItem.2Hours',
    'userAccountMenu.dndSubMenuItem.tomorrow',
];

async function openDndStatusSubMenu(channelsPage: ChannelsPage) {
    // # Open the status menu and hover over Do Not Disturb
    const menu = await channelsPage.openUserAccountMenu();
    await menu.dnd.hover();
}

async function verifyDndUserStatus(page: Page) {
    await expect(page.locator('#userAccountMenuButtonDescribedBy')).toHaveText('Status is "Do not disturb".');
}

async function openCustomDndModal(page: Page, channelsPage: ChannelsPage) {
    await openDndStatusSubMenu(channelsPage);
    await page.getByRole('menuitem', {name: 'Choose date and time'}).click();

    const modal = page.getByRole('dialog', {name: 'Disable notifications until'});
    await expect(modal).toBeVisible();

    return modal;
}

async function pickTomorrow(page: Page, modal: Locator) {
    // # Open the date picker
    await modal.locator('.dateTime__date .date-time-input').click();

    // * The date picker overlay is visible
    const picker = page.locator('.rdp');
    await expect(picker).toBeVisible();

    // # Click on tomorrow's day
    const today = new Date();
    const tomorrow = new Date(today.getFullYear(), today.getMonth(), today.getDate() + 1);
    await goToDisplayedMonth(picker, tomorrow);
    await getDayPickerDayCell(picker, tomorrow.getDate()).click();
}

async function pickLastTime(page: Page, modal: Locator) {
    // # Open the time picker
    await modal.locator('.dateTime__time button[data-testid="time_button"]').click();

    // * The time picker menu is visible
    await expect(page.locator('[id="expiryTimeMenu"]')).toBeVisible();

    // # Click on the last time available in the list
    await page.locator('[id^="time_option_"]').last().click();
}

/**
 * @objective Verify a user can set Do Not Disturb with each predefined end time.
 */
test('Set status DND with predefined end times', {tag: '@timed_dnd'}, async ({pw}) => {
    const {adminClient, team, user} = await pw.initSetup();
    const {channelsPage, page} = await pw.testBrowser.login(user);
    await channelsPage.goto(team.name, 'town-square');
    await channelsPage.toBeVisible();

    // # Loop through all predefined end times and verify them
    for (const endTimeId of dndPredefinedTimes) {
        // # Open the status menu, hover over Do Not Disturb and click on the predefined end time
        await openDndStatusSubMenu(channelsPage);
        await page.locator(`[id="${endTimeId}"]`).click();

        // * The user status is set to DND
        await verifyDndUserStatus(page);

        // # Reset the user status to online to prevent the status modal, then reload
        await adminClient.updateStatus({user_id: user.id, status: 'online'});
        await page.reload();
        await channelsPage.toBeVisible();
    }
});

/**
 * @objective Verify a user can set Do Not Disturb with a custom end date, time, or both.
 */
test('Set status DND with custom end time', {tag: '@timed_dnd'}, async ({pw}) => {
    const {adminClient, team, user} = await pw.initSetup();
    const {channelsPage, page} = await pw.testBrowser.login(user);
    await channelsPage.goto(team.name, 'town-square');
    await channelsPage.toBeVisible();

    const variants = [
        {description: 'pre-filled date and time', pickDate: false, pickTime: false},
        {description: 'custom date only', pickDate: true, pickTime: false},
        {description: 'custom time only', pickDate: false, pickTime: true},
        {description: 'custom date and time', pickDate: true, pickTime: true},
    ];

    for (const [index, variant] of variants.entries()) {
        // # Open the custom end time modal (variant: ${variant.description})
        const modal = await openCustomDndModal(page, channelsPage);

        if (variant.pickDate) {
            await pickTomorrow(page, modal);
        }
        if (variant.pickTime) {
            await pickLastTime(page, modal);
        }

        // # Click "Disable Notifications"
        await modal.getByRole('button', {name: 'Disable Notifications'}).click();
        await expect(modal).not.toBeVisible();

        // * The user status is set to DND
        await verifyDndUserStatus(page);

        if (index < variants.length - 1) {
            // # Reset the user status to online to prevent the status modal, then reload
            await adminClient.updateStatus({user_id: user.id, status: 'online'});
            await page.reload();
            await channelsPage.toBeVisible();

            // * The reset has reached the app, so a late status event cannot replace the next Do Not Disturb
            await expect(page.locator('#userAccountMenuButtonDescribedBy')).toHaveText('Status is "Online".');
        }
    }
});
