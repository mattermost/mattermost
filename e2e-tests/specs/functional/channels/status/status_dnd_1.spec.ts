// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import {expect, test, type ChannelsPage} from '@mattermost/playwright-lib';

const dndPredefinedTimes = ['doNotClear', '30Minutes', '1Hour', '2Hours', 'tomorrow'];

async function openDndStatusSubMenu(channelsPage: ChannelsPage) {
    // # Open the status menu and hover over Do Not Disturb
    const menu = await channelsPage.openUserAccountMenu();
    await menu.dnd.hover();
}

async function verifyDndUserStatus(channelsPage: ChannelsPage) {
    await expect(channelsPage.globalHeader.accountStatusDescription).toHaveText('Status is "Do not disturb".');
}

async function openCustomDndModal(channelsPage: ChannelsPage) {
    await openDndStatusSubMenu(channelsPage);
    await channelsPage.userAccountMenu.dndChooseDateAndTimeItem.click();

    const modal = channelsPage.dndModal;
    await modal.toBeVisible();

    return modal;
}

/**
 * @objective Verify a user can set Do Not Disturb with each predefined end time.
 */
test('Set status DND with predefined end times', {tag: '@timed_dnd'}, async ({pw}) => {
    const {adminClient, team, user} = await pw.initSetup();
    const {channelsPage} = await pw.testBrowser.login(user);
    await channelsPage.goto(team.name, 'town-square');
    await channelsPage.toBeVisible();

    // # Loop through all predefined end times and verify them
    for (const endTimeId of dndPredefinedTimes) {
        // # Open the status menu, hover over Do Not Disturb and click on the predefined end time
        await openDndStatusSubMenu(channelsPage);
        await channelsPage.userAccountMenu.dndSubMenuItem(endTimeId).click();

        // * The user status is set to DND
        await verifyDndUserStatus(channelsPage);

        // # Reset the user status to online to prevent the status modal, then reload
        await adminClient.updateStatus({user_id: user.id, status: 'online'});
        await channelsPage.reload();
        await channelsPage.toBeVisible();

        // * The reset has reached the app, so a late status event cannot replace the next Do Not Disturb
        await expect(channelsPage.globalHeader.accountStatusDescription).toHaveText('Status is "Online".');
    }
});

/**
 * @objective Verify a user can set Do Not Disturb with a custom end date, time, or both.
 */
test('Set status DND with custom end time', {tag: '@timed_dnd'}, async ({pw}) => {
    const {adminClient, team, user} = await pw.initSetup();
    const {channelsPage} = await pw.testBrowser.login(user);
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
        const modal = await openCustomDndModal(channelsPage);

        if (variant.pickDate) {
            await modal.pickTomorrow();
        }
        if (variant.pickTime) {
            await modal.pickLastTime();
        }

        // # Click "Disable Notifications"
        await modal.disableNotifications();

        // * The user status is set to DND
        await verifyDndUserStatus(channelsPage);

        if (index < variants.length - 1) {
            // # Reset the user status to online to prevent the status modal, then reload
            await adminClient.updateStatus({user_id: user.id, status: 'online'});
            await channelsPage.reload();
            await channelsPage.toBeVisible();

            // * The reset has reached the app, so a late status event cannot replace the next Do Not Disturb
            await expect(channelsPage.globalHeader.accountStatusDescription).toHaveText('Status is "Online".');
        }
    }
});
