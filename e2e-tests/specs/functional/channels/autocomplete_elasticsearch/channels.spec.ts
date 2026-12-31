// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import {expect, test} from '@mattermost/playwright-lib';

import {searchAndVerifyChannel} from '../autocomplete/helpers';

import {createChannelAs, requireElasticsearch} from './helpers';

/**
 * @objective Verify a private channel the user belongs to appears in the channel switcher when autocomplete is
 * backed by Elasticsearch.
 *
 * @precondition
 * A licensed server with an Elasticsearch cluster reachable at ElasticsearchSettings.ConnectionURL.
 */
test(
    'MM-T2510_1 Private channel I do belong to appears',
    {tag: ['@enterprise', '@elasticsearch', '@autocomplete']},
    async ({pw}) => {
        await requireElasticsearch(pw);
        const {adminClient, user, team} = await pw.initSetup();

        // # Create a private channel and add the user to it
        const channel = await createChannelAs(adminClient, team.id, 'P', user);

        // # Log in and go to the off-topic channel to load the new channel list
        const {channelsPage} = await pw.testBrowser.login(user);
        await channelsPage.goto(team.name, 'off-topic');
        await channelsPage.toBeVisible();

        // * Verify the private channel appears in the channel switcher
        await searchAndVerifyChannel(channelsPage, channel);
    },
);

/**
 * @objective Verify a private channel the user does not belong to does not appear in the channel switcher when
 * autocomplete is backed by Elasticsearch.
 *
 * @precondition
 * A licensed server with an Elasticsearch cluster reachable at ElasticsearchSettings.ConnectionURL.
 */
test(
    "MM-T2510_2 Private channel I don't belong to does not appear",
    {tag: ['@enterprise', '@elasticsearch', '@autocomplete']},
    async ({pw}) => {
        await requireElasticsearch(pw);
        const {adminClient, user, team} = await pw.initSetup();

        // # Create a private channel the user is not a member of
        const channel = await createChannelAs(adminClient, team.id, 'P');

        // # Log in and go to the off-topic channel
        const {channelsPage} = await pw.testBrowser.login(user);
        await channelsPage.goto(team.name, 'off-topic');
        await channelsPage.toBeVisible();

        // * Verify the private channel does not appear in the channel switcher
        await searchAndVerifyChannel(channelsPage, channel, false);
    },
);

/**
 * @objective Verify a private channel the user left does not appear in the channel switcher when autocomplete is
 * backed by Elasticsearch.
 *
 * @precondition
 * A licensed server with an Elasticsearch cluster reachable at ElasticsearchSettings.ConnectionURL.
 */
test(
    'MM-T2510_3 Private channel left does not appear',
    {tag: ['@enterprise', '@elasticsearch', '@autocomplete']},
    async ({pw}) => {
        await requireElasticsearch(pw);
        const {adminClient, user, team} = await pw.initSetup();

        // # Create a private channel and add the user to it
        const channel = await createChannelAs(adminClient, team.id, 'P', user);

        // # Visit the private channel and leave it
        const {channelsPage} = await pw.testBrowser.login(user);
        await channelsPage.goto(team.name, channel.name);
        await channelsPage.toBeVisible();
        const channelMenu = await channelsPage.openChannelMenu();
        await channelMenu.leaveChannel.click();
        await channelsPage.confirmModal.confirmButton.click();
        await channelsPage.centerView.header.toHaveTitle('Town Square');

        // * Verify the private channel does not appear in the channel switcher
        await searchAndVerifyChannel(channelsPage, channel, false);
    },
);

/**
 * @objective Verify channels of a team the user does not belong to do not appear in the channel switcher when
 * autocomplete is backed by Elasticsearch.
 *
 * @precondition
 * A licensed server with an Elasticsearch cluster reachable at ElasticsearchSettings.ConnectionURL.
 */
test(
    'MM-T2510_4 Channel outside of team does not appear',
    {tag: ['@enterprise', '@elasticsearch', '@autocomplete']},
    async ({pw}) => {
        await requireElasticsearch(pw);
        const {adminClient, user, team} = await pw.initSetup();

        // # As admin, create a new team that the user is not a member of
        const otherTeam = await pw.createNewTeam(adminClient, {name: 'elastic-private', unique: true});
        expect(otherTeam.id).not.toBe(team.id);

        // # Create a private and a public channel in the other team
        const privateChannel = await createChannelAs(adminClient, otherTeam.id, 'P');
        const publicChannel = await createChannelAs(adminClient, otherTeam.id, 'O');

        // # Log in and go to the off-topic channel
        const {channelsPage} = await pw.testBrowser.login(user);
        await channelsPage.goto(team.name, 'off-topic');
        await channelsPage.toBeVisible();

        // * Verify neither channel appears in the channel switcher
        await searchAndVerifyChannel(channelsPage, privateChannel, false);
        await channelsPage.findChannelsModal.close();
        await searchAndVerifyChannel(channelsPage, publicChannel, false);
    },
);
