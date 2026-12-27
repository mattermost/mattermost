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

/**
 * @objective Verify an interactive button whose integration URL fails shows the integration error on the post.
 */
test('MM-65023 should display error message when action button fails', {tag: '@interactive_menu'}, async ({pw}) => {
    const pretext = `Action error ${pw.random.id()}`;
    const {user, team, channel, webhook} = await setupMenuChannel(pw);

    // # Post a button that calls an address nothing can reach
    const {channelsPage} = await openChannel(pw, user, team.name, channel.name);
    await postIncomingWebhook(webhook.id, {
        attachments: [
            {
                pretext,
                actions: [
                    {
                        name: 'Error Button 1',
                        tooltip: 'This button will trigger an error',
                        integration: {
                            url: 'http://invalid-url-test1.example.com/fail',
                            context: {action: 'trigger_error_test1'},
                        },
                    },
                ],
            },
        ],
    });
    const post = await channelsPage.centerView.getPostByText(pretext);

    // # Click the button
    await post.container.getByRole('button', {name: 'Error Button 1'}).click();

    // * Verify the post shows the integration error
    await expect(post.container.locator('.has-error .control-label')).toContainText('Action integration error.', {
        timeout: 20000,
    });
});

/**
 * @objective Verify a successful interactive button clears the error left by a failed button on the same post.
 */
test(
    'MM-65023 should clear error message when successful action is triggered',
    {tag: '@interactive_menu'},
    async ({pw, request}) => {
        await requireWebhook(request);
        const pretext = `Action clear ${pw.random.id()}`;
        const {user, team, adminClient, channel, webhook} = await setupMenuChannel(pw);
        await disableCollapsedThreads(adminClient);

        // # Post a failing button and a button the webhook sidecar can answer
        const {channelsPage} = await openChannel(pw, user, team.name, channel.name);
        await postIncomingWebhook(webhook.id, {
            attachments: [
                {
                    pretext,
                    actions: [
                        {
                            name: 'Error Button',
                            integration: {
                                url: 'http://invalid-url-test2.example.com/fail',
                                context: {action: 'trigger_error_test2'},
                            },
                        },
                        {
                            name: 'Success Button',
                            integration: {
                                url: `${testConfig.webhookInternalUrl}/slack_compatible_message_response`,
                                context: {
                                    action: 'show_spoiler',
                                    spoiler: 'a < a | b > a',
                                    skipSlackParsing: true,
                                },
                            },
                        },
                    ],
                },
            ],
        });
        const post = await channelsPage.centerView.getPostByText(pretext);

        // # Click the failing button
        await post.container.getByRole('button', {name: 'Error Button'}).click();

        // * Verify the error is shown on that post
        await expect(post.container.locator('.has-error .control-label')).toContainText('Action integration error.', {
            timeout: 20000,
        });

        // # Click the successful button
        await post.container.getByRole('button', {name: 'Success Button'}).click();

        // * Verify the ephemeral reply arrives and the error is gone
        await expect(channelsPage.centerView.postViews.filter({hasText: 'a < a | b > a'}).last()).toBeVisible();
        await expect(post.container.locator('.has-error')).toHaveCount(0);
    },
);

/**
 * @objective Verify hovering an interactive button shows its tooltip.
 */
test('MM-65023 should display tooltip on action button hover', {tag: '@interactive_menu'}, async ({pw}) => {
    const pretext = `Action tooltip ${pw.random.id()}`;
    const {user, team, channel, webhook} = await setupMenuChannel(pw);

    // # Post a button that carries a tooltip
    const {channelsPage, page} = await openChannel(pw, user, team.name, channel.name);
    await postIncomingWebhook(webhook.id, {
        attachments: [
            {
                pretext,
                actions: [
                    {
                        name: 'Button with Tooltip',
                        tooltip: 'This is a helpful tooltip',
                        integration: {
                            url: `${testConfig.webhookInternalUrl}/message_menus`,
                            context: {action: 'tooltip_test'},
                        },
                    },
                ],
            },
        ],
    });
    const post = await channelsPage.centerView.getPostByText(pretext);

    // # Hover the button
    await post.container.getByRole('button', {name: 'Button with Tooltip'}).hover();

    // * Verify the tooltip shows the button's hint
    await expect(page.getByRole('tooltip')).toContainText('This is a helpful tooltip');
});
