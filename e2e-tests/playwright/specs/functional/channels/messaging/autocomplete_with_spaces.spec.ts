// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import {expect, test} from '@mattermost/playwright-lib';
import type {ChannelsPage} from '@mattermost/playwright-lib';

/**
 * @objective Verify channel autocomplete matches a name that contains spaces, including a partial name and a trailing space.
 */
test('MM-T1662_1 Autocomplete should match channel entries with spaces', {tag: '@messaging'}, async ({pw}) => {
    const {adminClient, team, user} = await pw.initSetup();
    const suffix = pw.random.id();
    const displayName = `Ask Anything ${suffix}`;
    const channel = await adminClient.createChannel({
        team_id: team.id,
        name: `ask-anything-${suffix}`,
        display_name: displayName,
        type: 'O',
    });
    await adminClient.addToChannel(user.id, channel.id);

    // # Log in on Town Square, where the channel can be mentioned
    const {channelsPage} = await pw.testBrowser.login(user);
    await channelsPage.goto(team.name, 'town-square');
    await channelsPage.toBeVisible();

    const cases = [channel.name, displayName, displayName.toLowerCase(), 'Ask Any', `${displayName} `];

    for (const input of cases) {
        // # Type a channel mention for this query
        await expectChannelSuggestion(channelsPage, input, displayName);
    }
});

/**
 * @objective Verify user autocomplete matches names that contain spaces, and stops matching once the full name has a trailing space.
 */
test('MM-T1662_2 Autocomplete should match user entries with spaces', {tag: '@messaging'}, async ({pw}) => {
    const {team, user} = await pw.initSetup();
    const displayName = `${user.first_name} ${user.last_name} (${user.nickname})`;
    const lastPrefix = user.last_name.slice(0, Math.max(1, user.last_name.length - 6));

    // # Log in on Town Square
    const {channelsPage} = await pw.testBrowser.login(user);
    await channelsPage.goto(team.name, 'town-square');
    await channelsPage.toBeVisible();

    const matches = [
        user.username,
        user.first_name.toLowerCase(),
        user.last_name.toLowerCase(),
        user.first_name,
        user.last_name,
        `${user.first_name} ${lastPrefix}`,
        `${user.first_name} ${user.last_name}`,
    ];

    for (const input of matches) {
        // # Type a user mention for this query
        await expectUserSuggestion(channelsPage, input, displayName);
    }

    // # Type the full name plus a trailing space
    const {postCreate} = channelsPage.centerView;
    await postCreate.writeMessage(`@${user.first_name} ${user.last_name} `);

    // * Verify the suggestion list closes
    await expect(postCreate.suggestionList).not.toBeVisible();
});

async function expectChannelSuggestion(channelsPage: ChannelsPage, input: string, expected: string) {
    const {postCreate} = channelsPage.centerView;
    await postCreate.writeMessage(`~${input}`);

    // * Verify the channel suggestion is shown
    await expect(postCreate.suggestionList).toBeVisible();
    await expect(postCreate.suggestionList.getByText(expected, {exact: true})).toBeVisible();
}

async function expectUserSuggestion(channelsPage: ChannelsPage, input: string, expected: string) {
    const {postCreate} = channelsPage.centerView;
    await postCreate.writeMessage(`@${input}`);

    // * Verify the user suggestion is shown
    await expect(postCreate.suggestionList).toBeVisible();
    await expect(postCreate.suggestionList.getByText(expected, {exact: true})).toBeVisible();
}
