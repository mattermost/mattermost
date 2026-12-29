// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import {expect, test} from '@mattermost/playwright-lib';

import {
    checkBoxes,
    disableAllChannelModeratedPermissions,
    enableAllChannelModeratedPermissions,
    saveConfigForChannel,
    setupChannelModeration,
    visitChannelConfigPage,
} from './helpers';

/**
 * @objective Verify all channel moderated permissions can be enabled and then disabled from the channel
 * configuration page, and that channel mentions get disabled once Create Posts is off.
 */
test(
    'Enable and Disable all channel moderated permissions',
    {tag: ['@system_console', '@channel_moderation']},
    async ({pw}) => {
        const {adminUser, channel, restore} = await setupChannelModeration(pw);

        try {
            const {page} = await pw.testBrowser.login(adminUser);

            // # Go to the channel configuration page of the test channel
            await visitChannelConfigPage(page, channel);

            // # Check all the boxes currently unchecked
            await enableAllChannelModeratedPermissions(page);
            await saveConfigForChannel(page, channel.display_name);

            // * All checkboxes are checked
            for (const id of checkBoxes) {
                await expect(page.getByTestId(id)).toBeChecked();
            }

            // # Uncheck all the boxes and save
            await disableAllChannelModeratedPermissions(page);
            await saveConfigForChannel(page, channel.display_name);

            for (const id of checkBoxes) {
                // * All checkboxes are unchecked
                await expect(page.getByTestId(id)).not.toBeChecked();

                if (id.includes('use_channel_mentions')) {
                    // * Channel mentions are disabled because Create Posts is off
                    await expect(page.getByTestId(id)).toBeDisabled();
                } else {
                    // * All other checkboxes are still enabled
                    await expect(page.getByTestId(id)).toBeEnabled();
                }
            }
        } finally {
            await restore();
        }
    },
);
