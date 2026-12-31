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

    const {integrationsPage} = await pw.testBrowser.login(adminUser);
    const {list, form} = integrationsPage;

    // # Visit the incoming webhooks page
    await integrationsPage.gotoSection(team.name, 'incomingWebhooks');

    // # Make edits to the webhook
    await list.editLink.click();
    await form.displayName.pressSequentially('name changed');
    await form.description.pressSequentially('description changed ');
    await form.channelSelect.selectOption({label: 'Town Square'});
    await form.channelLocked.uncheck();

    // # Cancel the edits
    await form.cancelLink.click();

    // * The webhook's previous values are still shown
    await expect(list.text(hook.display_name, true)).toBeVisible();
    await expect(list.text(hook.description, true)).toBeVisible();
    await expect(list.deleteText).toBeVisible();

    // * Channel lock is still checked when editing again
    await list.editLink.click();
    await expect(form.channelLocked).toBeChecked();
});
