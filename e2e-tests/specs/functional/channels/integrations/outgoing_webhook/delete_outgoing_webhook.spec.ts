// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import {expect, test} from '@mattermost/playwright-lib';

import {countOutgoingWebhookPayloadPosts, createOutgoingWebhook} from './outgoing_webhook_helpers';

/**
 * @objective Verify a deleted outgoing webhook is removed from the list and its trigger word stops working.
 */
test('MM-T617 Delete outgoing webhook', {tag: '@integrations'}, async ({pw, request}) => {
    await pw.requireWebhook(request);

    const {adminClient, adminUser, team, user} = await pw.initSetup();
    const channel = await adminClient.getChannelByName(team.id, 'town-square');
    const hook = await createOutgoingWebhook(adminClient, team.id, {display_name: 'New Outgoing Webhook'});

    // # Confirm the outgoing webhook is working as a regular user
    const {channelsPage} = await pw.testBrowser.login(user);
    await channelsPage.goto(team.name, channel.name);
    await channelsPage.toBeVisible();
    await channelsPage.centerView.postMessage('testing');
    await channelsPage.centerView.waitUntilLastPostContains('Outgoing Webhook Payload');

    // * The outgoing webhook is active
    expect((await adminClient.getOutgoingWebhook(hook.id)).id).toBe(hook.id);

    // # Delete the outgoing webhook as the sysadmin
    const {page: adminPage} = await pw.testBrowser.login(adminUser!);
    await adminPage.goto(`/${team.name}/integrations/outgoing_webhooks`);
    await adminPage.getByText('Delete', {exact: true}).click();
    await adminPage.locator('#confirmModalButton').click();

    // * The webhook is gone from the list and the API
    await expect(adminPage.getByText('No outgoing webhooks found')).toBeVisible();
    await expect(adminClient.getOutgoingWebhook(hook.id)).rejects.toMatchObject({status_code: 404});

    // # Create a second webhook with another trigger word as a control, then post both trigger words as the regular user
    await createOutgoingWebhook(adminClient, team.id, {
        display_name: 'Control Outgoing Webhook',
        trigger_words: ['control'],
    });
    await channelsPage.centerView.postMessage('testing');
    await channelsPage.centerView.postMessage('control');

    // * Only the control trigger word got a response, so the deleted webhook no longer fires
    await channelsPage.centerView.waitUntilLastPostContains('Outgoing Webhook Payload');
    await expect.poll(() => countOutgoingWebhookPayloadPosts(adminClient, channel.id)).toBe(2);
});
