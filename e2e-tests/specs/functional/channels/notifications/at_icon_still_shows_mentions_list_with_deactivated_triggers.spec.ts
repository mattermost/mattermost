// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import {expect, test} from '@mattermost/playwright-lib';

/**
 * @objective Verify the recent mentions list still shows @-mentions of a user who deselected every keyword trigger.
 */
test(
    'MM-T550 Words that trigger mentions - @-icon still shows mentions list if all triggers deselected',
    {tag: '@notifications'},
    async ({pw}) => {
        const {adminClient, adminUser, team, user} = await pw.initSetup();
        await adminClient.addToTeam(team.id, adminUser.id);

        // # As the user, open "Keywords that trigger notifications" and deselect all the triggers
        const {channelsPage} = await pw.testBrowser.login(user);
        await channelsPage.goto(team.name, 'town-square');
        await channelsPage.toBeVisible();

        const settingsModal = await channelsPage.globalHeader.openSettings();
        const notificationsSettings = await settingsModal.openNotificationsTab();
        await notificationsSettings.keywordsTriggerNotificationsEditButton.click();

        const settings = settingsModal.container;
        await expect(
            settings.getByRole('checkbox', {name: `Your case-sensitive first name "${user.first_name}"`}),
        ).not.toBeChecked();
        await expect(
            settings.getByRole('checkbox', {name: `Your non case-sensitive username "${user.username}"`}),
        ).not.toBeChecked();
        await notificationsSettings.channelWideMentionsCheckbox.uncheck();
        await expect(notificationsSettings.channelWideMentionsCheckbox).not.toBeChecked();
        await expect(
            settings.getByRole('checkbox', {
                name: 'Other non case-sensitive words, press Tab or use commas to separate keywords:',
            }),
        ).not.toBeChecked();

        // # Save then close the modal
        await notificationsSettings.save();
        await settingsModal.close();

        // # As the system admin, type @ in the post box
        const {channelsPage: adminChannelsPage} = await pw.testBrowser.login(adminUser);
        await adminChannelsPage.goto(team.name, 'town-square');
        await adminChannelsPage.toBeVisible();
        const postCreate = adminChannelsPage.centerView.postCreate;
        await postCreate.input.pressSequentially('@');

        // * The suggestion list is visible and shows the user
        await expect(postCreate.suggestionList).toBeVisible();
        await expect(postCreate.suggestionList.getByText(`@${user.username}`).first()).toBeVisible();

        // # Finish and post a message mentioning the user
        await postCreate.input.pressSequentially(`${user.username} test message!`);
        await postCreate.input.press('Enter');
        await adminChannelsPage.centerView.waitUntilLastPostContains('test message!');

        // # As the user, reload and open the recent mentions
        await channelsPage.goto(team.name, 'town-square');
        await channelsPage.toBeVisible();
        await channelsPage.globalHeader.openRecentMentions();

        // * The mention is listed in the right-hand side
        await expect(channelsPage.searchResultsContainer).toBeVisible();
        await expect(channelsPage.searchResultsContainer).toContainText(`@${user.username}`);
        await expect(channelsPage.searchResultsContainer).toContainText('test message!');
    },
);
