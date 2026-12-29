// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import {expect, test} from '@mattermost/playwright-lib';

/**
 * @objective Verify cancelling out of editing an incoming webhook leaves its previous values intact.
 */
test('MM-T640 Cancel out of edit', {tag: ['@channels', '@integrations']}, async ({pw}) => {
    const {adminClient, adminUser, team} = await pw.initSetup();
    const channel = await adminClient.createChannel(
        pw.random.channel({teamId: team.id, name: 'webhook-channel', displayName: 'Webhook Channel', unique: true}),
    );
    const hook = await adminClient.createIncomingWebhook({
        channel_id: channel.id,
        channel_locked: true,
        description: 'Test Webhook Description',
        display_name: 'Test Webhook Name',
    });

    const {page} = await pw.testBrowser.login(adminUser);

    // # Visit the incoming webhooks page
    await page.goto(`/${team.name}/integrations/incoming_webhooks`);

    // # Make edits to the webhook
    await page.getByRole('link', {name: 'Edit'}).click();
    await page.locator('#displayName').pressSequentially('name changed');
    await page.locator('#description').pressSequentially('description changed ');
    await page.locator('#channelSelect').selectOption({label: 'Town Square'});
    await page.locator('#channelLocked').uncheck();

    // # Cancel the edits
    await page.getByRole('link', {name: 'Cancel'}).click();

    // * The webhook's previous values are still shown
    await expect(page.getByText(hook.display_name, {exact: true})).toBeVisible();
    await expect(page.getByText(hook.description, {exact: true})).toBeVisible();
    await expect(page.getByText('Delete', {exact: true})).toBeVisible();

    // * Channel lock is still checked when editing again
    await page.getByRole('link', {name: 'Edit'}).click();
    await expect(page.locator('#channelLocked')).toBeChecked();
});
