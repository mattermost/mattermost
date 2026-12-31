// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import {test} from '@mattermost/playwright-lib';
import type {PlaywrightExtended} from '@mattermost/playwright-lib';

import {searchAndVerifyChannel, searchAndVerifyUser} from '../autocomplete/helpers';

import {requireElasticsearch} from './helpers';

/**
 * @objective Verify renaming a team does not affect user and channel autocomplete suggestions when they are
 * backed by Elasticsearch.
 *
 * @precondition
 * A licensed server with an Elasticsearch cluster reachable at ElasticsearchSettings.ConnectionURL.
 */
test.describe('Autocomplete with Elasticsearch - Renaming Team', () => {
    async function setup(pw: PlaywrightExtended) {
        await requireElasticsearch(pw);
        const {adminClient, user, team} = await pw.initSetup();
        const channel = await adminClient.createChannel(
            pw.random.channel({teamId: team.id, name: 'team-rename', displayName: 'Team Rename', unique: true}),
        );
        await adminClient.addToChannel(user.id, channel.id);

        const {channelsPage} = await pw.testBrowser.login(user);
        await channelsPage.goto(team.name, 'town-square');
        await channelsPage.toBeVisible();

        // * Verify the user and the channel appear in the suggestions before the change
        await searchAndVerifyUser(channelsPage, user);
        await searchAndVerifyChannel(channelsPage, channel);
        await channelsPage.findChannelsModal.close();

        // # Rename the team and reload the team
        await adminClient.patchTeam({id: team.id, display_name: `updatedteam${pw.random.id()}`});
        await channelsPage.goto(team.name, 'town-square');
        await channelsPage.toBeVisible();

        return {channelsPage, user, channel};
    }

    test(
        'MM-T2514_1 Renaming a Team does not affect user autocomplete suggestions',
        {tag: ['@enterprise', '@elasticsearch', '@autocomplete']},
        async ({pw}) => {
            const {channelsPage, user} = await setup(pw);

            // * Verify the user still appears in the suggestions
            await searchAndVerifyUser(channelsPage, user);
        },
    );

    test(
        'MM-T2514_2 Renaming a Team does not affect channel autocomplete suggestions',
        {tag: ['@enterprise', '@elasticsearch', '@autocomplete']},
        async ({pw}) => {
            const {channelsPage, channel} = await setup(pw);

            // * Verify the channel still appears in the channel switcher
            await searchAndVerifyChannel(channelsPage, channel);
        },
    );
});
