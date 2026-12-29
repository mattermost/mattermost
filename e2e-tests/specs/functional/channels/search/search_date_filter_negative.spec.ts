// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import {expect, test, type ChannelsPage, type PlaywrightExtended} from '@mattermost/playwright-lib';

const isoDate = (offsetDays = 0) => new Date(Date.now() + offsetDays * 24 * 60 * 60 * 1000).toISOString().slice(0, 10);

async function searchAndVerify(channelsPage: ChannelsPage, buildQuery: (message: string) => string, message: string) {
    const query = buildQuery(message);
    const panel = channelsPage.searchResultsPanel;

    // # Search for the query
    await channelsPage.page.reload();
    await channelsPage.searchFor(query);

    // * Exactly the posted message is returned
    await expect(panel.getResultItems()).toHaveCount(1);
    await expect(panel.getResultItems().first()).toContainText(message);

    // # Search for the negated query
    await channelsPage.page.reload();
    await channelsPage.searchFor(`-${query}`);

    // * No results are returned
    await expect(panel.container.getByText(`No results for “-${query}”`, {exact: true})).toBeVisible();
}

async function setup(pw: PlaywrightExtended) {
    const {adminClient, team, user} = await pw.initSetup();
    const channel = await adminClient.createPublicChannel(team.id, 'Negative Search');
    await adminClient.addToChannel(user.id, channel.id);

    const {channelsPage} = await pw.testBrowser.login(user);
    await channelsPage.goto(team.name, channel.name);
    await channelsPage.toBeVisible();

    // # Create a post from today
    const message = `negative${pw.random.id()}`;
    await channelsPage.postMessage(message);
    await expect(channelsPage.centerView.container.getByText(message, {exact: true})).toBeVisible();

    return {channelsPage, channel, user, message};
}

/**
 * @objective Verify negating a plain search term omits the matching post.
 */
test('MM-T607 Negative search term', {tag: '@search_date_filter'}, async ({pw}) => {
    const {channelsPage, message} = await setup(pw);

    // # Search for the query and for its negation
    // * Verify the query matches the post and the negation omits it
    await searchAndVerify(channelsPage, (m) => m, message);
});

/**
 * @objective Verify negating a before: filter omits the matching post.
 */
test('MM-T608 Negative before: filter', {tag: '@search_date_filter'}, async ({pw}) => {
    const {channelsPage, message} = await setup(pw);

    // # Search for the query and for its negation
    // * Verify the query matches the post and the negation omits it
    await searchAndVerify(channelsPage, (m) => `before:${isoDate(1)} ${m}`, message);
});

/**
 * @objective Verify negating an after: filter omits the matching post.
 */
test('MM-T609 Negative after: filter', {tag: '@search_date_filter'}, async ({pw}) => {
    const {channelsPage, message} = await setup(pw);

    // # Search for the query and for its negation
    // * Verify the query matches the post and the negation omits it
    await searchAndVerify(channelsPage, (m) => `after:${isoDate(-1)} ${m}`, message);
});

/**
 * @objective Verify negating an on: filter omits the matching post.
 */
test('MM-T611 Negative on: filter', {tag: '@search_date_filter'}, async ({pw}) => {
    const {channelsPage, message} = await setup(pw);

    // # Search for the query and for its negation
    // * Verify the query matches the post and the negation omits it
    await searchAndVerify(channelsPage, (m) => `on:${isoDate()} ${m}`, message);
});

/**
 * @objective Verify negating an in: filter omits the matching post.
 */
test('MM-T3996 Negative in: filter', {tag: '@search_date_filter'}, async ({pw}) => {
    const {channel, channelsPage, message} = await setup(pw);

    // # Search for the query and for its negation
    // * Verify the query matches the post and the negation omits it
    await searchAndVerify(channelsPage, (m) => `in:${channel.name} ${m}`, message);
});

/**
 * @objective Verify negating a from: filter omits the matching post.
 */
test('MM-T610 Negative from: filter', {tag: '@search_date_filter'}, async ({pw}) => {
    const {channelsPage, message, user} = await setup(pw);

    // # Search for the query and for its negation
    // * Verify the query matches the post and the negation omits it
    await searchAndVerify(channelsPage, (m) => `from:${user.username} ${m}`, message);
});
