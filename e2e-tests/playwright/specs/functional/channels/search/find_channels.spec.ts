// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import {expect, test} from '@mattermost/playwright-lib';

/**
 * @objective Verify that Find channel search limits results to 50 when there are more channels matching the search query
 */
test(
    'MM-T5424 Find channel search returns only 50 results when there are more than 50 channels with similar names',
    {tag: '@smoke'},
    async ({pw}) => {
        const {adminClient, user, team} = await pw.initSetup();

        const commonName = 'test_channel';

        // # Create more than 50 channels with similar names
        const channelsRes = [];
        for (let i = 0; i < 100; i++) {
            let suffix = i.toString();
            if (i < 10) {
                suffix = `0${i}`;
            }
            const channel = pw.random.channel({
                teamId: team.id,
                name: `${commonName}_${suffix}`,
                displayName: `Test Channel ${suffix}`,
            });
            channelsRes.push(adminClient.createChannel(channel));
        }
        await Promise.all(channelsRes);

        // # Log in a user in new browser context
        const {channelsPage} = await pw.testBrowser.login(user);

        // # Visit a default channel page
        await channelsPage.goto();
        await channelsPage.toBeVisible();

        // # Click on "Find channel" and type "test_channel"
        await channelsPage.sidebarLeft.findChannelButton.click();

        await channelsPage.findChannelsModal.toBeVisible();
        await channelsPage.findChannelsModal.input.fill(commonName);

        const limitCount = 50;

        // * Verify only 50 results for similar name are displayed
        await expect(channelsPage.findChannelsModal.searchList).toHaveCount(limitCount);

        // * Verify the first 50 channels are visible in the search results
        for (let i = 0; i < limitCount; i++) {
            let suffix = i.toString();
            if (i < 10) {
                suffix = `0${i}`;
            }

            await expect(channelsPage.findChannelsModal.container.getByTestId(`${commonName}_${suffix}`)).toBeVisible();
        }
    },
);

/**
 * @objective Verify that typing a word in Find channel sends one server search instead of one per keystroke
 */
test('MM-60565 Find channel searches the server once the user pauses typing', async ({pw}) => {
    const {adminClient, user, team} = await pw.initSetup();

    // # Create a channel the user hasn't joined, so only the server can find it
    const channel = await adminClient.createChannel(
        pw.random.channel({teamId: team.id, name: 'townhall', displayName: 'Townhall'}),
    );

    // # Log in a user in new browser context and open Find channel
    const {channelsPage, page} = await pw.testBrowser.login(user);
    await channelsPage.goto();
    await channelsPage.toBeVisible();
    await channelsPage.sidebarLeft.findChannelButton.click();
    await channelsPage.findChannelsModal.toBeVisible();

    const userSearches: string[] = [];
    const channelSearches: string[] = [];
    page.on('request', (request) => {
        const {pathname, searchParams} = new URL(request.url());
        if (pathname.endsWith('/api/v4/users/autocomplete')) {
            userSearches.push(searchParams.get('name') ?? '');
        } else if (pathname.endsWith('/api/v4/channels/search')) {
            channelSearches.push(request.postDataJSON().term);
        }
    });

    // # Type a word one key at a time with no pause between keys, so even a slow runner stays within the wait before searching
    await channelsPage.findChannelsModal.input.pressSequentially('town');

    // * Verify the channel only the server knows about is found
    await expect(channelsPage.findChannelsModal.getResult(channel.name)).toBeVisible();

    // * Verify the users and channels were each searched once, for the whole word
    expect(userSearches).toEqual(['town']);
    expect(channelSearches).toEqual(['town']);
});
