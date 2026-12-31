// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import {expect, test, testConfig} from '@mattermost/playwright-lib';

/**
 * @objective Verify that regenerating a slash command token changes the token sent with the command payload.
 */
test('MM-T581 Regen token', {tag: '@integrations'}, async ({pw, request}) => {
    await pw.requireWebhook(request);
    const {adminClient, adminUser, team} = await pw.initSetup();
    const {integrationsPage, channelsPage} = await pw.testBrowser.login(adminUser);

    // # Set up a slash command that echoes its payload (the webhook sidecar prints the request body)
    await integrationsPage.gotoAdd(team.name, 'slashCommands');
    const {form, confirmation, list} = integrationsPage;
    await form.displayName.fill('Token Regen Test');
    await form.description.fill('test of token regeneration');
    await form.trigger.fill('regen');
    await form.url.fill(`${testConfig.webhookInternalUrl}/post_outgoing_webhook`);
    await form.autocomplete.check();
    await form.saveCommand.click();
    await expect(confirmation.successMessage).toBeVisible();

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
    await integrationsPage.gotoInstalledCommands(team.name);
    await list.regenerateTokenLink.click();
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
