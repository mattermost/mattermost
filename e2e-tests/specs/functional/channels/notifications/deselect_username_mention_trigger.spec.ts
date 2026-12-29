// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import {expect, test} from '@mattermost/playwright-lib';

/**
 * @objective Verify a user who deselected the username trigger still gets a mention badge when added to a private channel.
 */
test(
    'MM-T546 Words that trigger mentions - Deselect username, still get mention when added to private channel',
    {tag: '@notifications'},
    async ({pw}) => {
        const {adminClient, team, user} = await pw.initSetup();

        // # As the user, open "Keywords that trigger notifications"
        const {channelsPage} = await pw.testBrowser.login(user);
        await channelsPage.goto(team.name, 'town-square');
        await channelsPage.toBeVisible();
        const settingsModal = await channelsPage.globalHeader.openSettings();
        const notificationsSettings = await settingsModal.openNotificationsTab();
        await notificationsSettings.keywordsTriggerNotificationsEditButton.click();

        // * The non case-sensitive username trigger is not checked
        await expect(
            settingsModal.container.getByRole('checkbox', {
                name: `Your non case-sensitive username "${user.username}"`,
            }),
        ).not.toBeChecked();

        // # Save then close the modal
        await notificationsSettings.save();
        await settingsModal.close();

        // # As the system admin, create a private channel and add the user to it
        const channel = await adminClient.createChannel(
            pw.random.channel({
                teamId: team.id,
                name: 'private-channel',
                displayName: 'Private Channel',
                type: 'P',
                unique: true,
            }),
        );
        await adminClient.addToChannel(user.id, channel.id);

        // * The channel appears in the sidebar with the user's unread mention badge set to 1
        const item = channelsPage.sidebarLeft.item(channel.name);
        await expect(item).toBeVisible();
        await expect(item).toContainText(channel.display_name);
        await expect(channelsPage.sidebarLeft.unreadMentionsBadge(channel.name)).toHaveText('1');
    },
);
