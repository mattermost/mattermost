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
        const {channelsPage, integrationsPage, page} = await pw.testBrowser.login(adminUser);
        const {sidebar, list, form, confirmation} = integrationsPage;

        // # Go to Off-Topic, open the product menu and click "Integrations"
        await channelsPage.goto(team.name, 'off-topic');
        await channelsPage.toBeVisible();
        const productMenu = await channelsPage.globalHeader.openSwitchProductMenu();
        await productMenu.openIntegrations();

        // * It redirects to integrations. Click "Incoming Webhooks"
        await expect(page).toHaveURL(new RegExp(`${team.name}/integrations`));
        await sidebar.openWithTitle('Incoming Webhooks');

        // * It redirects to incoming webhooks. Click "Add Incoming Webhook"
        await expect(page).toHaveURL(new RegExp(`${team.name}/integrations/incoming_webhooks`));
        await list.add('incomingWebhooks');
        await expect(page).toHaveURL(new RegExp(`${team.name}/integrations/incoming_webhooks/add`));

        // # Enter webhook details and save
        await form.displayName.fill('Webhook Title');
        await form.description.fill('Webhook Description');
        await form.channelSelect.selectOption({label: 'Off-Topic'});
        await form.saveWebhook.click();

        // * It redirects to the confirmation page
        await expect(page).toHaveURL(new RegExp(`${team.name}/integrations/confirm\\?type=incoming_webhooks&id=`));
        const hookId = new URL(page.url()).searchParams.get('id');
        const hookUrl = `${testConfig.baseURL}/hooks/${hookId}`;

        // * The hook URL and copy button are shown
        await expect(confirmation.text(hookUrl, true)).toBeVisible();
        await expect(confirmation.copyText).toBeVisible();

        // # Click "Done"
        await confirmation.done();
        await expect(page).toHaveURL(new RegExp(`${team.name}/integrations/incoming_webhooks`));

        // # Click back to the site name
        await confirmation.backLink(siteName).click();
        await expect(page).toHaveURL(new RegExp(`${team.name}/channels/off-topic`));

        // # Post an image-only attachment through the webhook
        await sendIncomingWebhook(hookUrl, {
            channel: 'off-topic',
            username: 'new-username',
            attachments: [{image_url: imageUrl}],
        });

        // * The image is displayed in the last post
        const lastPost = await channelsPage.getLastPost();
        await expect(lastPost.attachment.blocksImage).toBeVisible();
    } finally {
        await restoreConfig();
    }
});
