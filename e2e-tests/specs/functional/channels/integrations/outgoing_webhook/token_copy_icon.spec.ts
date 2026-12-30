// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import {expect, test} from '@mattermost/playwright-lib';

/**
 * @objective Verify the token copy icon is shown for an outgoing webhook after it is created and on the outgoing webhooks list.
 */
test('MM-T616 Copy icon for Outgoing Webhook token', {tag: '@integrations'}, async ({pw}) => {
    const {adminUser, team} = await pw.initSetup();
    const {page, integrationsPage} = await pw.testBrowser.login(adminUser!);
    const {form, confirmation, list} = integrationsPage;

    // # Visit the add outgoing webhook page
    await integrationsPage.gotoAdd(team.name, 'outgoingWebhooks');

    // * We are on the add page
    await expect(page).toHaveURL(/\/outgoing_webhooks\/add/);

    // # Set up an outgoing webhook manually
    await form.displayName.fill('test');
    await form.channelSelect.selectOption({label: 'Town Square'});
    await form.triggerWords.fill('trigger');
    await form.callbackUrls.fill('https://mattermost.com');
    await form.saveWebhook.click();

    // * The webhook was set up and the token copy icon is present
    await expect(confirmation.successMessage).toBeVisible();
    await expect(confirmation.copyText).toBeVisible();

    // # Close the add outgoing webhook page
    await confirmation.done();

    // * We are back on the outgoing webhooks page and the copy icon is present
    await expect(list.addButton('outgoingWebhooks')).toBeVisible();
    await expect(list.copyText).toBeVisible();
});
