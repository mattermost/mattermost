// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import {expect, test} from '@mattermost/playwright-lib';
import type {IntegrationsPage, PlaywrightExtended} from '@mattermost/playwright-lib';

const tags = ['@integrations'];

/** Enables every integration feature, creates a team and signs in as the system admin on the integrations page. */
async function setup(pw: PlaywrightExtended) {
    const {adminClient, adminUser, team} = await pw.initSetup();
    const {restore} = await adminClient.patchConfig({
        ServiceSettings: {
            EnableOAuthServiceProvider: true,
            EnableIncomingWebhooks: true,
            EnableOutgoingWebhooks: true,
            EnableCommands: true,
        },
    });
    await adminClient.addToTeam(team.id, adminUser.id).catch(() => undefined);
    const login = await pw.testBrowser.login(adminUser);
    return {adminClient, team, restore, ...login};
}

async function expectAllSectionsEnabled(integrationsPage: IntegrationsPage, teamName: string) {
    await integrationsPage.goto(teamName);
    for (const section of [
        'incomingWebhooks',
        'outgoingWebhooks',
        'slashCommands',
        'botAccounts',
        'oauthApps',
    ] as const) {
        await expect(integrationsPage.sidebar.section(section)).toBeVisible();
    }
}

const notFoundCases = [
    {
        title: 'should display correct message when incoming webhook not found',
        section: 'incomingWebhooks' as const,
        message: 'No incoming webhooks match',
        create: async ({form}: IntegrationsPage) => {
            await form.channelSelect.selectOption({label: 'Town Square'});
            await form.saveWebhook.click();
        },
    },
    {
        title: 'should display correct message when outgoing webhook not found',
        section: 'outgoingWebhooks' as const,
        message: 'No outgoing webhooks match',
        create: async ({form}: IntegrationsPage) => {
            await form.channelSelect.selectOption({label: 'Town Square'});
            await form.callbackUrls.fill('https://dummy');
            await form.saveWebhook.click();
        },
    },
    {
        title: 'should display correct message when slash command not found',
        section: 'slashCommands' as const,
        message: 'No slash commands match',
        create: async ({form}: IntegrationsPage) => {
            await form.trigger.fill(`test-trigger${Date.now()}`);
            await form.url.fill('https://dummy');
            await form.saveCommand.click();
        },
    },
    {
        title: 'should display correct message when OAuth app not found',
        section: 'oauthApps' as const,
        message: 'No OAuth 2.0 Applications match',
        create: async ({form}: IntegrationsPage) => {
            const id = Date.now();
            await form.name.fill(`test-name${id}`);
            await form.description.fill(`test-descr${id}`);
            await form.homepage.fill(`https://dummy${id}`);
            await form.callbackUrls.fill('https://dummy');
            await form.saveOauthApp.click();
        },
    },
    {
        title: 'should display correct message when bot account not found',
        section: 'botAccounts' as const,
        message: 'No bot accounts match',
        create: async ({bots}: IntegrationsPage) => {
            await bots.username.fill(`test-bot${Date.now()}`);
            await bots.saveBot.click();
        },
    },
];

for (const {title, section, message, create} of notFoundCases) {
    /**
     * @objective Verify the integration list shows a "no results" message when a search matches nothing.
     */
    test(title, {tag: tags}, async ({pw}) => {
        const {page, integrationsPage, team, restore} = await setup(pw);
        try {
            // # Open the section and add an integration
            await expectAllSectionsEnabled(integrationsPage, team.name);
            await integrationsPage.sidebar.section(section).click();
            await integrationsPage.list.add(section);
            await create(integrationsPage);

            // * Saving succeeded (bot accounts show a token page instead)
            if (section !== 'botAccounts') {
                await expect(integrationsPage.confirmation.title).toHaveText('Setup Successful');
            }

            // # Close the Add dialog
            await integrationsPage.confirmation.done();
            if (section === 'botAccounts') {
                await expect(page).toHaveURL(/\/integrations\/bots/);
            }

            // # Search for something that matches nothing
            const searchString = `some random stuff ${Date.now()}`;
            await integrationsPage.list.searchAndSubmit(searchString);

            // * The correct empty message is shown
            await expect(integrationsPage.list.emptySearchMessage).toHaveText(`${message} ${searchString}`);
        } finally {
            await restore();
        }
    });
}

/**
 * @objective Verify the integration detail names are bolded on the installed integration pages, except slash commands.
 */
test('MM-T570 Integration Page titles are bolded', {tag: tags}, async ({pw}) => {
    const {adminClient, channelsPage, integrationsPage, team, restore} = await setup(pw);
    try {
        // # Create one integration of every kind so each list has an item
        const townSquare = (await adminClient.getMyChannels(team.id)).find((ch) => ch.name === 'town-square')!;
        await adminClient.createIncomingWebhook({channel_id: townSquare.id, display_name: 'Bold incoming'});
        await adminClient.createOutgoingWebhook({
            team_id: team.id,
            display_name: 'Bold outgoing',
            trigger_words: ['boldtrigger'],
            callback_urls: ['https://mattermost.com'],
        } as any);
        await adminClient.addCommand({
            team_id: team.id,
            display_name: 'Bold command',
            trigger: `bold${pw.random.id()}`.toLowerCase(),
            method: 'P',
            url: 'https://mattermost.com',
        } as any);
        await adminClient.createOAuthApp({
            name: 'Bold oauth',
            description: 'Bold oauth',
            callback_urls: ['https://mattermost.com'],
            homepage: 'https://mattermost.com',
        });
        await adminClient.createBot({username: `boldbot${pw.random.id()}`.toLowerCase(), display_name: 'Bold bot'});

        // # Open the product menu and click Integrations, then Incoming Webhooks
        await channelsPage.goto(team.name, 'town-square');
        await channelsPage.toBeVisible();
        const menu = await channelsPage.globalHeader.openSwitchProductMenu();
        await menu.openIntegrations();
        await integrationsPage.home.optionTitle('Incoming Webhooks').click();

        // * Each section's item name is bold (semibold or heavier; the font weight is a variable value), except for slash commands
        const expectations = [
            {title: 'Incoming Webhooks', bold: true},
            {title: 'Outgoing Webhooks', bold: true},
            {title: 'Slash Commands', bold: false},
            {title: 'OAuth 2.0 Applications', bold: true},
            {title: 'Bot Accounts', bold: true},
        ];
        for (const {title, bold} of expectations) {
            await integrationsPage.sidebar.categoryTitle(title).click();
            const name = integrationsPage.list.itemName.first();
            await expect(name).toBeVisible();
            await expect
                .poll(async () => name.evaluate((el: Element) => parseInt(getComputedStyle(el).fontWeight, 10) >= 600))
                .toBe(bold);
        }
    } finally {
        await restore();
    }
});

async function openAddSlashCommand(
    {page, channelsPage, integrationsPage}: Awaited<ReturnType<typeof setup>>,
    teamName: string,
) {
    // # Go to the home channel and open Integrations from the product menu
    await channelsPage.goto(teamName, 'town-square');
    await channelsPage.toBeVisible();
    const menu = await channelsPage.globalHeader.openSwitchProductMenu();
    await menu.openIntegrations();

    // * We are at the integrations page
    await expect(page).toHaveURL(/\/integrations/);

    // # Open the Slash Commands directory
    await integrationsPage.home.option('Slash Commands').click({force: true});
    await expect(page).toHaveURL(/\/integrations\/commands/);

    // # Click Add Slash Command
    await integrationsPage.list.add('slashCommands');
    await expect(page).toHaveURL(/\/integrations\/commands\/add/);
}

/**
 * @objective Verify the slash command confirmation page and installed list show a copy icon for the token.
 */
test('MM-T572 Copy icon for Slash Command', {tag: tags}, async ({pw}) => {
    const login = await setup(pw);
    const {page, integrationsPage, team, restore} = login;
    try {
        await openAddSlashCommand(login, team.name);
        const customSlashName = `Small message ${pw.random.id()}`;

        // # Fill in and save the slash command
        await integrationsPage.form.displayName.fill(customSlashName);
        await integrationsPage.form.trigger.fill('example');
        await integrationsPage.form.url.fill('https://example.com');
        await integrationsPage.form.saveCommand.click();

        // * The confirmation page shows the token with a copy icon
        await expect(page).toHaveURL(/\/integrations\/commands\/confirm/);
        await expect(integrationsPage.confirmation.successMessage).toBeVisible();
        await expect(integrationsPage.confirmation.tokenLabel).toBeVisible();
        await expect(integrationsPage.confirmation.copyText).toBeVisible();

        // # Click Done
        await integrationsPage.confirmation.done();

        // * The installed list contains the command, each item with a copy icon
        await expect(page).toHaveURL(/\/integrations\/commands\/installed/);
        await expect(integrationsPage.list.text(customSlashName)).toBeVisible();
        const count = await integrationsPage.list.listChildren.count();
        for (let i = 0; i < count; i++) {
            await expect(integrationsPage.list.childCopyText(i)).toBeVisible();
        }
    } finally {
        await restore();
    }
});

/**
 * @objective Verify editing a slash command to an invalid request URL shows an error.
 */
test('MM-T702 Edit to invalid URL', {tag: tags}, async ({pw}) => {
    const login = await setup(pw);
    const {page, integrationsPage, team, restore} = login;
    try {
        await openAddSlashCommand(login, team.name);
        const customSlashName = `customSlash-${Date.now()}`;

        // # Fill in and save the slash command
        await integrationsPage.form.displayName.fill(customSlashName);
        await integrationsPage.form.trigger.fill(customSlashName);
        await integrationsPage.form.url.fill('https://example.com');
        await integrationsPage.form.saveCommand.click();

        // * Setup succeeded with a token
        await expect(page).toHaveURL(/\/integrations\/commands\/confirm/);
        await expect(integrationsPage.confirmation.successMessage).toBeVisible();
        await expect(integrationsPage.confirmation.tokenLabel).toBeVisible();

        // # Click Done, then Edit on the new command
        await integrationsPage.confirmation.done();
        await expect(page).toHaveURL(/\/integrations\/commands\/installed/);
        const item = integrationsPage.list.item(customSlashName);
        await expect(item.container).toBeVisible();
        await item.editText.click();
        await expect(page).toHaveURL(/\/integrations\/commands\/edit/);

        // # Change the request URL to an invalid one and click Update
        await integrationsPage.form.url.fill('mattermost.com');
        await integrationsPage.form.saveCommand.click();

        // * A confirmation warns that the changes may break the command; confirm
        const {confirmModal} = integrationsPage.form;
        await expect(confirmModal.body).toContainText(
            'Your changes may break the existing slash command. Are you sure you would like to update it?',
        );
        await confirmModal.confirmButton.click();

        // * The invalid URL error is shown
        await expect(
            integrationsPage.form.text('Invalid URL. Must be a valid URL and start with http:// or https://.'),
        ).toBeVisible();
    } finally {
        await restore();
    }
});

/**
 * @objective Verify custom slash command autocomplete shows the trigger word and not the command title.
 */
test(
    'MM-T580 Custom slash command auto-complete displays trigger word and not command name',
    {tag: tags},
    async ({pw}) => {
        const login = await setup(pw);
        const {page, channelsPage, integrationsPage, team, restore} = login;
        try {
            await openAddSlashCommand(login, team.name);
            const commandTitle = `abc-${Date.now()}`;
            const commandTrigger = `xyz-${Date.now()}`;

            // # Fill in a command whose title differs from its trigger word, with autocomplete
            await integrationsPage.form.displayName.fill(commandTitle);
            await integrationsPage.form.trigger.fill(commandTrigger);
            await integrationsPage.form.url.fill('https://example.com');
            await integrationsPage.form.method.selectOption('G');
            await integrationsPage.form.autocomplete.click();
            await integrationsPage.form.saveCommand.click();

            // * Setup succeeded with a token
            await expect(page).toHaveURL(/\/integrations\/commands\/confirm/);
            await expect(integrationsPage.confirmation.successMessage).toBeVisible();
            await expect(integrationsPage.confirmation.tokenLabel).toBeVisible();

            // # Click Done
            await integrationsPage.confirmation.done();
            await expect(page).toHaveURL(/\/integrations\/commands\/installed/);
            await expect(integrationsPage.list.text(commandTitle)).toBeVisible();

            // # Return to the channel and type the first 2 letters of the trigger
            await channelsPage.goto(team.name, 'town-square');
            await channelsPage.toBeVisible();
            const {postCreate} = channelsPage.centerView;
            await postCreate.typeMessage(`/${commandTrigger.slice(0, 2)}`);

            // * The trigger is suggested and the title is not
            await expect(postCreate.suggestionList).toBeVisible();
            await expect(postCreate.suggestionText(commandTrigger)).toBeVisible();
            await expect(postCreate.suggestionText(commandTitle)).toHaveCount(0);

            // # Select the suggestion, add "Hello" and send
            await postCreate.input.press('Enter');
            await postCreate.input.pressSequentially('Hello');
            await postCreate.input.press('Enter');

            // * The textbox is cleared
            await expect(postCreate.input).toHaveValue('');
        } finally {
            await restore();
        }
    },
);
