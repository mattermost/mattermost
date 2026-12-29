// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import {expect, test} from '@mattermost/playwright-lib';
import type {ChannelsPage} from '@mattermost/playwright-lib';

import {categoryChannelLinks, categoryHeaderButton} from './sidebar_helpers';

async function setNumberOfDirectMessagesShown(channelsPage: ChannelsPage, option: string) {
    const settingsModal = await channelsPage.openSettings();
    const sidebarSettings = await settingsModal.openSidebarTab();

    await sidebarSettings.limitVisibleDMsEditButton.click();
    await sidebarSettings.container.locator('#limitVisibleGMsDMs').click();
    await channelsPage.page.getByRole('option', {name: option, exact: true}).click();
    await sidebarSettings.container.getByRole('button', {name: 'Save', exact: true}).click();
    await settingsModal.closeButton.click();
}

/**
 * @objective Verify the number of direct messages shown in the sidebar follows the Sidebar setting (default 40, or a
 * custom limit).
 */
test('MM-T2003 Number of direct messages to show', {tag: '@channel_sidebar'}, async ({pw}) => {
    test.setTimeout(10 * 60 * 1000);

    const {adminClient, team, user} = await pw.initSetup();
    await adminClient.updateUserRoles(user.id, 'system_user system_admin');

    const {channelsPage} = await pw.testBrowser.login(user);
    await channelsPage.goto(team.name, 'town-square');
    await channelsPage.toBeVisible();

    const dmLinks = categoryChannelLinks(channelsPage, 'DIRECT MESSAGES');
    const dmHeader = categoryHeaderButton(channelsPage, 'DIRECT MESSAGES');

    // # Collapse the DM category so that all unread DMs can be checked quickly without the sidebar scrolling
    await dmHeader.click();
    await expect(dmHeader).toHaveAttribute('aria-expanded', 'false');

    // # Create 41 DMs (one over the max displayable read limit), reading each one as it arrives
    for (let i = 0; i < 41; i++) {
        const otherUser = await pw.createNewUserProfile(adminClient);
        const dmChannel = await adminClient.createDirectChannel([user.id, otherUser.id]);
        await adminClient.createPost({channel_id: dmChannel.id, user_id: otherUser.id, message: `Message ${i}`});

        // * Verify the DM count is correct: only the new unread DM and the previously read one are shown
        await expect(dmLinks).toHaveCount(Math.min(i + 1, 2));

        // # Click on the new DM channel to mark it read
        await channelsPage.sidebarLeft.goToItem(dmChannel.name);
    }

    // # Expand the DM category
    await dmHeader.click();
    await expect(dmHeader).toHaveAttribute('aria-expanded', 'true');

    // * Verify there are 40 DMs shown in the sidebar
    await expect(dmLinks).toHaveCount(40);

    // # Go to Sidebar Settings
    const settingsModal = await channelsPage.openSettings();
    const sidebarSettings = await settingsModal.openSidebarTab();

    // * Verify the default setting for DMs shown is 40
    await expect(sidebarSettings.container.locator('#limitVisibleGMsDMsDesc')).toContainText('40');
    await settingsModal.closeButton.click();

    // # Change the value to 10
    await setNumberOfDirectMessagesShown(channelsPage, '10');

    // * Verify there are 10 DMs shown in the sidebar
    await expect(dmLinks).toHaveCount(10);
});
