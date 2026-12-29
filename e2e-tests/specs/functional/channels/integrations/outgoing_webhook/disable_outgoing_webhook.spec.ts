// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import {expect, test} from '@mattermost/playwright-lib';

import {countOutgoingWebhookPayloadPosts, createOutgoingWebhook} from './outgoing_webhook_helpers';

/**
 * Status code of fetching the outgoing webhook: 200 when it is served, the error status otherwise.
 */
async function outgoingWebhookStatus(client: {getOutgoingWebhook: (id: string) => Promise<unknown>}, id: string) {
    return client.getOutgoingWebhook(id).then(
        () => 200,
        (error) => error.status_code as number,
    );
}

/**
 * @objective Verify outgoing webhooks stop triggering when disabled in System Console and work again once re-enabled.
 */
test('MM-T613 Disable outgoing webhooks in System Console', {tag: '@integrations'}, async ({pw, request}) => {
    await pw.requireWebhook(request);

    const {adminClient, adminUser, team} = await pw.initSetup();
    const channel = await adminClient.getChannelByName(team.id, 'town-square');
    const hook = await createOutgoingWebhook(adminClient, team.id, {display_name: 'New Outgoing Webhook'});

    const config = await adminClient.getConfig();
    const original = config.ServiceSettings.EnableOutgoingWebhooks;

    const {channelsPage, page} = await pw.testBrowser.login(adminUser!);

    try {
        // # Confirm the outgoing webhook works with its trigger word
        await channelsPage.goto(team.name, channel.name);
        await channelsPage.toBeVisible();
        await channelsPage.centerView.postMessage('testing');
        await channelsPage.centerView.waitUntilLastPostContains('Outgoing Webhook Payload');

        // * The outgoing webhook is active
        await expect.poll(() => outgoingWebhookStatus(adminClient, hook.id)).toBe(200);

        // # Disable outgoing webhooks from the System Console
        await page.goto('/admin_console/integrations/integration_management');
        await page.getByTestId('ServiceSettings.EnableOutgoingWebhooksfalse').check();
        await page.locator('#saveSetting').click();
        await expect(page.locator('#saveSetting')).toBeDisabled();

        // * The API reports outgoing webhooks as disabled (501)
        await expect.poll(() => outgoingWebhookStatus(adminClient, hook.id)).toBe(501);

        // # Post the trigger word again
        await channelsPage.goto(team.name, channel.name);
        await channelsPage.toBeVisible();
        await channelsPage.centerView.postMessage('testing');

        // # Re-enable outgoing webhooks from the System Console
        await page.goto('/admin_console/integrations/integration_management');
        await page.getByTestId('ServiceSettings.EnableOutgoingWebhookstrue').check();
        await page.locator('#saveSetting').click();
        await expect(page.locator('#saveSetting')).toBeDisabled();

        // * The outgoing webhook is active again
        await expect.poll(() => outgoingWebhookStatus(adminClient, hook.id)).toBe(200);

        // * The trigger word works again
        await channelsPage.goto(team.name, channel.name);
        await channelsPage.toBeVisible();
        await channelsPage.centerView.postMessage('testing');
        await channelsPage.centerView.waitUntilLastPostContains('Outgoing Webhook Payload');

        // * Only the posts made while the webhooks were enabled got a response; the one made while disabled got none
        await expect.poll(() => countOutgoingWebhookPayloadPosts(adminClient, channel.id)).toBe(2);
    } finally {
        await adminClient.patchConfig({ServiceSettings: {EnableOutgoingWebhooks: original}});
    }
});
