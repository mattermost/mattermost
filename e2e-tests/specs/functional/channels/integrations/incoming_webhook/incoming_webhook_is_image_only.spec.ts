// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import {
    expect,
    patchConfigWithRestore,
    setupFileServer,
    test,
    testConfig,
    sendIncomingWebhook,
} from '@mattermost/playwright-lib';

let imageUrl: string;
let fileServerHostname: string;
setupFileServer().then((serverUrl) => {
    imageUrl = `${serverUrl}/image-1200x300.jpg`;
    fileServerHostname = new URL(serverUrl).hostname;
});

/**
 * @objective Verify an incoming webhook created from the integrations pages can post an attachment that
 * contains only an image.
 */
test('MM-T625 Incoming webhook is image only', {tag: ['@channels', '@incoming_webhook']}, async ({pw}) => {
    const {adminClient, adminUser, team} = await pw.initSetup();
    const siteName = (await adminClient.getConfig()).TeamSettings.SiteName;

    // # Enable username and icon override, and let the server proxy images from the local file server
    const restoreConfig = await patchConfigWithRestore(adminClient, {
        ServiceSettings: {
            EnablePostUsernameOverride: true,
            EnablePostIconOverride: true,
            AllowedUntrustedInternalConnections: fileServerHostname,
        },
    });

    try {
        const {channelsPage, page} = await pw.testBrowser.login(adminUser);

        // # Go to Off-Topic, open the product menu and click "Integrations"
        await channelsPage.goto(team.name, 'off-topic');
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
        await form.locator('#channelSelect').selectOption({label: 'Off-Topic'});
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
        await expect(page).toHaveURL(new RegExp(`${team.name}/channels/off-topic`));

        // # Post an image-only attachment through the webhook
        await sendIncomingWebhook(hookUrl, {
            channel: 'off-topic',
            username: 'new-username',
            attachments: [{image_url: imageUrl}],
        });

        // * The image is displayed in the last post
        const lastPost = await channelsPage.getLastPost();
        await expect(lastPost.container.locator('.mm-blocks-image')).toBeVisible();
    } finally {
        await restoreConfig();
    }
});
