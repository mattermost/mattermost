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
        const {page} = await pw.testBrowser.login(adminUser);

        // # Go to integrations
        await page.goto(`/${team.name}/integrations`);

        // * Incoming webhooks are enabled
        await expect(page.locator('#incomingWebhooks')).toBeVisible();

        // # Open the incoming webhooks and add a new one
        await page.locator('#incomingWebhooks').click();
        await page.getByText('Add Incoming Webhook', {exact: true}).click();
        await page.getByLabel('Title').fill('test-title');
        await page.getByLabel('Description').fill('test-description');
        await page.locator('#channelSelect').selectOption({label: 'Town Square'});
        await page.getByRole('button', {name: 'Save'}).click();

        // * The success screen shows a copy icon next to the URL
        await expect(page.getByText('Setup Successful')).toBeVisible();
        await expect(page.getByTestId('copyText')).toBeVisible();

        // # Click Done
        await page.getByRole('link', {name: 'Done'}).click();

        // * The webhook list shows a copy icon next to the URL
        await expect(page.getByTestId('copyText')).toBeVisible();
    } finally {
        await adminClient.patchConfig({ServiceSettings: {EnableIncomingWebhooks: original}});
    }
});
