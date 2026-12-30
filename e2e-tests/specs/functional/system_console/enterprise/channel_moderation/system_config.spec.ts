// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import {expect, moderatedPermissionCheckboxIds, test} from '@mattermost/playwright-lib';

import {setupChannelModeration} from './helpers';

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
            const {systemConsolePage: adminConsole} = await pw.testBrowser.login(adminUser);

            // # Go to the channel configuration page of the test channel
            await adminConsole.channelDetail.visit(channel.name);

            // # Check all the boxes currently unchecked
            await adminConsole.channelDetail.moderation.enableAllModeratedPermissions();
            await adminConsole.channelDetail.saveConfigForChannel(channel.display_name);

            // * All checkboxes are checked
            for (const id of moderatedPermissionCheckboxIds) {
                await expect(adminConsole.channelDetail.moderation.permission(id)).toBeChecked();
            }

            // # Uncheck all the boxes and save
            await adminConsole.channelDetail.moderation.disableAllModeratedPermissions();
            await adminConsole.channelDetail.saveConfigForChannel(channel.display_name);

            for (const id of moderatedPermissionCheckboxIds) {
                // * All checkboxes are unchecked
                await expect(adminConsole.channelDetail.moderation.permission(id)).not.toBeChecked();

                if (id.includes('use_channel_mentions')) {
                    // * Channel mentions are disabled because Create Posts is off
                    await expect(adminConsole.channelDetail.moderation.permission(id)).toBeDisabled();
                } else {
                    // * All other checkboxes are still enabled
                    await expect(adminConsole.channelDetail.moderation.permission(id)).toBeEnabled();
                }
            }
        } finally {
            await restore();
        }
    },
);
