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
        const {channelsPage, page} = await pw.testBrowser.login(adminUser!);

        // # Go to the test team and channel, open the product menu and click Integrations
        await channelsPage.goto(team.name, channel.name);
        await channelsPage.toBeVisible();
        await channelsPage.globalHeader.switchProductMenuButton.click();
        await channelsPage.switchProductMenu.integrationsMenuItem.click();

        // * It redirects to the integrations URL
        await expect(page).toHaveURL(new RegExp(`${team.name}/integrations`));

        // # Click Incoming Webhooks
        await page.locator('.backstage-sidebar').getByText('Incoming Webhooks').click();
        await expect(page).toHaveURL(new RegExp(`${team.name}/integrations/incoming_webhooks`));

        // # Click Add Incoming Webhook
        await page.getByText('Add Incoming Webhook').click();
        await expect(page).toHaveURL(new RegExp(`${team.name}/integrations/incoming_webhooks/add`));

        // # Enter webhook details and save
        await page.locator('#displayName').fill('Webhook Title');
        await page.locator('#description').fill('Webhook Description');
        await page.locator('#channelSelect').selectOption({label: channel.display_name});
        await page.getByRole('button', {name: 'Save'}).click();

        // * It redirects to the confirmation page
        await expect(page).toHaveURL(new RegExp(`${team.name}/integrations/confirm\\?type=incoming_webhooks&id=`));
        const hookId = new URL(page.url()).searchParams.get('id');
        const hookUrl = `${testConfig.baseURL}/hooks/${hookId}`;

        // * The hook URL matches the one in the page, with a copy link
        const hookUrlText = page.getByText(hookUrl);
        await expect(hookUrlText).toBeVisible();
        await expect(page.getByTestId('copyText')).toBeVisible();

        // # Click Done
        await page.getByRole('link', {name: 'Done'}).click();
        await expect(page).toHaveURL(new RegExp(`${team.name}/integrations/incoming_webhooks`));

        // # Click back to the site name
        await page.getByText(`Back to ${siteName}`).click();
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
