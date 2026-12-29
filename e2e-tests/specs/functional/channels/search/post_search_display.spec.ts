// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import {expect, test} from '@mattermost/playwright-lib';

/**
 * @objective Verify the in: search autocomplete lists channels, closes after selection, shows search hints and
 * registers a selected channel with a trailing space.
 */
test('MM-T1450 Autocomplete behaviour', {tag: '@search'}, async ({pw}) => {
    const {team, user} = await pw.initSetup();
    const {channelsPage} = await pw.testBrowser.login(user);
    await channelsPage.goto(team.name, 'town-square');
    await channelsPage.toBeVisible();

    const {searchBox} = channelsPage;
    const {searchInput} = searchBox;
    const suggestions = searchBox.container.getByRole('option');

    // # Post a message in town square
    await channelsPage.postMessage('hello');

    // # Click on the search box
    await channelsPage.globalHeader.openSearch();

    // * The search hints are visible
    await expect(searchBox.searchHints).toBeVisible();

    // # Type "in:" and select the first suggestion
    await searchInput.pressSequentially('in:');
    await expect(suggestions.first()).toBeVisible();
    await suggestions.first().click();

    // * The suggestions are gone after selecting an item
    await expect(suggestions).toHaveCount(0);

    // # Clear the search box
    await searchBox.clearButton.click();
    await expect(searchInput).toHaveValue('');

    // # Type "in:town-square " with a trailing space
    await searchInput.pressSequentially('in:town-square ');

    // * The search hints are visible again
    await expect(searchBox.searchHints).toBeVisible();

    // # Clear the search box
    await searchBox.clearButton.click();
    await expect(searchInput).toHaveValue('');

    // # Type "in:town-square"
    await searchInput.pressSequentially('in:town-square');

    // * The channel displays by name and handle in the first suggestion
    await expect(suggestions.first()).toContainText('Town Square');
    await expect(suggestions.first()).toContainText('~town-square');

    // # Press Enter to register the channel term
    await searchInput.press('Enter');

    // * The search hints are visible and the input has a trailing space
    await expect(searchBox.searchHints).toBeVisible();
    await expect(searchInput).toHaveValue('in:town-square ');

    // # Perform the search
    await searchInput.press('Enter');

    // * The autocomplete list is gone
    await expect(suggestions).toHaveCount(0);
});

/**
 * @objective Verify a wildcard search term returns and highlights matching posts.
 */
test('MM-T2291 Wildcard Search', {tag: '@search'}, async ({pw}) => {
    const {team, user} = await pw.initSetup();
    const {channelsPage} = await pw.testBrowser.login(user);
    await channelsPage.goto(team.name, 'town-square');
    await channelsPage.toBeVisible();

    // # Post a message
    await channelsPage.postMessage('Hello World!!!');

    // # Search for "Hell*"
    await channelsPage.searchFor('Hell*');

    // * The search results are present and the match is highlighted
    await expect(channelsPage.searchResultsContainer).toBeVisible();
    await expect(channelsPage.searchResultsPanel.getResultItems()).toHaveCount(1);
    await expect(channelsPage.searchResultsPanel.getHighlightedTerms().first()).toContainText('Hell');
});
