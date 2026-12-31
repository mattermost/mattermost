// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import {test} from '@mattermost/playwright-lib';

import {searchAndValidate, searchFilterDates, setupSearchDateFilter} from './search_date_filter_helpers';

/**
 * @objective Verify before: omits results on and after the target date.
 */
test('MM-T586 before: omits results on and after target date', {tag: '@search_date_filter'}, async ({pw}) => {
    const {channelsPage, commonText, messages} = await setupSearchDateFilter(pw);

    // # Search for matching posts before the second fixture date
    // * Verify only the earlier posts appear
    await searchAndValidate(channelsPage, `before:${searchFilterDates.second} ${commonText}`, [
        messages.firstOffTopic,
        messages.first,
    ]);
});

/**
 * @objective Verify before: can be combined with in:.
 */
test('MM-T591_1 before: can be used in conjunction with "in:"', {tag: '@search_date_filter'}, async ({pw}) => {
    const {channelsPage, commonText, messages} = await setupSearchDateFilter(pw);

    // # Search before the second date restricted to Off-Topic
    // * Verify only the Off-Topic post from before the date appears
    await searchAndValidate(channelsPage, `before:${searchFilterDates.second} in:off-topic ${commonText}`, [
        messages.firstOffTopic,
    ]);
});

/**
 * @objective Verify before: can be combined with from:.
 */
test('MM-T591_2 before: can be used in conjunction with "from:"', {tag: '@search_date_filter'}, async ({pw}) => {
    const {anotherAdmin, channelsPage, commonText, messages} = await setupSearchDateFilter(pw);

    // # Search before the second date restricted to the other admin
    // * Verify only that user's earlier post appears
    await searchAndValidate(
        channelsPage,
        `before:${searchFilterDates.second} from:${anotherAdmin.username} ${commonText}`,
        [messages.first],
    );
});

/**
 * @objective Verify before: combined with in: and from: returns no results when no post matches all filters.
 */
test('MM-T591_3 before: re-add "in:" in conjunction with "from:"', {tag: '@search_date_filter'}, async ({pw}) => {
    const {anotherAdmin, channelsPage, commonText} = await setupSearchDateFilter(pw);

    // # Search before the second date in Off-Topic from the other admin
    // * Verify no results are returned
    await searchAndValidate(
        channelsPage,
        `before:${searchFilterDates.second} in:off-topic from:${anotherAdmin.username} ${commonText}`,
    );
});
