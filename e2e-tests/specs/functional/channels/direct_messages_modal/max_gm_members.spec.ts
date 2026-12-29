// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import {expect, test} from '@mattermost/playwright-lib';

/**
 * @objective Verify a group message cannot be created or extended beyond 8 members and that the dialog explains the limit.
 */
test(
    'MM-T463 Should not be able to create a group message with more than 8 users',
    {tag: '@direct_messages'},
    async ({pw}) => {
        const maxUsersGMNote =
            "You've reached the maximum number of people for this conversation. Consider creating a private channel instead.";
        const {adminClient, team, user} = await pw.initSetup();

        // # Add 10 users to the team
        const others = await adminClient.createUsers(team.id, 10, 'gm');

        const {channelsPage} = await pw.testBrowser.login(user);
        await channelsPage.goto(team.name, 'town-square');
        await channelsPage.toBeVisible();

        // # Open the Direct Messages modal and add the maximum amount of users to a group message (7)
        const modal = await channelsPage.openDirectChannelsModal();
        for (const other of others.slice(0, 7)) {
            await modal.selectUser(other);
        }

        // * Verify 7 users are selected and no more can be added
        await modal.toHaveNUsersSelected(7);
        await expect(modal.memberLimitHelpText).toContainText("You can't add more than 7 people");

        // * The "create a private channel instead" note is only shown when adding to an existing conversation
        await expect(modal.container.locator('#multiSelectMessageNote')).toBeEmpty();

        // # Try to add one more user
        await modal.fillSearchInput(others[7].username);
        await modal.getUserResult(others[7].username).click();

        // * Verify the list of selected users is still 7
        await modal.toHaveNUsersSelected(7);

        // # Start the conversation
        await modal.goToChannel();

        // * Verify the group message has 8 members
        await expect(channelsPage.page.locator('#channelMemberCountText')).toHaveText('8');

        // * Verify the post textbox shows a placeholder for the group message, even with a long user list
        await expect(channelsPage.centerView.postCreate.input).toHaveAttribute('placeholder', /^Write to /);

        // # Open the member list from the channel menu and choose to add members
        await channelsPage.centerView.header.openChannelMenu();
        await channelsPage.channelMenu.members.click();
        await channelsPage.sidebarRight.toBeVisible();
        await channelsPage.sidebarRight.addMembersButton.click();
        await modal.toBeVisible();

        // # Try to add one more user
        await modal.fillSearchInput(others[8].username);
        await modal.getUserResult(others[8].username).click();

        // * Verify the limit message is displayed and the selection is still 7
        await expect(modal.memberLimitHelpText).toContainText("You can't add more than 7 people");
        await expect(modal.container.locator('#multiSelectMessageNote')).toContainText(maxUsersGMNote);
        await modal.toHaveNUsersSelected(7);

        // # Remove the last selected user
        await modal.container.locator('.react-select__multi-value__remove').last().click();

        // * Verify one more person can be added
        await expect(modal.memberLimitHelpText).toContainText('You can add 1 more person');
    },
);
