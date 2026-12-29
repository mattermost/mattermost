// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import {test} from '@mattermost/playwright-lib';

import {searchAndVerifyChannel, searchAndVerifyUser} from '../autocomplete/helpers';

import {elasticsearchAutocompleteTags, requireElasticsearch} from './helpers';

/**
 * @objective Verify renaming a user is reflected in the @mention autocomplete when it is backed by Elasticsearch.
 *
 * @precondition
 * A licensed server with an Elasticsearch cluster reachable at ElasticsearchSettings.ConnectionURL.
 */
test(
    'MM-T2512 Change is reflected in the search when renaming a user',
    {tag: elasticsearchAutocompleteTags},
    async ({pw}) => {
        await requireElasticsearch(pw);
        const {adminClient, adminUser, user, team} = await pw.initSetup();

        // # Log in as the admin, since a user's own name is not suggested to them
        const {channelsPage} = await pw.testBrowser.login(adminUser!);
        await channelsPage.goto(team.name, 'town-square');
        await channelsPage.toBeVisible();

        // * Verify the user appears in the suggestions before the change
        await searchAndVerifyUser(channelsPage, user);

        // # Rename the user
        const renamedUser = await adminClient.patchUser({id: user.id, username: `newusername-${pw.random.id()}`});
        await channelsPage.page.reload();
        await channelsPage.toBeVisible();

        // * Verify the user appears in the suggestions after the change
        await searchAndVerifyUser(channelsPage, renamedUser);
    },
);

/**
 * @objective Verify renaming a channel is reflected in the channel switcher when autocomplete is backed by
 * Elasticsearch.
 *
 * @precondition
 * A licensed server with an Elasticsearch cluster reachable at ElasticsearchSettings.ConnectionURL.
 */
test(
    'MM-T2513 Change is reflected in the search when renaming a channel',
    {tag: elasticsearchAutocompleteTags},
    async ({pw}) => {
        await requireElasticsearch(pw);
        const {adminClient, user, team} = await pw.initSetup();

        const channel = await adminClient.createChannel(
            pw.random.channel({teamId: team.id, name: 'rename-channel', displayName: 'Rename Channel', unique: true}),
        );
        await adminClient.addToChannel(user.id, channel.id);

        const {channelsPage} = await pw.testBrowser.login(user);
        await channelsPage.goto(team.name, 'town-square');
        await channelsPage.toBeVisible();

        // * Verify the channel appears in the switcher before the change
        await searchAndVerifyChannel(channelsPage, channel);
        await channelsPage.page.keyboard.press('Escape');

        // # Change the channel's name
        const renamedChannel = await adminClient.patchChannel(channel.id, {name: `newname-${pw.random.id()}`});
        await channelsPage.page.reload();
        await channelsPage.toBeVisible();

        // * Verify the channel appears in the switcher after the change
        await searchAndVerifyChannel(channelsPage, renamedChannel);
    },
);
