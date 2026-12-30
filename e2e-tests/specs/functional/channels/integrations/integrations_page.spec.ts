// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import {expect, test} from '@mattermost/playwright-lib';

/**
 * @objective Verify the integrations page sidebar and option cards link to each integration section on a narrow viewport.
 */
test('MM-T569 Integrations Page', {tag: '@integrations'}, async ({pw}) => {
    const {adminUser, team} = await pw.initSetup();
    const {page, integrationsPage} = await pw.testBrowser.login(adminUser);

    // # Visit the integrations page and shrink the viewport
    await integrationsPage.goto(team.name);
    await page.setViewportSize({width: 500, height: 500});

    const sections = [
        {section: 'incomingWebhooks', path: 'incoming_webhooks'},
        {section: 'outgoingWebhooks', path: 'outgoing_webhooks'},
        {section: 'slashCommands', path: 'commands'},
        {section: 'botAccounts', path: 'bots'},
    ] as const;

    // * The sidebar integrations link is visible and works
    const home = integrationsPage.sidebar.homeLink;
    await expect(home).toBeVisible();
    await expect(home).toHaveAttribute('href', `/${team.name}/integrations`);
    await home.click();
    await expect(page).toHaveURL(new RegExp(`/${team.name}/integrations$`));

    // * Each sidebar section link is visible and works
    for (const {section, path} of sections) {
        const link = integrationsPage.sidebar.sectionLink(section);
        await expect(link).toBeVisible();
        await expect(link).toHaveAttribute('href', `/${team.name}/integrations/${path}`);
        await link.click();
        await expect(page).toHaveURL(new RegExp(`/integrations/${path}(/installed)?$`));
    }

    // * Each option card on the integrations home links to its section
    const cards = [
        {
            name: /Incoming Webhooks Incoming webhooks allow external integrations to send messages/,
            path: 'incoming_webhooks',
        },
        {
            name: /Outgoing Webhooks Outgoing webhooks allow external integrations to receive and respond to messages/,
            path: 'outgoing_webhooks',
        },
        {name: /Slash Commands Slash commands send events to external integrations/, path: 'commands'},
        {
            name: /Bot Accounts Use bot accounts to integrate with Mattermost through plugins or the API/,
            path: 'bots',
        },
    ];
    for (const {name, path} of cards) {
        // # Return to integrations home
        await integrationsPage.goto(team.name);

        // # Click the card
        const card = integrationsPage.home.optionCard(name);
        await expect(card).toBeVisible();
        await card.click();

        // * The matching section opens
        await expect(page).toHaveURL(new RegExp(`/integrations/${path}(/installed)?$`));
    }
});
