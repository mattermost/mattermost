// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import {expect, test, testConfig, sendIncomingWebhook} from '@mattermost/playwright-lib';

/**
 * @objective Verify the end-to-end flow of setting up an incoming webhook from the Integrations UI and posting with it.
 */
test('MM-T2029 Setup for incoming webhook', {tag: ['@integrations', '@incoming_webhook']}, async ({pw}) => {
    const {adminClient, adminUser, team} = await pw.initSetup();
    const channel = await adminClient.createChannel(
        pw.random.channel({teamId: team.id, name: 'hook-setup', displayName: 'Hook Setup', unique: true}),
    );
    const config = await adminClient.getConfig();
    const siteName = config.TeamSettings.SiteName;

    // # Enable username and icon override
    const {restore} = await adminClient.patchConfig({
        ServiceSettings: {EnablePostUsernameOverride: true, EnablePostIconOverride: true},
    });

    try {
        const {channelsPage, integrationsPage, page} = await pw.testBrowser.login(adminUser!);
        const {sidebar, list, form, confirmation} = integrationsPage;

        // # Go to the test team and channel, open the product menu and click Integrations
        await channelsPage.goto(team.name, channel.name);
        await channelsPage.toBeVisible();
        await channelsPage.globalHeader.switchProductMenuButton.click();
        await channelsPage.switchProductMenu.integrationsMenuItem.click();

        // * It redirects to the integrations URL
        await expect(page).toHaveURL(new RegExp(`${team.name}/integrations`));

        // # Click Incoming Webhooks
        await sidebar.openWithTitle('Incoming Webhooks');
        await expect(page).toHaveURL(new RegExp(`${team.name}/integrations/incoming_webhooks`));

        // # Click Add Incoming Webhook
        await list.add('incomingWebhooks');
        await expect(page).toHaveURL(new RegExp(`${team.name}/integrations/incoming_webhooks/add`));

        // # Enter webhook details and save
        await form.displayName.fill('Webhook Title');
        await form.description.fill('Webhook Description');
        await form.channelSelect.selectOption({label: channel.display_name});
        await form.saveWebhook.click();

        // * It redirects to the confirmation page
        await expect(page).toHaveURL(new RegExp(`${team.name}/integrations/confirm\\?type=incoming_webhooks&id=`));
        const hookId = new URL(page.url()).searchParams.get('id');
        const hookUrl = `${testConfig.baseURL}/hooks/${hookId}`;

        // * The hook URL matches the one in the page, with a copy link
        const hookUrlText = confirmation.text(hookUrl);
        await expect(hookUrlText).toBeVisible();
        await expect(confirmation.copyText).toBeVisible();

        // # Click Done
        await confirmation.done();
        await expect(page).toHaveURL(new RegExp(`${team.name}/integrations/incoming_webhooks`));

        // # Click back to the site name
        await confirmation.backLink(siteName).click();
        await expect(page).toHaveURL(new RegExp(`${team.name}/channels/${channel.name}`));

        // # Post an incoming webhook
        const text = `Setup for incoming webhook ${pw.random.id()}.`;
        await sendIncomingWebhook(hookUrl, {channel: channel.name, username: 'new-username', text});

        // * The message is posted in the channel
        await channelsPage.centerView.getPostByText(text);
    } finally {
        await restore();
    }
});
