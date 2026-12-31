// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import {test} from '@mattermost/playwright-lib';

import {searchAndValidate, setupSearchDateFilter} from './search_date_filter_helpers';

/**
 * @objective Verify before: with a date in the future returns all matching posts.
 */
test('MM-T605_1 before: using a date from the future shows results', {tag: '@search_date_filter'}, async ({pw}) => {
    const {allMessagesInOrder, channelsPage, commonText} = await setupSearchDateFilter(pw);

    // # Search before a future date
    // * Verify all matching posts appear
    await searchAndValidate(channelsPage, `before:2099-7-15 ${commonText}`, allMessagesInOrder);
});

/**
 * @objective Verify on: with a date in the future returns no results.
 */
test('MM-T605_2 on: using a date from the future shows no results', {tag: '@search_date_filter'}, async ({pw}) => {
    const {channelsPage, commonText} = await setupSearchDateFilter(pw);

    // # Search on a future date
    // * Verify no results appear
    await searchAndValidate(channelsPage, `on:2099-7-15 ${commonText}`);
});

/**
 * @objective Verify after: with a date in the future returns no results.
 */
test('MM-T605_3 after: using a date from the future shows no results', {tag: '@search_date_filter'}, async ({pw}) => {
    const {channelsPage, commonText} = await setupSearchDateFilter(pw);

    // # Search after a future date
    // * Verify no results appear
    await searchAndValidate(channelsPage, `after:2099-7-15 ${commonText}`);
});
