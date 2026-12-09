// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import {expect, test, testConfig} from '@mattermost/playwright-lib';

import {
    disableCollapsedThreads,
    openChannel,
    postIncomingWebhook,
    requireWebhook,
    setupMenuChannel,
} from './menu_helpers';

const spoiler = 'a < a | b > a';

/**
 * @objective Verify an interactive button renders its reply as literal text or as a Slack-style link based on skip_slack_parsing.
 */
test(
    'Interactive button parses Slack markdown when skip_slack_parsing is false',
    {tag: '@interactive_menu'},
    async ({pw, request}) => {
        await requireWebhook(request);
        const pretext = `Slack parse ${pw.random.id()}`;
        const {user, team, adminClient, channel, webhook} = await setupMenuChannel(pw);
        await disableCollapsedThreads(adminClient);

        // # Post Skip Parsing and Do Parsing buttons
        const {channelsPage} = await openChannel(pw, user, team.name, channel.name);
        await postIncomingWebhook(webhook.id, {
            attachments: [
                {
                    pretext,
                    actions: [
                        {
                            name: 'Skip Parsing',
                            integration: {
                                url: `${testConfig.webhookInternalUrl}/slack_compatible_message_response`,
                                context: {action: 'show_spoiler', spoiler, skipSlackParsing: true},
                            },
                        },
                        {
                            name: 'Do Parsing',
                            integration: {
                                url: `${testConfig.webhookInternalUrl}/slack_compatible_message_response`,
                                context: {action: 'show_spoiler', spoiler, skipSlackParsing: false},
                            },
                        },
                    ],
                },
            ],
        });
        const buttons = await channelsPage.centerView.getPostByText(pretext);

        // # Click Skip Parsing
        await buttons.container.getByRole('button', {name: 'Skip Parsing'}).click();

        // * Verify the reply keeps the angle-bracket text and has no link
        const literal = channelsPage.centerView.postViews.filter({hasText: spoiler}).last();
        await expect(literal).toBeVisible();
        await expect(literal.locator('a.markdown__link')).toHaveCount(0);

        // # Click Do Parsing
        await buttons.container.getByRole('button', {name: 'Do Parsing'}).click();

        // * Verify the reply renders the Slack link
        const link = channelsPage.centerView.container.locator('a.markdown__link').filter({hasText: 'b'}).last();
        await expect(link).toBeVisible();
        await expect(link).toHaveAttribute('href', /a/);
    },
);
