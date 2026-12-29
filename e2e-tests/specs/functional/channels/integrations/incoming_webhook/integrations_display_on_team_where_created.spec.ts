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

        const {page} = await pw.testBrowser.login(setupA.adminUser!);

        // # Visit Team B incoming webhooks page
        await page.goto(`/${setupB.team.name}/integrations/incoming_webhooks`);

        // * Only the Team B webhook is listed
        await expect(page.getByText('Team B Webhook')).toBeVisible();
        await expect(page.getByText('Team A Webhook')).toHaveCount(0);

        // # Visit Team A incoming webhooks page
        await page.goto(`/${setupA.team.name}/integrations/incoming_webhooks`);

        // * Only the Team A webhook is listed
        await expect(page.getByText('Team A Webhook')).toBeVisible();
        await expect(page.getByText('Team B Webhook')).toHaveCount(0);
    },
);
