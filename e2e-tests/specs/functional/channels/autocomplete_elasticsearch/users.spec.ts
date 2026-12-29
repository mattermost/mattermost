// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import {expect, test} from '@mattermost/playwright-lib';
import type {PlaywrightExtended} from '@mattermost/playwright-lib';

import {createSearchData, randomLetters} from '../autocomplete/helpers';
import type {SearchData} from '../autocomplete/helpers';

import {elasticsearchAutocompleteTags, requireElasticsearch} from './helpers';

const prefix = randomLetters(3);

// The searchable users are created once by the first test, after the server was pointed at Elasticsearch.
let searchData: SearchData | undefined;

async function setup(pw: PlaywrightExtended) {
    await requireElasticsearch(pw);
    const {adminClient, adminUser} = await pw.initSetup();
    searchData ??= await createSearchData(pw, adminClient, adminUser, prefix);

    const {channelsPage} = await pw.testBrowser.login(adminUser);
    return {adminClient, channelsPage, ...searchData};
}

/**
 * @objective Verify users are listed under the right channel-membership section of the @mention autocomplete when
 * it is backed by Elasticsearch.
 *
 * @precondition
 * A licensed server with an Elasticsearch cluster reachable at ElasticsearchSettings.ConnectionURL.
 */
test('MM-T3863 Users in correct in/out of channel sections', {tag: elasticsearchAutocompleteTags}, async ({pw}) => {
    const {adminClient, channelsPage, team, users} = await setup(pw);
    const {thor, loki} = users;

    // # Create a channel and add only Thor to it
    const channel = await adminClient.createChannel(
        pw.random.channel({teamId: team.id, name: 'new-channel', displayName: 'new-channel', unique: true}),
    );
    const thorProfile = await adminClient.getUserByUsername(thor.username);
    await adminClient.addToChannel(thorProfile.id, channel.id);
    await channelsPage.goto(team.name, channel.name);
    await channelsPage.toBeVisible();

    // # Start an @mention that returns both users, which share a last name
    const {postCreate} = channelsPage.centerView;
    const channelMembers = postCreate.suggestionList.getByRole('group', {name: 'Channel Members'});

    await expect(async () => {
        await postCreate.input.fill('');
        await postCreate.input.fill(`@${prefix}odinson`);

        // * Verify Thor is listed as a channel member
        await expect(channelMembers.getByTestId(`mentionSuggestion_${thor.username}`)).toBeVisible({timeout: 5000});

        // * Verify Loki is suggested, but not as a channel member
        await expect(postCreate.suggestionList.getByTestId(`mentionSuggestion_${loki.username}`)).toBeVisible({
            timeout: 2000,
        });
    }).toPass({timeout: 60 * 1000});
    await expect(channelMembers.getByTestId(`mentionSuggestion_${loki.username}`)).toHaveCount(0);
});

/**
 * @objective Verify a direct message can be opened with a user who is not on the team or in the DM sidebar when user
 * search is backed by Elasticsearch.
 *
 * @precondition
 * A licensed server with an Elasticsearch cluster reachable at ElasticsearchSettings.ConnectionURL.
 */
test(
    'MM-T2518 DM can be opened with a user not on your team or in your DM channel sidebar',
    {tag: elasticsearchAutocompleteTags},
    async ({pw}) => {
        const {channelsPage, team, users} = await setup(pw);
        const {thor} = users;
        await channelsPage.goto(team.name, 'town-square');
        await channelsPage.toBeVisible();

        // # Open the direct message modal and search for Thor
        await channelsPage.sidebarLeft.openDirectMessageButton.click();
        const modal = channelsPage.directChannelsModal;
        await modal.toBeVisible();
        await modal.fillSearchInput(thor.username);

        // * Verify there is a single result with the expected name and email
        await modal.toHaveNResults(1);
        const result = modal.results.getByTestId('direct-message-row');
        await expect(result).toContainText(
            `@${thor.username} - ${thor.first_name} ${thor.last_name} (${thor.nickname})`,
        );
        await expect(result).toContainText(thor.email);

        // # Select the result and go to the conversation
        await result.click();
        await modal.goToChannel();

        // * Verify the direct message channel with Thor is open
        await channelsPage.centerView.header.toHaveTitle(thor.username);
    },
);
