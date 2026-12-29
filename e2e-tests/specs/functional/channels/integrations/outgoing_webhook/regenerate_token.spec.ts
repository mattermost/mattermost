// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import {expect, test} from '@mattermost/playwright-lib';

import {createOutgoingWebhook} from './outgoing_webhook_helpers';

/**
 * @objective Verify regenerating an outgoing webhook token replaces the token sent in the webhook payload.
 */
test('MM-T612 Regenerate token', {tag: '@integrations'}, async ({pw, request}) => {
    await pw.requireWebhook(request);

    const {adminClient, adminUser, team} = await pw.initSetup();
    const channel = await adminClient.getChannelByName(team.id, 'town-square');
    await createOutgoingWebhook(adminClient, team.id, {display_name: 'New Outgoing Webhook'});

    const {channelsPage, page} = await pw.testBrowser.login(adminUser!);

    // # Grab the generated token from the outgoing webhooks page
    await page.goto(`/${team.name}/integrations/outgoing_webhooks`);
    const tokenLocator = page.locator('.item-details__token');
    await expect(tokenLocator).toBeVisible();
    const generatedToken = ((await tokenLocator.innerText()).split(' ').pop() ?? '').trim();
    expect(generatedToken).not.toBe('');

    // # Post the trigger word
    await channelsPage.goto(team.name, channel.name);
    await channelsPage.toBeVisible();
    await channelsPage.centerView.postMessage('testing');

    // * The webhook payload contains the generated token
    await channelsPage.centerView.waitUntilLastPostContains(generatedToken);

    // # Regenerate the token
    await page.goto(`/${team.name}/integrations/outgoing_webhooks`);
    await page.getByText('Regenerate Token').click();

    // * The old token is replaced by a new one
    await expect(tokenLocator).not.toContainText(generatedToken);
    const regeneratedToken = ((await tokenLocator.innerText()).split(' ').pop() ?? '').trim();
    expect(regeneratedToken).not.toBe(generatedToken);

    // # Post the trigger word again
    await channelsPage.goto(team.name, channel.name);
    await channelsPage.toBeVisible();
    await channelsPage.centerView.postMessage('testing');

    // * The payload contains only the regenerated token
    await channelsPage.centerView.waitUntilLastPostContains(regeneratedToken);
    const lastPost = await channelsPage.getLastPost();
    await expect(lastPost.container).not.toContainText(generatedToken);
});
