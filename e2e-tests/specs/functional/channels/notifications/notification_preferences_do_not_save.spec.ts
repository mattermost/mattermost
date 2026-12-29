// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import {expect, test} from '@mattermost/playwright-lib';

/**
 * @objective Verify an unsaved change to the email notification preference is discarded when the Settings modal is closed.
 */
test(
    'MM-T555 Notification Preferences do not save when modal is closed without saving',
    {tag: '@notifications'},
    async ({pw}) => {
        const {team, user} = await pw.initSetup();
        const {channelsPage} = await pw.testBrowser.login(user);
        await channelsPage.goto(team.name, 'town-square');
        await channelsPage.toBeVisible();

        // # Open Settings > Notifications > Email and select "Never" without saving
        let settingsModal = await channelsPage.globalHeader.openSettings();
        let notificationsSettings = await settingsModal.openNotificationsTab();
        await notificationsSettings.emailEditButton.click();

        // * Email notifications are on "Immediately" by default
        const immediately = settingsModal.container.locator('#emailNotificationImmediately');
        const never = settingsModal.container.locator('#emailNotificationNever');
        await expect(immediately).toBeChecked();
        await expect(never).not.toBeChecked();

        // # Select "Never" (the radio input is visually hidden by the Compass radio)
        await never.check({force: true});
        await expect(never).toBeChecked();

        // # Close the modal without saving
        await settingsModal.close();

        // # Re-open the setting
        settingsModal = await channelsPage.globalHeader.openSettings();
        notificationsSettings = await settingsModal.openNotificationsTab();
        await notificationsSettings.emailEditButton.click();

        // * The unsaved change was discarded
        await expect(settingsModal.container.locator('#emailNotificationImmediately')).toBeChecked();
        await expect(settingsModal.container.locator('#emailNotificationNever')).not.toBeChecked();
    },
);
