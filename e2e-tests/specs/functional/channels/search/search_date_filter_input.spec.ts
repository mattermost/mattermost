// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import {expect, test} from '@mattermost/playwright-lib';

import {searchAndValidate, setupSearchDateFilter} from './search_date_filter_helpers';

/**
 * @objective Verify date filters work without a leading zero for the day and month.
 */
test('MM-T598 Dates work without leading 0 for date and month', {tag: '@search_date_filter'}, async ({pw}) => {
    const {channelsPage, messages} = await setupSearchDateFilter(pw);

    // These must match the date of the first message (2018-06-05), only altering leading zeroes
    for (const date of ['2018-06-5', '2018-6-05', '2018-6-5']) {
        // # Search for the first message using the date without a leading zero
        await channelsPage.page.reload();
        await channelsPage.toBeVisible();

        // * Verify the first message is returned
        await searchAndValidate(channelsPage, `on:${date} "${messages.first}"`, [messages.first]);
    }
});

/**
 * @objective Verify a date filter can be removed with the keyboard and with the clear button.
 */
test('MM-T601 Remove date filter with keyboard', {tag: '@search_date_filter'}, async ({pw}) => {
    const {channelsPage, commonText} = await setupSearchDateFilter(pw);
    const {searchBox} = channelsPage;
    const {searchInput} = searchBox;
    const queryString = `on:${new Date().toISOString().slice(0, 10)} ${commonText}`;

    // # Type a query with a date filter, then delete it one character at a time
    await channelsPage.globalHeader.openSearch();
    await searchInput.fill(queryString);
    for (let i = 0; i < queryString.length; i++) {
        await searchInput.press('Backspace');
    }

    // * The filter is removed with the keyboard
    await expect(searchInput).toHaveValue('');

    // # Type the query again and click the clear button
    await searchInput.fill(queryString);
    await searchBox.clearButton.click();

    // * The clear button is gone and the input is empty
    await expect(searchBox.clearButton).not.toBeVisible();
    await expect(searchInput).toHaveValue('');
});
