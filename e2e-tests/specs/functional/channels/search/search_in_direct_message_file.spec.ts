// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import {expect, test} from '@mattermost/playwright-lib';

/**
 * @objective Verify searching with in:[username] returns file results from a direct message.
 */
test(
    'Search "in:[username]" returns file results in DMs',
    {tag: ['@search', '@smoke', '@filesearch']},
    async ({pw}) => {
        const {adminClient, team, user} = await pw.initSetup();
        const [otherUser] = await adminClient.createUsers(team.id, 1, 'dm-user');

        const {channelsPage} = await pw.testBrowser.login(user);
        await channelsPage.goto(team.name, 'town-square');
        await channelsPage.toBeVisible();

        // # Open a new direct message with the other user via the email address
        const modal = await channelsPage.openDirectChannelsModal();
        await modal.fillSearchInput(otherUser.email);
        await modal.getUserResult(otherUser.username).click();
        await modal.goToChannel();

        // # Post a file to the user
        await channelsPage.postMessage('', ['sample-doc.doc']);

        // # Type "in:" in the search box and select the user
        const {searchBox} = channelsPage;
        await channelsPage.globalHeader.openSearch();
        await searchBox.searchInput.pressSequentially('in:');
        await searchBox.container
            .getByRole('option')
            .filter({hasText: `@${otherUser.username}`})
            .click();

        // * The search box contains the username
        await expect(searchBox.searchInput).toHaveValue(`in:@${otherUser.username} `);

        // # Search for the file name
        await searchBox.searchInput.pressSequentially('sample-doc');
        await searchBox.searchInput.press('Enter');
        await channelsPage.searchResultsPanel.toBeVisible();

        // # Open the files tab
        await channelsPage.searchResultsPanel.filesTab.click();

        // * The file result is the posted file
        const results = channelsPage.searchResultsPanel.getResultItems();
        await expect(results).toHaveCount(1);
        await expect(results.first()).toContainText('sample-doc.doc');
    },
);
