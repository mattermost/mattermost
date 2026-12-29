// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import {test} from '@mattermost/playwright-lib';

/**
 * @objective Verify Town Square is not marked unread for existing users when a new user is added to the team
 * while join/leave messages are turned off.
 */
test(
    'MM-T439 Town Square is not marked as unread for existing users when a new user is added to the team',
    {tag: '@multi_team'},
    async ({pw}) => {
        const {adminClient, team, user} = await pw.initSetup();
        const channel = await adminClient.createPublicChannel(team.id, `Unread ${pw.random.id()}`);
        await adminClient.addToChannel(user.id, channel.id);
        const otherUser = await pw.createNewUserProfile(adminClient);

        const {channelsPage} = await pw.testBrowser.login(user);
        await channelsPage.goto(team.name, channel.name);
        await channelsPage.toBeVisible();

        // # Turn off 'Enable Join/Leave Messages' in Settings > Advanced
        const settingsModal = await channelsPage.openSettings();
        await settingsModal.openAdvancedTab();
        await settingsModal.advancedSettings.joinLeaveEditButton.click();
        await settingsModal.container.getByRole('radio', {name: 'Off'}).click();
        await settingsModal.container.getByRole('button', {name: 'Save'}).click();
        await settingsModal.close();

        // * Verify Town Square is marked as read
        await channelsPage.sidebarLeft.assertItemRead('town-square');

        // # Move away from Town Square and add another user to the team from an external session
        await channelsPage.sidebarLeft.goToItem('off-topic');
        await adminClient.addToTeam(team.id, otherUser.id);

        // * Verify Town Square is still marked as read after the other user joined the team
        await channelsPage.sidebarLeft.assertItemRead('town-square');

        // # Switch to a different channel
        await channelsPage.sidebarLeft.goToItem(channel.name);

        // * Verify Town Square is still marked as read
        await channelsPage.sidebarLeft.assertItemRead('town-square');
    },
);
