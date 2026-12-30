// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import {expect, test} from '@mattermost/playwright-lib';

/**
 * @objective Verify that the incoming webhooks page of a team lists only the webhooks created in that team.
 */
test(
    'MM-T644 Integrations display on team where they were created',
    {tag: ['@integrations', '@incoming_webhook']},
    async ({pw}) => {
        // # Create two teams, each with an incoming webhook
        const setupA = await pw.initSetup();
        const setupB = await pw.initSetup();
        for (const [setup, displayName] of [
            [setupA, 'Team A Webhook'],
            [setupB, 'Team B Webhook'],
        ] as const) {
            const channel = await setup.adminClient.getChannelByName(setup.team.id, 'town-square');
            await setup.adminClient.createIncomingWebhook({channel_id: channel.id, display_name: displayName});
        }

        const {integrationsPage} = await pw.testBrowser.login(setupA.adminUser!);
        const {list} = integrationsPage;

        // # Visit Team B incoming webhooks page
        await integrationsPage.gotoSection(setupB.team.name, 'incomingWebhooks');

        // * Only the Team B webhook is listed
        await expect(list.text('Team B Webhook')).toBeVisible();
        await expect(list.text('Team A Webhook')).toHaveCount(0);

        // # Visit Team A incoming webhooks page
        await integrationsPage.gotoSection(setupA.team.name, 'incomingWebhooks');

        // * Only the Team A webhook is listed
        await expect(list.text('Team A Webhook')).toBeVisible();
        await expect(list.text('Team B Webhook')).toHaveCount(0);
    },
);
