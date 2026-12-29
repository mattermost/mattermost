// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import {expect, sendIncomingWebhook, test, testConfig} from '@mattermost/playwright-lib';

test.describe('Interactive mm_blocks (incoming webhook button)', () => {
    test(
        'external mm_blocks button reaches webhook sidecar and shows ephemeral response',
        {tag: ['@interactive_messages', '@mm_blocks', '@incoming_webhook', '@external_service']},
        async ({pw, request}) => {
            await pw.requireWebhook(request);

            const {team, user, adminClient} = await pw.initSetup();

            const channels = await adminClient.getMyChannels(team.id);
            const townSquare = channels.find((ch) => ch.name === 'town-square');
            if (!townSquare) {
                throw new Error('Town Square channel not found');
            }

            const webhook = await adminClient.createIncomingWebhook({
                channel_id: townSquare.id,
                display_name: 'Playwright mm_blocks integration',
            });

            const integrationUrl = `${testConfig.webhookInternalUrl}/mm_blocks_integration`;

            await sendIncomingWebhook(webhook.id, {
                text: 'E2E mm_blocks external integration',
                props: {
                    mm_blocks: [
                        {type: 'text', text: 'Click the button to call the local webhook test server.'},
                        {
                            type: 'button',
                            text: 'Ping integration',
                            style: 'primary',
                            action_id: 'pw_mm_blocks_integration',
                        },
                    ],
                    mm_blocks_actions: {
                        pw_mm_blocks_integration: {
                            type: 'external',
                            url: integrationUrl,
                            context: {},
                        },
                    },
                },
            });

            const {channelsPage} = await pw.testBrowser.login(user);
            await channelsPage.goto(team.name, 'town-square');
            await channelsPage.toBeVisible();

            const lastPost = await channelsPage.getLastPost();
            await lastPost.toBeVisible();
            await lastPost.container.getByRole('button', {name: 'Ping integration'}).click();

            // With Collapsed Reply Threads (CRT) on, integration ephemerals carry root_id and are not inserted into
            // the main channel post list (postsInChannel), so assert the ephemeral in the thread panel.
            // Do not rely on a "1 reply" summary: it may not get an accessible name for ephemeral-only children;
            // use the post's Reply control (matches the product UI and is locale-stable in en tests).
            const replyOnRoot = lastPost.container.getByRole('button', {name: 'reply'});
            await expect(replyOnRoot).toBeVisible();
            await replyOnRoot.click();

            const threadPanel = channelsPage.page.getByRole('region', {name: /Thread/});
            await expect(threadPanel).toBeVisible();

            await expect(threadPanel.getByText('(Only visible to you)', {exact: true})).toBeVisible();
            await expect(threadPanel.getByText(/Playwright mm_blocks integration OK \(user:/)).toBeVisible();
        },
    );

    test(
        'external mm_blocks button applies integration update to webhook post',
        {tag: ['@interactive_messages', '@mm_blocks', '@incoming_webhook', '@external_service']},
        async ({pw, request}) => {
            await pw.requireWebhook(request);

            const {team, user, adminClient} = await pw.initSetup();

            const channels = await adminClient.getMyChannels(team.id);
            const townSquare = channels.find((ch) => ch.name === 'town-square');
            if (!townSquare) {
                throw new Error('Town Square channel not found');
            }

            const webhook = await adminClient.createIncomingWebhook({
                channel_id: townSquare.id,
                display_name: 'Playwright mm_blocks update',
            });

            const integrationUrl = `${testConfig.webhookInternalUrl}/mm_blocks_integration_update`;

            await sendIncomingWebhook(webhook.id, {
                text: 'E2E mm_blocks before apply update',
                props: {
                    mm_blocks: [
                        {type: 'text', text: 'Tap apply to run the update integration.'},
                        {
                            type: 'button',
                            text: 'Apply update',
                            style: 'primary',
                            action_id: 'pw_mm_blocks_apply_update',
                        },
                    ],
                    mm_blocks_actions: {
                        pw_mm_blocks_apply_update: {
                            type: 'external',
                            url: integrationUrl,
                            context: {},
                        },
                    },
                },
            });

            const {channelsPage} = await pw.testBrowser.login(user);
            await channelsPage.goto(team.name, 'town-square');
            await channelsPage.toBeVisible();

            const lastPost = await channelsPage.getLastPost();
            await lastPost.toBeVisible();
            await lastPost.container.getByRole('button', {name: 'Apply update'}).click();

            await expect(lastPost.container.getByText('PLAYWRIGHT_MM_BLOCKS_UPDATED')).toBeVisible();
        },
    );

    test(
        'incoming webhook mm_blocks username override persists after integration update',
        {tag: ['@interactive_messages', '@mm_blocks', '@incoming_webhook', '@external_service']},
        async ({pw, request}) => {
            await pw.requireWebhook(request);

            const {team, user, adminClient} = await pw.initSetup();
            await adminClient.patchConfig({ServiceSettings: {EnablePostUsernameOverride: true}});

            const channels = await adminClient.getMyChannels(team.id);
            const townSquare = channels.find((ch) => ch.name === 'town-square');
            if (!townSquare) {
                throw new Error('Town Square channel not found');
            }

            const webhook = await adminClient.createIncomingWebhook({
                channel_id: townSquare.id,
                display_name: 'Playwright mm_blocks override author',
            });

            const overrideAuthorName = 'Playwright mm_blocks override';
            const marker = `E2E mm_blocks override author ${pw.random.id()}`;
            const integrationUrl = `${testConfig.webhookInternalUrl}/mm_blocks_integration_update`;

            await sendIncomingWebhook(webhook.id, {
                username: overrideAuthorName,
                text: marker,
                props: {
                    mm_blocks: [
                        {type: 'text', text: 'Tap apply; author label must stay overridden.'},
                        {
                            type: 'button',
                            text: 'Apply update',
                            style: 'primary',
                            action_id: 'pw_mm_blocks_apply_update_override',
                        },
                    ],
                    mm_blocks_actions: {
                        pw_mm_blocks_apply_update_override: {
                            type: 'external',
                            url: integrationUrl,
                            context: {},
                        },
                    },
                },
            });

            const {channelsPage} = await pw.testBrowser.login(user);
            await channelsPage.goto(team.name, 'town-square');
            await channelsPage.toBeVisible();

            const lastPost = await channelsPage.getLastPost();
            await lastPost.toBeVisible();

            const author = lastPost.container.locator('.post__header .user-popover');
            await expect(author).toContainText(overrideAuthorName);

            await lastPost.container.getByRole('button', {name: 'Apply update'}).click();

            const updated = channelsPage.centerView.container
                .getByTestId('postView')
                .filter({hasText: 'PLAYWRIGHT_MM_BLOCKS_UPDATED'})
                .last();
            await expect(updated).toBeVisible();
            await expect(updated.locator('.post__header .user-popover')).toContainText(overrideAuthorName);
        },
    );

    test(
        'external mm_blocks button sends mm_blocks_actions context to integration',
        {tag: ['@interactive_messages', '@mm_blocks', '@incoming_webhook', '@external_service']},
        async ({pw, request}) => {
            await pw.requireWebhook(request);

            const {team, user, adminClient} = await pw.initSetup();

            const channels = await adminClient.getMyChannels(team.id);
            const townSquare = channels.find((ch) => ch.name === 'town-square');
            if (!townSquare) {
                throw new Error('Town Square channel not found');
            }

            const webhook = await adminClient.createIncomingWebhook({
                channel_id: townSquare.id,
                display_name: 'Playwright mm_blocks context',
            });

            const contextMarker = `ctx_${pw.random.id()}`;
            const integrationUrl = `${testConfig.webhookInternalUrl}/mm_blocks_integration_echo_context`;
            const marker = `E2E mm_blocks action_context ${pw.random.id()}`;

            await sendIncomingWebhook(webhook.id, {
                text: marker,
                props: {
                    mm_blocks: [
                        {
                            type: 'text',
                            text: 'Tap the button; the integration should receive mm_blocks_actions.context.',
                        },
                        {
                            type: 'button',
                            text: 'Verify context',
                            style: 'primary',
                            action_id: 'pw_mm_blocks_echo_ctx',
                        },
                    ],
                    mm_blocks_actions: {
                        pw_mm_blocks_echo_ctx: {
                            type: 'external',
                            url: integrationUrl,
                            context: {test_marker: contextMarker},
                        },
                    },
                },
            });

            const {channelsPage} = await pw.testBrowser.login(user);
            await channelsPage.goto(team.name, 'town-square');
            await channelsPage.toBeVisible();

            const lastPost = await channelsPage.getLastPost();
            await lastPost.toBeVisible();
            const anchorPost = lastPost.container;
            await anchorPost.getByRole('button', {name: 'Verify context'}).click();

            await anchorPost.hover();
            await anchorPost.getByRole('button', {name: 'reply'}).click();

            const threadPanel = channelsPage.page.getByRole('region', {name: /Thread/});
            await expect(threadPanel).toBeVisible();

            const integrationEphemeral = threadPanel
                .getByTestId('rhsPostView')
                .filter({hasText: `Playwright mm_blocks context OK (test_marker: ${contextMarker})`});
            await expect(integrationEphemeral).toBeVisible();
            await expect(integrationEphemeral.getByText('(Only visible to you)', {exact: true})).toBeVisible();
        },
    );

    test(
        'mm_blocks openURL action navigates with merged action query',
        {tag: ['@interactive_messages', '@mm_blocks', '@incoming_webhook']},
        async ({pw}) => {
            const {team, user, adminClient} = await pw.initSetup();

            const channels = await adminClient.getMyChannels(team.id);
            const townSquare = channels.find((ch) => ch.name === 'town-square');
            const offTopic = channels.find((ch) => ch.name === 'off-topic');
            if (!townSquare || !offTopic) {
                throw new Error('Town Square or Off-Topic channel not found');
            }

            const webhook = await adminClient.createIncomingWebhook({
                channel_id: townSquare.id,
                display_name: 'Playwright mm_blocks openURL',
            });

            const marker = `E2E mm_blocks openURL ${pw.random.id()}`;
            const targetChannelPath = `/${team.name}/channels/off-topic`;

            await sendIncomingWebhook(webhook.id, {
                text: marker,
                props: {
                    mm_blocks: [
                        {type: 'text', text: 'Use the button to jump to Off-Topic via openURL.'},
                        {
                            type: 'button',
                            text: 'Go to Off-Topic',
                            style: 'primary',
                            action_id: 'pw_mm_blocks_openurl',
                        },
                    ],
                    mm_blocks_actions: {
                        pw_mm_blocks_openurl: {
                            type: 'openURL',
                            url: targetChannelPath,
                            query: {mm_openurl: 'from_action'},
                        },
                    },
                },
            });

            const {channelsPage} = await pw.testBrowser.login(user);
            await channelsPage.goto(team.name, 'town-square');
            await channelsPage.toBeVisible();

            const lastPost = await channelsPage.getLastPost();
            await lastPost.toBeVisible();
            await lastPost.container.getByRole('button', {name: 'Go to Off-Topic'}).click();

            await expect(channelsPage.page).toHaveURL(/\/channels\/off-topic/);
            expect(new URL(channelsPage.page.url()).searchParams.get('mm_openurl')).toBe('from_action');
        },
    );

    test(
        'external mm_blocks button merges mm_blocks_actions query with block query on integration URL',
        {tag: ['@interactive_messages', '@mm_blocks', '@incoming_webhook', '@external_service']},
        async ({pw, request}) => {
            await pw.requireWebhook(request);

            const {team, user, adminClient} = await pw.initSetup();

            const channels = await adminClient.getMyChannels(team.id);
            const townSquare = channels.find((ch) => ch.name === 'town-square');
            if (!townSquare) {
                throw new Error('Town Square channel not found');
            }

            const webhook = await adminClient.createIncomingWebhook({
                channel_id: townSquare.id,
                display_name: 'Playwright mm_blocks button query',
            });

            const integrationUrl = `${testConfig.webhookInternalUrl}/mm_blocks_integration_echo_query`;
            const marker = `E2E mm_blocks button query ${pw.random.id()}`;

            await sendIncomingWebhook(webhook.id, {
                text: marker,
                props: {
                    mm_blocks: [
                        {
                            type: 'text',
                            text: 'Button merges action-level and block-level query into the integration URL.',
                        },
                        {
                            type: 'button',
                            text: 'Run query merge',
                            style: 'primary',
                            action_id: 'pw_mm_blocks_query_btn',
                            query: {cli: 'from_block'},
                        },
                    ],
                    mm_blocks_actions: {
                        pw_mm_blocks_query_btn: {
                            type: 'external',
                            url: integrationUrl,
                            query: {srv: 'from_action'},
                            context: {},
                        },
                    },
                },
            });

            const {channelsPage} = await pw.testBrowser.login(user);
            await channelsPage.goto(team.name, 'town-square');
            await channelsPage.toBeVisible();

            const lastPost = await channelsPage.getLastPost();
            await lastPost.toBeVisible();
            const anchorPost = lastPost.container;
            await anchorPost.getByRole('button', {name: 'Run query merge'}).click();

            await anchorPost.hover();
            const replyOnRoot = anchorPost.getByRole('button', {name: 'reply'});
            await expect(replyOnRoot).toBeVisible();
            await replyOnRoot.click();

            const threadPanel = channelsPage.page.getByRole('region', {name: /Thread/});
            await expect(threadPanel).toBeVisible();

            await expect(
                threadPanel.getByText('Playwright mm_blocks query OK (cli=from_block&srv=from_action)'),
            ).toBeVisible();
            await expect(threadPanel.getByText('(Only visible to you)', {exact: true})).toBeVisible();
        },
    );

    test(
        'external mm_blocks button block query overrides duplicate mm_blocks_actions query keys',
        {tag: ['@interactive_messages', '@mm_blocks', '@incoming_webhook', '@external_service']},
        async ({pw, request}) => {
            await pw.requireWebhook(request);

            const {team, user, adminClient} = await pw.initSetup();

            const channels = await adminClient.getMyChannels(team.id);
            const townSquare = channels.find((ch) => ch.name === 'town-square');
            if (!townSquare) {
                throw new Error('Town Square channel not found');
            }

            const webhook = await adminClient.createIncomingWebhook({
                channel_id: townSquare.id,
                display_name: 'Playwright mm_blocks query override',
            });

            const integrationUrl = `${testConfig.webhookInternalUrl}/mm_blocks_integration_echo_query`;
            const marker = `E2E mm_blocks query override ${pw.random.id()}`;

            await sendIncomingWebhook(webhook.id, {
                text: marker,
                props: {
                    mm_blocks: [
                        {
                            type: 'button',
                            text: 'Override dup key',
                            style: 'primary',
                            action_id: 'pw_mm_blocks_query_override',
                            query: {dup: 'from_block'},
                        },
                    ],
                    mm_blocks_actions: {
                        pw_mm_blocks_query_override: {
                            type: 'external',
                            url: integrationUrl,
                            query: {dup: 'from_action'},
                            context: {},
                        },
                    },
                },
            });

            const {channelsPage} = await pw.testBrowser.login(user);
            await channelsPage.goto(team.name, 'town-square');
            await channelsPage.toBeVisible();

            const lastPost = await channelsPage.getLastPost();
            await lastPost.toBeVisible();
            const anchorPost = lastPost.container;
            await anchorPost.getByRole('button', {name: 'Override dup key'}).click();

            await anchorPost.hover();
            await anchorPost.getByRole('button', {name: 'reply'}).click();

            const threadPanel = channelsPage.page.getByRole('region', {name: /Thread/});
            await expect(threadPanel.getByText('Playwright mm_blocks query OK (dup=from_block)')).toBeVisible();
        },
    );
});
