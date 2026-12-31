// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import {expect, test} from '@mattermost/playwright-lib';

/**
 * @objective Verify a copy icon is shown next to the incoming webhook URL on the setup confirmation
 * screen and in the webhook list.
 */
test('MM-T637 Copy icon for Incoming Webhook URL', {tag: ['@channels', '@integrations']}, async ({pw}) => {
    const {adminClient, adminUser, team} = await pw.initSetup();

    // # Enable incoming webhooks
    const config = await adminClient.getConfig();
    const original = config.ServiceSettings.EnableIncomingWebhooks;
    await adminClient.patchConfig({ServiceSettings: {EnableIncomingWebhooks: true}});

    try {
        const {integrationsPage} = await pw.testBrowser.login(adminUser);
        const {form, confirmation, list, sidebar} = integrationsPage;

        // # Go to integrations
        await integrationsPage.goto(team.name);

        // * Incoming webhooks are enabled
        await expect(sidebar.section('incomingWebhooks')).toBeVisible();

        // # Open the incoming webhooks and add a new one
        await sidebar.open('incomingWebhooks');
        await list.add('incomingWebhooks');
        await form.displayName.fill('test-title');
        await form.description.fill('test-description');
        await form.channelSelect.selectOption({label: 'Town Square'});
        await form.saveWebhook.click();

        // * The success screen shows a copy icon next to the URL
        await expect(confirmation.successMessage).toBeVisible();
        await expect(confirmation.copyText).toBeVisible();

        // # Click Done
        await confirmation.done();

        // * The webhook list shows a copy icon next to the URL
        await expect(list.copyText).toBeVisible();
    } finally {
        await adminClient.patchConfig({ServiceSettings: {EnableIncomingWebhooks: original}});
    }
});
