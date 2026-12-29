// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import {expect, test, postIncomingWebhook} from '@mattermost/playwright-lib';

/**
 * @objective Verify text of a Slack-style attachment posted by an incoming webhook is searchable with Elasticsearch.
 *
 * @precondition
 * An Elasticsearch cluster reachable by the server, and a license that includes Elasticsearch.
 */
test('MM-T633 Text in Slack-style attachment is searchable', {tag: '@elasticsearch'}, async ({pw}) => {
    await pw.ensureLicense();
    await pw.skipIfNoLicense();
    await pw.ensureElasticsearch();

    const id = 'MM-T633';
    const {adminClient, team, user, userClient} = await pw.initSetup();
    const channel = await adminClient.createChannel(
        pw.random.channel({teamId: team.id, name: 'webhook-search', displayName: 'Webhook Search', unique: true}),
    );
    await adminClient.addToChannel(user.id, channel.id);
    await adminClient.purgeElasticsearchIndexes();

    // # Create an incoming webhook for the channel
    const hook = await adminClient.createIncomingWebhook({
        channel_id: channel.id,
        channel_locked: false,
        description: 'Incoming webhook - basic formatting',
        display_name: 'basic-formatting',
    });

    const {channelsPage} = await pw.testBrowser.login(user);
    await channelsPage.goto(team.name, channel.name);
    await channelsPage.toBeVisible();

    // # Post a Slack-style attachment through the webhook
    const payload = {
        title: 'Title',
        attachments: [
            {
                type: 'slack_attachment',
                color: '#7CD197',
                fields: [
                    {
                        short: false,
                        title: 'Area',
                        value: 'This is a test post from the Integrations tab of release testing that will be deleted by someone who has the admin level permissions to do so.',
                    },
                ],
                text: `${id} This is the text of the attachment. This text should be searchable. Findme.`,
            },
        ],
    };
    const response = await postIncomingWebhook(hook.id, payload);
    expect(response.status).toBe(200);

    // * The post with the attachment text renders in the channel
    const lastPost = await channelsPage.getLastPost();
    await expect(lastPost.container.getByText('Findme.')).toBeVisible();

    // # Wait until Elasticsearch has indexed the post
    await pw.waitUntil(
        async () => {
            const results = await userClient.searchPosts(team.id, 'findme', false);
            return results.order.length > 0;
        },
        {timeout: 30000, intervalBetweenAttempts: 1000},
    );

    // # Search for text in the attachment
    await channelsPage.searchFor('findme');

    // * The search results contain the attachment text
    await expect(channelsPage.searchResultsContainer.getByText(id)).toBeVisible();
    await expect(channelsPage.searchResultsContainer.getByText('Findme.')).toBeVisible();
});
