// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import {test} from '@mattermost/playwright-lib';

import {searchAndVerifyChannel} from '../autocomplete/helpers';

import {elasticsearchAutocompleteTags, requireElasticsearch} from './helpers';

const channelNames = [
    {id: 'MM-T2517_1', description: 'dot', displayName: 'hello.there'},
    {id: 'MM-T2517_2', description: 'dash', displayName: 'hello-there'},
    {id: 'MM-T2517_3', description: 'underscore', displayName: 'hello_there'},
    {id: 'MM-T2517_4', description: 'dot, dash and underscore', displayName: 'he.llo-the_re'},
];

for (const {id, description, displayName} of channelNames) {
    /**
     * @objective Verify a channel whose display name contains special characters is returned by the channel
     * switcher when autocomplete is backed by Elasticsearch.
     *
     * @precondition
     * A licensed server with an Elasticsearch cluster reachable at ElasticsearchSettings.ConnectionURL.
     */
    test(
        `${id} Channels with ${description} returned in autocomplete suggestions`,
        {tag: elasticsearchAutocompleteTags},
        async ({pw}) => {
            await requireElasticsearch(pw);
            const {adminClient, user, team} = await pw.initSetup();

            // # Create a channel, then change its display name to include special characters
            const name = 'hellothere';
            const channel = await adminClient.createChannel(
                pw.random.channel({teamId: team.id, name: `${name}${pw.random.id()}`, displayName: name}),
            );
            await adminClient.patchChannel(channel.id, {display_name: displayName});

            // # Log in and visit the off-topic channel
            const {channelsPage} = await pw.testBrowser.login(user);
            await channelsPage.goto(team.name, 'off-topic');
            await channelsPage.toBeVisible();

            // * Verify the channel is found by its new display name
            await searchAndVerifyChannel(channelsPage, {name: channel.name, display_name: displayName});
        },
    );
}
