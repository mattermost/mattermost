// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import {expect, test, testConfig, postIncomingWebhook} from '@mattermost/playwright-lib';

/**
 * @objective Verify that the "Lock to this channel" webhook setting rejects posts to other channels when enabled
 * and allows them when disabled.
 */
test(
    'MM-T623 Lock to this channel on webhook configuration works',
    {tag: ['@integrations', '@incoming_webhook']},
    async ({pw}) => {
        const {adminClient, adminUser, team} = await pw.initSetup();
        const defaultChannel = await adminClient.getChannelByName(team.id, 'town-square');
        const hook = await adminClient.createIncomingWebhook({
            channel_id: defaultChannel.id,
            channel_locked: false,
            description: 'Incoming webhook - setting',
            display_name: 'webhook-setting',
        });
        const otherChannel = await adminClient.createChannel(
            pw.random.channel({teamId: team.id, name: 'other-channel', displayName: 'Other Channel', unique: true}),
        );

        const hookUrl = `${testConfig.baseURL}/hooks/${hook.id}`;
        const postHook = (text: string) => postIncomingWebhook(hookUrl, {channel: otherChannel.name, text});

        const {channelsPage, page} = await pw.testBrowser.login(adminUser!);

        const setLock = async (lock: boolean) => {
            await page.goto(`/${team.name}/integrations/incoming_webhooks/edit?id=${hook.id}`);
            await expect(page.getByLabel('Lock to this channel')).toBeVisible();
            if (lock) {
                await page.getByLabel('Lock to this channel').check();
            } else {
                await page.getByLabel('Lock to this channel').uncheck();
            }
            await page.getByRole('button', {name: 'Update'}).click();
            await expect(page).toHaveURL(new RegExp(`/${team.name}/integrations/incoming_webhooks$`));
        };

        // # Post the first incoming webhook to the other channel
        const text1 = `${pw.random.id()} - this is from incoming webhook`;
        expect((await postHook(text1)).ok).toBe(true);

        // * The message appears in the other channel
        await channelsPage.goto(team.name, otherChannel.name);
        await channelsPage.toBeVisible();
        await expect(channelsPage.centerView.container.getByText(text1, {exact: true})).toBeVisible();

        // # Edit webhook to lock into the original channel
        await setLock(true);

        // # Try to post a second incoming webhook
        const text2 = `${pw.random.id()} - this is from incoming webhook`;
        const rejected = await postHook(text2);

        // * It is rejected with a forbidden status; the server reports a generic payload error and logs the channel detail
        expect(rejected.status).toBe(403);
        expect((await rejected.json()).message).toMatch(
            /^Failed to handle the payload of media type application\/json/,
        );

        // # Edit webhook to not lock into the channel and retry
        await setLock(false);
        expect((await postHook(text2)).ok).toBe(true);

        // * The second message appears in the other channel
        await channelsPage.goto(team.name, otherChannel.name);
        await channelsPage.toBeVisible();
        await expect(channelsPage.centerView.container.getByText(text2, {exact: true})).toBeVisible();
    },
);
