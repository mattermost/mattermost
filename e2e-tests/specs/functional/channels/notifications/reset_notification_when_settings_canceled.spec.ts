// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import {expect, test} from '@mattermost/playwright-lib';

/**
 * @objective Verify the desktop notification sound selection is discarded when the setting is canceled.
 */
test(
    'MM-T5458 Notification sound modal selection should reset when settings canceled',
    {tag: '@notifications'},
    async ({pw}) => {
        const {team, user} = await pw.initSetup();
        const {channelsPage, page} = await pw.testBrowser.login(user);
        await channelsPage.goto(team.name, 'town-square');
        await channelsPage.toBeVisible();

        // # Open the Notifications tab of the Settings modal
        const settingsModal = await channelsPage.globalHeader.openSettings();
        const notificationsSettings = await settingsModal.openNotificationsTab();

        // # Edit the desktop notification sound and pick a different sound
        await notificationsSettings.desktopNotificationSoundEditButton.click();
        await settingsModal.container.locator('#messageNotificationSoundSelect').click();
        await page.getByText('Down', {exact: true}).click();

        // # Cancel the change
        await settingsModal.container.getByRole('button', {name: 'Cancel'}).click();

        // # Edit the desktop notification sound again
        await notificationsSettings.desktopNotificationSoundEditButton.click();

        // * The sound is still the default "Bing" because the change was canceled
        await expect(settingsModal.container.locator('#messageNotificationSoundSelect')).toContainText('Bing');

        await settingsModal.close();
    },
);
