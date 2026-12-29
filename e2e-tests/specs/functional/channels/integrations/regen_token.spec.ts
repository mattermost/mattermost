// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import {expect, test, testConfig} from '@mattermost/playwright-lib';

/**
 * @objective Verify that regenerating a slash command token changes the token sent with the command payload.
 */
test('MM-T581 Regen token', {tag: '@integrations'}, async ({pw, request}) => {
    await pw.requireWebhook(request);
    const {adminClient, adminUser, team} = await pw.initSetup();
    const {page, channelsPage} = await pw.testBrowser.login(adminUser);

    // # Set up a slash command that echoes its payload (the webhook sidecar prints the request body)
    await page.goto(`/${team.name}/integrations/commands/add`);
    await page.locator('#displayName').fill('Token Regen Test');
    await page.locator('#description').fill('test of token regeneration');
    await page.locator('#trigger').fill('regen');
    await page.locator('#url').fill(`${testConfig.webhookInternalUrl}/post_outgoing_webhook`);
    await page.locator('#autocomplete').check();
    await page.locator('#saveCommand').click();
    await expect(page.getByText('Setup Successful')).toBeVisible();

    const getToken = async () => {
        const commands = await adminClient.getCustomTeamCommands(team.id);
        return commands.find((command) => command.trigger === 'regen')!.token;
    };
    const generatedToken = await getToken();

    // # Run the command in the channel
    await channelsPage.goto(team.name, 'town-square');
    await channelsPage.toBeVisible();
    await channelsPage.postMessage('/regen testing');

    // * The payload contains the first token
    const firstPost = await channelsPage.centerView.getPostByText(`token: "${generatedToken}"`);
    await expect(firstPost.container).toBeVisible();

    // # Regenerate the token from the installed commands list
    await page.goto(`/${team.name}/integrations/commands/installed`);
    await page.getByText('Regenerate Token').click();
    await expect.poll(getToken).not.toBe(generatedToken);
    const regeneratedToken = await getToken();

    // # Run the command again
    await channelsPage.goto(team.name, 'town-square');
    await channelsPage.toBeVisible();
    await channelsPage.postMessage('/regen testing 2nd message');

    // * The payload contains the new token and not the old one
    const secondPost = await channelsPage.centerView.getPostByText(`token: "${regeneratedToken}"`);
    await expect(secondPost.container).toBeVisible();
    await expect(secondPost.container).not.toContainText(generatedToken);
});
