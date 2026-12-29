// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import {expect, test, testConfig, sendIncomingWebhook, postIncomingWebhook} from '@mattermost/playwright-lib';

import {setPostOverrides} from './incoming_webhook_post_helpers';

/**
 * @objective Verify an incoming webhook can be created and deleted from the integrations pages, and that a
 * deleted webhook no longer accepts posts.
 */
test('MM-T645 Delete Incoming Webhook', {tag: ['@channels', '@incoming_webhook']}, async ({pw}) => {
    const {adminClient, adminUser, team} = await pw.initSetup();
    const config = await adminClient.getConfig();
    const siteName = config.TeamSettings.SiteName;
    const channel = await adminClient.createChannel(
        pw.random.channel({teamId: team.id, name: 'delete-webhook', displayName: 'Delete Webhook', unique: true}),
    );

    // # Enable username and icon override
    const restoreOverrides = await setPostOverrides(adminClient, true, true);

    try {
        const {channelsPage, page} = await pw.testBrowser.login(adminUser);

        // # Go to the channel, open the product menu and click "Integrations"
        await channelsPage.goto(team.name, channel.name);
        await channelsPage.toBeVisible();
        const productMenu = await channelsPage.globalHeader.openSwitchProductMenu();
        await productMenu.openIntegrations();

        // * It redirects to integrations. Click "Incoming Webhooks"
        await expect(page).toHaveURL(new RegExp(`${team.name}/integrations`));
        await page.locator('.backstage-sidebar').getByText('Incoming Webhooks').click();

        // * It redirects to incoming webhooks. Click "Add Incoming Webhook"
        await expect(page).toHaveURL(new RegExp(`${team.name}/integrations/incoming_webhooks`));
        await page.getByText('Add Incoming Webhook', {exact: true}).click();
        await expect(page).toHaveURL(new RegExp(`${team.name}/integrations/incoming_webhooks/add`));

        // # Enter webhook details and save
        const form = page.locator('.backstage-form');
        await form.locator('#displayName').fill('Webhook Title');
        await form.locator('#description').fill('Webhook Description');
        await form.locator('#channelSelect').selectOption({label: channel.display_name});
        await form.getByRole('button', {name: 'Save'}).click();

        // * It redirects to the confirmation page
        await expect(page).toHaveURL(new RegExp(`${team.name}/integrations/confirm\\?type=incoming_webhooks&id=`));
        const hookId = new URL(page.url()).searchParams.get('id');
        const hookUrl = `${testConfig.baseURL}/hooks/${hookId}`;

        // * The hook URL and copy button are shown
        await expect(page.getByText(hookUrl, {exact: true})).toBeVisible();
        await expect(page.getByTestId('copyText')).toBeVisible();

        // # Click "Done"
        await page.getByRole('link', {name: 'Done'}).click();
        await expect(page).toHaveURL(new RegExp(`${team.name}/integrations/incoming_webhooks`));

        // # Click back to the site name
        await page.getByText(`Back to ${siteName}`).click();
        await expect(page).toHaveURL(new RegExp(`${team.name}/channels/${channel.name}`));

        // # Post an incoming webhook
        const text = 'Setup for incoming webhook.';
        await sendIncomingWebhook(hookUrl, {channel: channel.name, username: 'new-username', text});

        // * The message is posted as the last post
        const lastPost = await channelsPage.getLastPost();
        await expect(lastPost.container.getByText(text)).toBeVisible();

        // # Open Integrations again and go to Incoming Webhooks
        const productMenu2 = await channelsPage.globalHeader.openSwitchProductMenu();
        await productMenu2.openIntegrations();
        await expect(page).toHaveURL(new RegExp(`${team.name}/integrations`));
        await page.locator('.backstage-sidebar').getByText('Incoming Webhooks').click();
        await expect(page).toHaveURL(new RegExp(`${team.name}/integrations/incoming_webhooks`));

        // # Delete the webhook and confirm
        await page.getByText('Delete', {exact: true}).click();
        await page.locator('#confirmModalButton').click();

        // # Click back to the site name
        await page.getByText(`Back to ${siteName}`).click();
        await expect(page).toHaveURL(new RegExp(`${team.name}/channels/${channel.name}`));

        // # Post to the deleted webhook
        const response = await postIncomingWebhook(hookUrl, {
            channel: channel.name,
            username: 'new-username',
            text: 'after deleting incoming webhook.',
        });

        // * The post is rejected
        expect(response.status).toBe(400);
        const body = await response.json();
        expect(body.id).toBe('web.incoming_webhook.general.app_error');
        expect(body.message).toContain(hookId!);
    } finally {
        await restoreOverrides();
    }
});
