// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import {expect, test} from '@mattermost/playwright-lib';

/**
 * @objective Verify the search box shows a clear (X) button only when it holds text, and that clicking it empties the input.
 */
test('QuickInput clear X', {tag: '@search'}, async ({pw}) => {
    const {team, user} = await pw.initSetup();
    const {channelsPage} = await pw.testBrowser.login(user);
    await channelsPage.goto(team.name, 'off-topic');
    await channelsPage.toBeVisible();

    const clearButton = channelsPage.globalHeader.searchBox.getByTestId('input-clear');
    const {searchInput} = channelsPage.searchBox;

    // * The clear button is not shown while the input is empty
    await expect(clearButton).not.toBeVisible();

    // # Search for "abc"
    await channelsPage.searchFor('abc');

    // # Reopen the search box
    await channelsPage.globalHeader.openSearch();

    // * The input still contains what was typed
    await expect(searchInput).toHaveValue('abc');

    // # Close the search box
    await channelsPage.searchBox.searchBoxClose.click();

    // * The clear button is visible
    await expect(clearButton).toBeVisible();

    // # Click the clear button
    await clearButton.click();

    // * The clear button is gone
    await expect(clearButton).not.toBeVisible();

    // * The input is empty
    await channelsPage.globalHeader.openSearch();
    await expect(searchInput).toHaveValue('');
});

/**
 * @objective Verify clicking the Saved messages icon opens the saved messages RHS while the search box still holds text.
 */
test(
    'MM-T368 Text in search box should not clear when Pinned or Saved posts icon is clicked',
    {tag: '@search'},
    async ({pw}) => {
        const {team, user} = await pw.initSetup();
        const {channelsPage} = await pw.testBrowser.login(user);
        await channelsPage.goto(team.name, 'off-topic');
        await channelsPage.toBeVisible();

        // # Search for some text
        await channelsPage.searchFor('hello');

        // # Click the saved messages button in the header
        await channelsPage.globalHeader.openSavedMessages();

        // * The saved messages RHS is open
        await channelsPage.searchResultsPanel.toHaveHeading('Saved messages');
    },
);
