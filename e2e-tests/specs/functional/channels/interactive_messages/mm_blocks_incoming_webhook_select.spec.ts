// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import {expect, sendIncomingWebhook, test, testConfig} from '@mattermost/playwright-lib';

test.describe('Interactive mm_blocks (incoming webhook select)', () => {
    test(
        'external mm_blocks static_select sends selected_option to integration',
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
                display_name: 'Playwright mm_blocks static_select',
            });

            const integrationUrl = `${testConfig.webhookInternalUrl}/mm_blocks_integration_static_select`;
            const marker = `E2E mm_blocks static_select ${pw.random.id()}`;

            await sendIncomingWebhook(webhook.id, {
                text: marker,
                props: {
                    mm_blocks: [
                        {type: 'text', text: 'Choose a menu option to verify selected_option is POSTed.'},
                        {
                            type: 'static_select',
                            action_id: 'pw_mm_blocks_static_select',
                            placeholder: 'Pick a region',
                            options: [
                                {text: 'North', value: 'opt_north'},
                                {text: 'South', value: 'opt_south'},
                            ],
                        },
                    ],
                    mm_blocks_actions: {
                        pw_mm_blocks_static_select: {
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
            const anchorPost = lastPost.container;

            await anchorPost.hover();
            const replyOnRoot = anchorPost.getByRole('button', {name: 'reply'});
            await expect(replyOnRoot).toBeVisible();
            await replyOnRoot.click();

            const threadPanel = channelsPage.page.getByRole('region', {name: /Thread/});
            await expect(threadPanel).toBeVisible();

            // CRT: root + mm_blocks live in RHS thread rows (`rhsPostView`), not center `postView`.
            const rootInThread = threadPanel.getByTestId('rhsPostView').filter({hasText: marker}).last();
            await expect(rootInThread).toBeVisible();

            const regionSelect = rootInThread.getByRole('combobox', {name: 'Pick a region'});
            await expect(regionSelect).toBeVisible();
            await regionSelect.click();
            await regionSelect.fill('Sou');

            await channelsPage.page.getByRole('option', {name: 'South'}).click();

            const integrationEphemeral = threadPanel
                .getByTestId('rhsPostView')
                .filter({hasText: /Playwright mm_blocks static_select OK \(selected_option: opt_south\)/});
            await expect(integrationEphemeral).toBeVisible();
            await expect(integrationEphemeral.getByText('(Only visible to you)', {exact: true})).toBeVisible();
        },
    );

    test(
        'external mm_blocks static_select data_source users sends selected user id to integration',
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
                display_name: 'Playwright mm_blocks static_select users',
            });

            const integrationUrl = `${testConfig.webhookInternalUrl}/mm_blocks_integration_static_select`;
            const marker = `E2E mm_blocks static_select users ${pw.random.id()}`;

            await sendIncomingWebhook(webhook.id, {
                text: marker,
                props: {
                    mm_blocks: [
                        {type: 'text', text: 'Pick a user; selected_option should be the user id.'},
                        {
                            type: 'static_select',
                            action_id: 'pw_mm_blocks_ds_users',
                            placeholder: 'Pick a user',
                            data_source: 'users',
                        },
                    ],
                    mm_blocks_actions: {
                        pw_mm_blocks_ds_users: {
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
            const anchorPost = lastPost.container;

            await anchorPost.hover();
            const replyOnRoot = anchorPost.getByRole('button', {name: 'reply'});
            await expect(replyOnRoot).toBeVisible();
            await replyOnRoot.click();

            const threadPanel = channelsPage.page.getByRole('region', {name: /Thread/});
            await expect(threadPanel).toBeVisible();

            const rootInThread = threadPanel.getByTestId('rhsPostView').filter({hasText: marker}).last();
            await expect(rootInThread).toBeVisible();

            const userSelect = rootInThread.getByRole('combobox', {name: 'Pick a user'});
            await expect(userSelect).toBeVisible();
            await userSelect.click();
            await userSelect.fill(user.username);
            await channelsPage.page
                .getByRole('option')
                .filter({hasText: new RegExp(`@${user.username}\\b`)})
                .first()
                .click();

            const integrationEphemeral = threadPanel.getByTestId('rhsPostView').filter({
                hasText: new RegExp(`Playwright mm_blocks static_select OK \\(selected_option: ${user.id}\\)`),
            });
            await expect(integrationEphemeral).toBeVisible();
            await expect(integrationEphemeral.getByText('(Only visible to you)', {exact: true})).toBeVisible();
        },
    );

    test(
        'external mm_blocks static_select data_source channels sends selected channel id to integration',
        {tag: ['@interactive_messages', '@mm_blocks', '@incoming_webhook', '@external_service']},
        async ({pw, request}) => {
            await pw.requireWebhook(request);

            const {adminClient, team, user} = await pw.initSetup();

            const channels = await adminClient.getMyChannels(team.id);
            const townSquare = channels.find((ch) => ch.name === 'town-square');
            if (!townSquare) {
                throw new Error('Town Square channel not found');
            }

            const webhook = await adminClient.createIncomingWebhook({
                channel_id: townSquare.id,
                display_name: 'Playwright mm_blocks static_select channels',
            });

            const integrationUrl = `${testConfig.webhookInternalUrl}/mm_blocks_integration_static_select`;
            const marker = `E2E mm_blocks static_select channels ${pw.random.id()}`;

            await sendIncomingWebhook(webhook.id, {
                text: marker,
                props: {
                    mm_blocks: [
                        {type: 'text', text: 'Pick a channel; selected_option should be the channel id.'},
                        {
                            type: 'static_select',
                            action_id: 'pw_mm_blocks_ds_channels',
                            placeholder: 'Pick a channel',
                            data_source: 'channels',
                        },
                    ],
                    mm_blocks_actions: {
                        pw_mm_blocks_ds_channels: {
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
            const anchorPost = lastPost.container;

            await anchorPost.hover();
            const replyOnRoot = anchorPost.getByRole('button', {name: 'reply'});
            await expect(replyOnRoot).toBeVisible();
            await replyOnRoot.click();

            const threadPanel = channelsPage.page.getByRole('region', {name: /Thread/});
            await expect(threadPanel).toBeVisible();

            const rootInThread = threadPanel.getByTestId('rhsPostView').filter({hasText: marker}).last();
            await expect(rootInThread).toBeVisible();

            const channelSelect = rootInThread.getByRole('combobox', {name: 'Pick a channel'});
            await expect(channelSelect).toBeVisible();
            await channelSelect.click();
            await channelSelect.fill('Town');
            await channelsPage.page
                .getByRole('option', {name: /Town Square/})
                .first()
                .click();

            const integrationEphemeral = threadPanel.getByTestId('rhsPostView').filter({
                hasText: new RegExp(`Playwright mm_blocks static_select OK \\(selected_option: ${townSquare.id}\\)`),
            });
            await expect(integrationEphemeral).toBeVisible();
            await expect(integrationEphemeral.getByText('(Only visible to you)', {exact: true})).toBeVisible();
        },
    );

    test(
        'external mm_blocks static_select merges action and element query on integration URL',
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
                display_name: 'Playwright mm_blocks select query',
            });

            const integrationUrl = `${testConfig.webhookInternalUrl}/mm_blocks_integration_echo_query`;
            const marker = `E2E mm_blocks static_select query ${pw.random.id()}`;

            await sendIncomingWebhook(webhook.id, {
                text: marker,
                props: {
                    mm_blocks: [
                        {type: 'text', text: 'Pick a region; the integration URL should include action + block query.'},
                        {
                            type: 'static_select',
                            action_id: 'pw_mm_blocks_static_select_query',
                            placeholder: 'Pick a region',
                            query: {cli: 'from_block'},
                            options: [
                                {text: 'North', value: 'opt_north'},
                                {text: 'South', value: 'opt_south'},
                            ],
                        },
                    ],
                    mm_blocks_actions: {
                        pw_mm_blocks_static_select_query: {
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

            await anchorPost.hover();
            const replyOnRoot = anchorPost.getByRole('button', {name: 'reply'});
            await expect(replyOnRoot).toBeVisible();
            await replyOnRoot.click();

            const threadPanel = channelsPage.page.getByRole('region', {name: /Thread/});
            await expect(threadPanel).toBeVisible();

            const rootInThread = threadPanel.getByTestId('rhsPostView').filter({hasText: marker}).last();
            await expect(rootInThread).toBeVisible();

            const regionSelect = rootInThread.getByRole('combobox', {name: 'Pick a region'});
            await expect(regionSelect).toBeVisible();
            await regionSelect.click();
            await regionSelect.fill('Nor');
            await channelsPage.page.getByRole('option', {name: 'North'}).click();

            await expect(
                threadPanel.getByText('Playwright mm_blocks query OK (cli=from_block&srv=from_action)'),
            ).toBeVisible();
            await expect(threadPanel.getByText('(Only visible to you)', {exact: true})).toBeVisible();
        },
    );
});
