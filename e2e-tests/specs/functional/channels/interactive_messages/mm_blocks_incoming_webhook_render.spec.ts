// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import {expect, sendIncomingWebhook, test} from '@mattermost/playwright-lib';

test.describe('Interactive mm_blocks (incoming webhook render)', () => {
    test(
        'renders mm_blocks payload without message text from an incoming webhook',
        {tag: ['@interactive_messages', '@mm_blocks', '@incoming_webhook']},
        async ({pw}) => {
            const {team, user, adminClient} = await pw.initSetup();

            const channels = await adminClient.getMyChannels(team.id);
            const townSquare = channels.find((ch) => ch.name === 'town-square');
            if (!townSquare) {
                throw new Error('Town Square channel not found');
            }

            const webhook = await adminClient.createIncomingWebhook({
                channel_id: townSquare.id,
                display_name: 'Playwright mm_blocks no message text',
            });

            const blockText = `E2E mm_blocks without message ${pw.random.id()}`;

            await sendIncomingWebhook(webhook.id, {
                props: {
                    mm_blocks: [{type: 'text', text: blockText}],
                },
            });

            const {channelsPage} = await pw.testBrowser.login(user);
            await channelsPage.goto(team.name, 'town-square');
            await channelsPage.toBeVisible();

            const lastPost = await channelsPage.getLastPost();
            await lastPost.toBeVisible();
            await expect(lastPost.container.locator('.mm-blocks')).toBeVisible();
            await expect(lastPost.container.getByText(blockText)).toBeVisible();
        },
    );

    test(
        'renders native mm_blocks payload from an incoming webhook',
        {tag: ['@interactive_messages', '@mm_blocks', '@incoming_webhook']},
        async ({pw}) => {
            const {team, user, adminClient} = await pw.initSetup();

            const channels = await adminClient.getMyChannels(team.id);
            const townSquare = channels.find((ch) => ch.name === 'town-square');
            if (!townSquare) {
                throw new Error('Town Square channel not found');
            }

            const webhook = await adminClient.createIncomingWebhook({
                channel_id: townSquare.id,
                display_name: 'Playwright mm_blocks render',
            });

            await sendIncomingWebhook(webhook.id, {
                text: 'E2E mm_blocks (native props)',
                props: {
                    mm_blocks: [
                        {type: 'text', text: 'Hello from **Playwright** mm_blocks.'},
                        {type: 'divider'},
                        {type: 'text', text: 'Second line after divider.'},
                    ],
                },
            });

            const {channelsPage} = await pw.testBrowser.login(user);
            await channelsPage.goto(team.name, 'town-square');
            await channelsPage.toBeVisible();

            const lastPost = await channelsPage.getLastPost();
            await lastPost.toBeVisible();
            await expect(lastPost.container.locator('.mm-blocks')).toBeVisible();
            await expect(lastPost.container.getByText('Second line after divider.')).toBeVisible();
        },
    );

    test(
        'mm_blocks disabled button is not enabled for interaction',
        {tag: ['@interactive_messages', '@mm_blocks', '@incoming_webhook']},
        async ({pw}) => {
            const {team, user, adminClient} = await pw.initSetup();

            const channels = await adminClient.getMyChannels(team.id);
            const townSquare = channels.find((ch) => ch.name === 'town-square');
            if (!townSquare) {
                throw new Error('Town Square channel not found');
            }

            const webhook = await adminClient.createIncomingWebhook({
                channel_id: townSquare.id,
                display_name: 'Playwright mm_blocks disabled',
            });

            const marker = `E2E mm_blocks disabled ${pw.random.id()}`;

            await sendIncomingWebhook(webhook.id, {
                text: marker,
                props: {
                    mm_blocks: [
                        {type: 'text', text: 'The following control must stay disabled.'},
                        {
                            type: 'button',
                            text: 'Disabled action',
                            style: 'primary',
                            action_id: 'pw_mm_blocks_disabled_inert',
                            disabled: true,
                        },
                    ],
                },
            });

            const {channelsPage} = await pw.testBrowser.login(user);
            await channelsPage.goto(team.name, 'town-square');
            await channelsPage.toBeVisible();

            const lastPost = await channelsPage.getLastPost();
            await lastPost.toBeVisible();

            const disabledButton = lastPost.container.getByRole('button', {name: 'Disabled action'});
            await expect(disabledButton).toBeVisible();
            await expect(disabledButton).toBeDisabled();
        },
    );

    test(
        'mm_blocks omits malformed entries and keeps rendering valid blocks',
        {tag: ['@interactive_messages', '@mm_blocks', '@incoming_webhook']},
        async ({pw}) => {
            const {team, user, adminClient} = await pw.initSetup();

            const channels = await adminClient.getMyChannels(team.id);
            const townSquare = channels.find((ch) => ch.name === 'town-square');
            if (!townSquare) {
                throw new Error('Town Square channel not found');
            }

            const webhook = await adminClient.createIncomingWebhook({
                channel_id: townSquare.id,
                display_name: 'Playwright mm_blocks malformed',
            });

            const id = pw.random.id();
            const marker = `E2E mm_blocks malformed ${id}`;
            const goodA = `MM_OK_A_${id}`;
            const goodB = `MM_OK_B_${id}`;
            const goodC = `MM_OK_C_${id}`;
            const goodD = `MM_OK_D_${id}`;

            const malformedBlocks: unknown[] = [
                {type: 'text', text: goodA},
                null,
                'not-a-block-object',
                {type: 'text', text: {nested: 'object-instead-of-string'}},
                {type: 'text', text: goodB},
                {type: 404},
                {type: 'unknown_block_kind', text: 'dropped'},
                {type: 'text', text: 'x', is_subtle: 'not-a-boolean'},
                {type: 'text', text: 'y', extra_field: true},
                {type: 'divider', invalid: 'extra-keys'},
                {type: 'container', content: 'string-instead-of-array'},
                {type: 'static_select', placeholder: 'p', options: {not: 'array'}},
                {
                    type: 'collapsible',
                    header: 'string-instead-of-array',
                    content: [{type: 'text', text: 'inner'}],
                },
                {type: 'button', text: 'missing action_id'},
                {type: 'image', url: 99999, alt_text: 'url-not-string'},
                {type: 'column_set', columns: 'not-array'},
                {type: 'column', items: 'not-array', width: 'auto'},
                {type: 'divider'},
                {type: 'text', text: goodC},
                {type: 'text', text: goodD},
            ];

            await sendIncomingWebhook(webhook.id, {
                text: marker,
                props: {
                    mm_blocks: malformedBlocks,
                },
            });

            const {channelsPage} = await pw.testBrowser.login(user);
            await channelsPage.goto(team.name, 'town-square');
            await channelsPage.toBeVisible();

            const lastPost = await channelsPage.getLastPost();
            await lastPost.toBeVisible();
            await expect(lastPost.container.locator('.mm-blocks')).toBeVisible();

            await expect(lastPost.container.getByText(goodA)).toBeVisible();
            await expect(lastPost.container.getByText(goodB)).toBeVisible();
            await expect(lastPost.container.getByText(goodC)).toBeVisible();
            await expect(lastPost.container.getByText(goodD)).toBeVisible();

            await expect(lastPost.container.getByText('nested')).not.toBeVisible();
            await expect(lastPost.container.getByText('inner')).not.toBeVisible();
            await expect(lastPost.container.getByRole('button', {name: 'missing action_id'})).not.toBeVisible();
        },
    );

    test(
        'mm_blocks collapsible defaults to collapsed and toggles open and closed',
        {tag: ['@interactive_messages', '@mm_blocks', '@incoming_webhook']},
        async ({pw}) => {
            const {team, user, adminClient} = await pw.initSetup();

            const channels = await adminClient.getMyChannels(team.id);
            const townSquare = channels.find((ch) => ch.name === 'town-square');
            if (!townSquare) {
                throw new Error('Town Square channel not found');
            }

            const webhook = await adminClient.createIncomingWebhook({
                channel_id: townSquare.id,
                display_name: 'Playwright mm_blocks collapsible',
            });

            const marker = `E2E mm_blocks collapsible default ${pw.random.id()}`;
            const headerLabel = `PW collapsible header ${pw.random.id()}`;
            const bodyLabel = `PW collapsible body ${pw.random.id()}`;

            await sendIncomingWebhook(webhook.id, {
                text: marker,
                props: {
                    mm_blocks: [
                        {
                            type: 'collapsible',
                            header: [{type: 'text', text: headerLabel}],
                            content: [{type: 'text', text: bodyLabel}],
                        },
                    ],
                },
            });

            const {channelsPage} = await pw.testBrowser.login(user);
            await channelsPage.goto(team.name, 'town-square');
            await channelsPage.toBeVisible();

            const lastPost = await channelsPage.getLastPost();
            await lastPost.toBeVisible();

            const collapsible = lastPost.container.locator('.mm-blocks-collapsible');
            await expect(collapsible).toBeVisible();

            // Chevron is the named toggle control; header text lives in a sibling region (layout_blocks.tsx).
            const toggle = collapsible.locator('.mm-blocks-collapsible-header__toggle');
            const content = collapsible.locator('.mm-blocks-collapsible-content');
            await expect(toggle).toBeVisible();
            await expect(collapsible.getByText(headerLabel)).toBeVisible();
            await expect(toggle).toHaveAttribute('aria-expanded', 'false');
            // Collapsed body stays in the DOM for animation; visibility is via aria-hidden + max-height.
            await expect(content).toHaveAttribute('aria-hidden', 'true');

            await toggle.click();
            await expect(toggle).toHaveAttribute('aria-expanded', 'true');
            await expect(content).toHaveAttribute('aria-hidden', 'false');
            await expect(collapsible.getByText(bodyLabel)).toBeVisible();

            await toggle.click();
            await expect(toggle).toHaveAttribute('aria-expanded', 'false');
            await expect(content).toHaveAttribute('aria-hidden', 'true');
        },
    );

    test(
        'mm_blocks collapsible with collapsed false starts expanded and toggles closed',
        {tag: ['@interactive_messages', '@mm_blocks', '@incoming_webhook']},
        async ({pw}) => {
            const {team, user, adminClient} = await pw.initSetup();

            const channels = await adminClient.getMyChannels(team.id);
            const townSquare = channels.find((ch) => ch.name === 'town-square');
            if (!townSquare) {
                throw new Error('Town Square channel not found');
            }

            const webhook = await adminClient.createIncomingWebhook({
                channel_id: townSquare.id,
                display_name: 'Playwright mm_blocks collapsible expanded',
            });

            const marker = `E2E mm_blocks collapsible expanded ${pw.random.id()}`;
            const headerLabel = `PW collapsible open header ${pw.random.id()}`;
            const bodyLabel = `PW collapsible open body ${pw.random.id()}`;

            await sendIncomingWebhook(webhook.id, {
                text: marker,
                props: {
                    mm_blocks: [
                        {
                            type: 'collapsible',
                            collapsed: false,
                            header: [{type: 'text', text: headerLabel}],
                            content: [{type: 'text', text: bodyLabel}],
                        },
                    ],
                },
            });

            const {channelsPage} = await pw.testBrowser.login(user);
            await channelsPage.goto(team.name, 'town-square');
            await channelsPage.toBeVisible();

            const lastPost = await channelsPage.getLastPost();
            await lastPost.toBeVisible();

            const collapsible = lastPost.container.locator('.mm-blocks-collapsible');
            const toggle = collapsible.locator('.mm-blocks-collapsible-header__toggle');
            const content = collapsible.locator('.mm-blocks-collapsible-content');

            await expect(collapsible.getByText(headerLabel)).toBeVisible();
            await expect(toggle).toHaveAttribute('aria-expanded', 'true');
            await expect(content).toHaveAttribute('aria-hidden', 'false');
            await expect(collapsible.getByText(bodyLabel)).toBeVisible();

            await toggle.click();
            await expect(toggle).toHaveAttribute('aria-expanded', 'false');
            await expect(content).toHaveAttribute('aria-hidden', 'true');

            await toggle.click();
            await expect(toggle).toHaveAttribute('aria-expanded', 'true');
            await expect(content).toHaveAttribute('aria-hidden', 'false');
            await expect(collapsible.getByText(bodyLabel)).toBeVisible();
        },
    );
});
