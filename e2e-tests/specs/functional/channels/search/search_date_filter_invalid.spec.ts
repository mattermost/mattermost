// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import {test} from '@mattermost/playwright-lib';

import {searchAndValidate, setupSearchDateFilter} from './search_date_filter_helpers';

/**
 * @objective Verify a date filter in the wrong format returns no results.
 */
test('MM-T602_1 wrong format returns no results', {tag: '@search_date_filter'}, async ({pw}) => {
    const {channelsPage, commonText} = await setupSearchDateFilter(pw);

    // # Search with a malformed date
    // * Verify no results appear
    await searchAndValidate(channelsPage, `before:123-456-789 ${commonText}`);
});

/**
 * @objective Verify a correctly formatted but invalid date returns no results.
 */
test('MM-T602_2 correct format, invalid date returns no results', {tag: '@search_date_filter'}, async ({pw}) => {
    const {channelsPage, commonText} = await setupSearchDateFilter(pw);

    // # Search with month 15 and day 45
    // * Verify no results appear
    await searchAndValidate(channelsPage, `before:2099-15-45 ${commonText}`);
});

/**
 * @objective Verify a date that is not valid in a non-leap year returns no results.
 */
test('MM-T602_3 invalid leap year returns no results', {tag: '@search_date_filter'}, async ({pw}) => {
    const {channelsPage, commonText} = await setupSearchDateFilter(pw);

    // # Search after February 29th of a non-leap year
    // * Verify no results appear
    await searchAndValidate(channelsPage, `after:2018-02-29 ${commonText}`);
});

/**
 * @objective Verify a non-date string used as a date returns no results.
 */
test('MM-T602_4 using invalid string for date returns no results', {tag: '@search_date_filter'}, async ({pw}) => {
    const {channelsPage, commonText} = await setupSearchDateFilter(pw);

    // # Search with a word in place of a date
    // * Verify no results appear
    await searchAndValidate(channelsPage, `before:banana ${commonText}`);
});

/**
 * @objective Verify placing a string where a date is expected returns no results for on:, before: and after:.
 */
test('MM-T603 Place a string when a date is expected', {tag: '@search_date_filter'}, async ({pw}) => {
    const {channelsPage, commonText} = await setupSearchDateFilter(pw);

    // # Search with a string in place of the date for each date filter
    // * Verify no results appear each time
    await searchAndValidate(channelsPage, `on:hippo ${commonText}`);
    await searchAndValidate(channelsPage, `before:hippo ${commonText}`);
    await searchAndValidate(channelsPage, `after:hippo ${commonText}`);
});
