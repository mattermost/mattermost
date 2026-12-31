// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import {test} from '@mattermost/playwright-lib';

import {searchAndValidate, searchFilterDates, setupSearchDateFilter} from './search_date_filter_helpers';

/**
 * @objective Verify on: takes precedence over before:.
 */
test('MM-T590_1 on: takes precedence over "before:"', {tag: '@search_date_filter'}, async ({pw}) => {
    const {channelsPage, commonText, messages} = await setupSearchDateFilter(pw);

    // # Search with before: set to the latest date and on: set to the second date
    // * Verify only posts from the on: date appear
    await searchAndValidate(
        channelsPage,
        `before:${searchFilterDates.latest} on:${searchFilterDates.second} ${commonText}`,
        [messages.secondOffTopic, messages.second],
    );
});

/**
 * @objective Verify on: takes precedence over after:.
 */
test('MM-T590_2 on: takes precedence over "after:"', {tag: '@search_date_filter'}, async ({pw}) => {
    const {channelsPage, commonText, messages} = await setupSearchDateFilter(pw);

    // # Search with after: set to the first date and on: set to the second date
    // * Verify only posts from the on: date appear
    await searchAndValidate(
        channelsPage,
        `after:${searchFilterDates.first} on:${searchFilterDates.second} ${commonText}`,
        [messages.secondOffTopic, messages.second],
    );
});

/**
 * @objective Verify on: can be combined with in:.
 */
test('MM-T3994_1 on: can be used in conjunction with "in:"', {tag: '@search_date_filter'}, async ({pw}) => {
    const {channel, channelsPage, commonText, messages} = await setupSearchDateFilter(pw);

    // # Search on the second date in the test channel
    // * Verify only the test channel post appears
    await searchAndValidate(channelsPage, `on:${searchFilterDates.second} in:${channel.name} ${commonText}`, [
        messages.second,
    ]);
});

/**
 * @objective Verify on: can be combined with from:.
 */
test('MM-T3994_2 on: can be used in conjunction with "from:"', {tag: '@search_date_filter'}, async ({pw}) => {
    const {anotherAdmin, channelsPage, commonText, messages} = await setupSearchDateFilter(pw);

    // # Search on the second date from the other admin
    // * Verify only that user's post appears
    await searchAndValidate(
        channelsPage,
        `on:${searchFilterDates.second} from:${anotherAdmin.username} ${commonText}`,
        [messages.secondOffTopic],
    );
});

/**
 * @objective Verify on: combined with in: and from: returns no results when no post matches all filters.
 */
test('MM-T3994_3 on: re-add "in:" in conjunction with "from:"', {tag: '@search_date_filter'}, async ({pw}) => {
    const {anotherAdmin, channel, channelsPage, commonText} = await setupSearchDateFilter(pw);

    // # Search on the second date in the test channel from the other admin
    // * Verify no results appear
    await searchAndValidate(
        channelsPage,
        `on:${searchFilterDates.second} in:${channel.name} from:${anotherAdmin.username} ${commonText}`,
    );
});

/**
 * @objective Verify on: returns only posts from the target day, including its first and last minutes.
 */
test('MM-T604 Use "on:" to return only results from today', {tag: '@search_date_filter'}, async ({pw}) => {
    const {adminClient, channel, channelsPage, user} = await setupSearchDateFilter(pw);
    const identifier = `christmas${pw.random.id()}`;

    // # Create posts at 11:59pm the day before, 12:00am and 11:59pm on the target day, and 12:00am the day after
    const targetAMMessage = `targetAM ${identifier}`;
    const targetPMMessage = `targetPM ${identifier}`;
    const posts = [
        {message: `pretarget ${identifier}`, create_at: Date.UTC(2018, 11, 24, 23, 59)},
        {message: targetAMMessage, create_at: Date.UTC(2018, 11, 25, 0, 0)},
        {message: targetPMMessage, create_at: Date.UTC(2018, 11, 25, 23, 59)},
        {message: `postTarget ${identifier}`, create_at: Date.UTC(2018, 11, 26, 0, 0)},
    ];
    for (const post of posts) {
        await adminClient.createPost({channel_id: channel.id, user_id: user.id, ...post});
    }

    // # Search on the target day
    // * Verify only the posts from that day appear
    await searchAndValidate(channelsPage, `on:2018-12-25 ${identifier}`, [targetPMMessage, targetAMMessage]);
});
