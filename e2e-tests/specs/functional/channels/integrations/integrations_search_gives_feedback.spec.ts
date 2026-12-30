// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import {expect, test} from '@mattermost/playwright-lib';

/**
 * @objective Verify the integration lists show a "no results" message when a search has no match, and none when it matches.
 */
test('MM-T571 Integration search gives feed back when there are no results', {tag: '@integrations'}, async ({pw}) => {
    const {adminClient, adminUser, team} = await pw.initSetup();
    const channel = (await adminClient.getMyChannels(team.id)).find((ch) => ch.name === 'town-square');
    if (!channel) {
        throw new Error('Town Square channel not found');
    }

    // # Set up 2 incoming webhooks, 2 outgoing webhooks, 2 slash commands and 2 bot accounts
    for (const i of [0, 1]) {
        await adminClient.createIncomingWebhook({
            channel_id: channel.id,
            description: `Incoming webhook Test Description ${i}`,
            display_name: `Test ${i}`,
        });
        await adminClient.createOutgoingWebhook({
            team_id: team.id,
            display_name: `Test ${i} `,
            trigger_words: [`test-trigger-${i}`],
            callback_urls: ['https://mattermost.com'],
        } as any);
        await adminClient.addCommand({
            description: `Test Slash Command ${i}`,
            display_name: `Test ${i}`,
            method: 'P',
            team_id: team.id,
            trigger: `trigger${pw.random.id()}${i}`,
            url: 'https://google.com',
        } as any);
        await adminClient.createBot({
            username: `bot${pw.random.id()}${i}`.toLowerCase(),
            display_name: `Test bot ${i}`,
        });
    }

    // # Visit the integrations page on a narrow viewport
    const {page, integrationsPage} = await pw.testBrowser.login(adminUser);
    await page.setViewportSize({width: 768, height: 1024});
    await integrationsPage.goto(team.name);

    const noResults = pw.random.id();
    const {emptySearchMessage: emptyMessage} = integrationsPage.list;
    const sections = [
        {section: 'incomingWebhooks', message: 'No incoming webhooks match'},
        {section: 'outgoingWebhooks', message: 'No outgoing webhooks match'},
        {section: 'slashCommands', message: 'No slash commands match'},
        {section: 'botAccounts', message: 'No bot accounts match'},
    ] as const;

    for (const {section, message} of sections) {
        // # Open the section and search for a term that matches
        await integrationsPage.sidebar.open(section);
        await integrationsPage.list.search('Test');

        // * No empty-results message is shown
        await expect(emptyMessage).not.toBeVisible();

        // # Search for a term that matches nothing
        await integrationsPage.list.search(noResults);

        // * The no-match message is shown
        await expect(emptyMessage).toContainText(`${message} ${noResults}`);
    }
});
