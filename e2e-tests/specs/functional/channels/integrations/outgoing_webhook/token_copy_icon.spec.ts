// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import {expect, test} from '@mattermost/playwright-lib';

/**
 * @objective Verify the token copy icon is shown for an outgoing webhook after it is created and on the outgoing webhooks list.
 */
test('MM-T616 Copy icon for Outgoing Webhook token', {tag: '@integrations'}, async ({pw}) => {
    const {adminUser, team} = await pw.initSetup();
    const {page} = await pw.testBrowser.login(adminUser!);

    // # Visit the add outgoing webhook page
    await page.goto(`/${team.name}/integrations/outgoing_webhooks/add`);

    // * We are on the add page
    await expect(page).toHaveURL(/\/outgoing_webhooks\/add/);

    // # Set up an outgoing webhook manually
    await page.locator('#displayName').fill('test');
    await page.locator('#channelSelect').selectOption({label: 'Town Square'});
    await page.locator('#triggerWords').fill('trigger');
    await page.locator('#callbackUrls').fill('https://mattermost.com');
    await page.getByRole('button', {name: 'Save'}).click();

    // * The webhook was set up and the token copy icon is present
    await expect(page.getByText('Setup Successful')).toBeVisible();
    await expect(page.getByTestId('copyText')).toBeVisible();

    // # Close the add outgoing webhook page
    await page.getByText('Done', {exact: true}).click();

    // * We are back on the outgoing webhooks page and the copy icon is present
    await expect(page.locator('#addOutgoingWebhook')).toBeVisible();
    await expect(page.getByTestId('copyText')).toBeVisible();
});
