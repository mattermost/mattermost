// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import type {Page} from '@playwright/test';

import {expect, test} from '@mattermost/playwright-lib';
import type {PlaywrightExtended} from '@mattermost/playwright-lib';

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

async function expectAllSectionsEnabled(page: Page, teamName: string) {
    await page.goto(`/${teamName}/integrations`);
    for (const id of ['incomingWebhooks', 'outgoingWebhooks', 'slashCommands', 'botAccounts', 'oauthApps']) {
        await expect(page.locator(`#${id}`)).toBeVisible();
    }
}

const notFoundCases = [
    {
        title: 'should display correct message when incoming webhook not found',
        section: 'incomingWebhooks',
        add: 'addIncomingWebhook',
        message: 'No incoming webhooks match',
        create: async (page: Page) => {
            await page.locator('#channelSelect').selectOption({label: 'Town Square'});
            await page.locator('#saveWebhook').click();
        },
    },
    {
        title: 'should display correct message when outgoing webhook not found',
        section: 'outgoingWebhooks',
        add: 'addOutgoingWebhook',
        message: 'No outgoing webhooks match',
        create: async (page: Page) => {
            await page.locator('#channelSelect').selectOption({label: 'Town Square'});
            await page.locator('#callbackUrls').fill('https://dummy');
            await page.locator('#saveWebhook').click();
        },
    },
    {
        title: 'should display correct message when slash command not found',
        section: 'slashCommands',
        add: 'addSlashCommand',
        message: 'No slash commands match',
        create: async (page: Page) => {
            await page.locator('#trigger').fill(`test-trigger${Date.now()}`);
            await page.locator('#url').fill('https://dummy');
            await page.locator('#saveCommand').click();
        },
    },
    {
        title: 'should display correct message when OAuth app not found',
        section: 'oauthApps',
        add: 'addOauthApp',
        message: 'No OAuth 2.0 Applications match',
        create: async (page: Page) => {
            const id = Date.now();
            await page.locator('#name').fill(`test-name${id}`);
            await page.locator('#description').fill(`test-descr${id}`);
            await page.locator('#homepage').fill(`https://dummy${id}`);
            await page.locator('#callbackUrls').fill('https://dummy');
            await page.locator('#saveOauthApp').click();
        },
    },
    {
        title: 'should display correct message when bot account not found',
        section: 'botAccounts',
        add: 'addBotAccount',
        message: 'No bot accounts match',
        create: async (page: Page) => {
            await page.locator('#username').fill(`test-bot${Date.now()}`);
            await page.locator('#saveBot').click();
        },
    },
];

for (const {title, section, add, message, create} of notFoundCases) {
    /**
     * @objective Verify the integration list shows a "no results" message when a search matches nothing.
     */
    test(title, {tag: tags}, async ({pw}) => {
        const {page, team, restore} = await setup(pw);
        try {
            // # Open the section and add an integration
            await expectAllSectionsEnabled(page, team.name);
            await page.locator(`#${section}`).click();
            await page.locator(`#${add}`).click();
            await create(page);

            // * Saving succeeded (bot accounts show a token page instead)
            if (section !== 'botAccounts') {
                await expect(page.locator('#formTitle')).toHaveText('Setup Successful');
            }

            // # Close the Add dialog
            await page.locator('#doneButton').click();
            if (section === 'botAccounts') {
                await expect(page).toHaveURL(/\/integrations\/bots/);
            }

            // # Search for something that matches nothing
            const searchString = `some random stuff ${Date.now()}`;
            await page.locator('#searchInput').fill(searchString);
            await page.locator('#searchInput').press('Enter');

            // * The correct empty message is shown
            await expect(page.locator('#emptySearchResultsMessage')).toHaveText(`${message} ${searchString}`);
        } finally {
            await restore();
        }
    });
}

/**
 * @objective Verify the integration detail names are bolded on the installed integration pages, except slash commands.
 */
test('MM-T570 Integration Page titles are bolded', {tag: tags}, async ({pw}) => {
    const {adminClient, channelsPage, page, team, restore} = await setup(pw);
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
        await page.locator('.integration-option__title').filter({hasText: 'Incoming Webhooks'}).click();

        // * Each section's item name is bold (semibold or heavier; the font weight is a variable value), except for slash commands
        const expectations = [
            {title: 'Incoming Webhooks', bold: true},
            {title: 'Outgoing Webhooks', bold: true},
            {title: 'Slash Commands', bold: false},
            {title: 'OAuth 2.0 Applications', bold: true},
            {title: 'Bot Accounts', bold: true},
        ];
        for (const {title, bold} of expectations) {
            await page.locator('.section-title__text').filter({hasText: title}).click();
            const name = page.locator('.item-details__name').first();
            await expect(name).toBeVisible();
            await expect
                .poll(async () => name.evaluate((el) => parseInt(getComputedStyle(el).fontWeight, 10) >= 600))
                .toBe(bold);
        }
    } finally {
        await restore();
    }
});

async function openAddSlashCommand(
    page: Page,
    channelsPage: Awaited<ReturnType<typeof setup>>['channelsPage'],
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
    await page.locator('.integrations-list').getByText('Slash Commands', {exact: true}).click({force: true});
    await expect(page).toHaveURL(/\/integrations\/commands/);

    // # Click Add Slash Command
    await page.getByText('Add Slash Command').click();
    await expect(page).toHaveURL(/\/integrations\/commands\/add/);
}

/**
 * @objective Verify the slash command confirmation page and installed list show a copy icon for the token.
 */
test('MM-T572 Copy icon for Slash Command', {tag: tags}, async ({pw}) => {
    const {channelsPage, page, team, restore} = await setup(pw);
    try {
        await openAddSlashCommand(page, channelsPage, team.name);
        const customSlashName = `Small message ${pw.random.id()}`;

        // # Fill in and save the slash command
        await page.getByLabel('Title').fill(customSlashName);
        await page.getByLabel('Command Trigger Word').fill('example');
        await page.getByLabel('Request URL').fill('https://example.com');
        await page.getByText('Save', {exact: true}).click();

        // * The confirmation page shows the token with a copy icon
        await expect(page).toHaveURL(/\/integrations\/commands\/confirm/);
        await expect(page.getByText('Setup Successful')).toBeVisible();
        await expect(page.getByText('Token', {exact: true})).toBeVisible();
        await expect(page.getByTestId('copyText')).toBeVisible();

        // # Click Done
        await page.getByText('Done', {exact: true}).click();

        // * The installed list contains the command, each item with a copy icon
        await expect(page).toHaveURL(/\/integrations\/commands\/installed/);
        await expect(page.getByText(customSlashName)).toBeVisible();
        const items = page.locator('.backstage-list').locator('> *');
        const count = await items.count();
        for (let i = 0; i < count; i++) {
            await expect(items.nth(i).getByTestId('copyText')).toBeVisible();
        }
    } finally {
        await restore();
    }
});

/**
 * @objective Verify editing a slash command to an invalid request URL shows an error.
 */
test('MM-T702 Edit to invalid URL', {tag: tags}, async ({pw}) => {
    const {channelsPage, page, team, restore} = await setup(pw);
    try {
        await openAddSlashCommand(page, channelsPage, team.name);
        const customSlashName = `customSlash-${Date.now()}`;

        // # Fill in and save the slash command
        await page.getByLabel('Title').fill(customSlashName);
        await page.getByLabel('Command Trigger Word').fill(customSlashName);
        await page.getByLabel('Request URL').fill('https://example.com');
        await page.getByText('Save', {exact: true}).click();

        // * Setup succeeded with a token
        await expect(page).toHaveURL(/\/integrations\/commands\/confirm/);
        await expect(page.getByText('Setup Successful')).toBeVisible();
        await expect(page.getByText('Token', {exact: true})).toBeVisible();

        // # Click Done, then Edit on the new command
        await page.getByText('Done', {exact: true}).click();
        await expect(page).toHaveURL(/\/integrations\/commands\/installed/);
        const item = page.locator('.backstage-list__item').filter({hasText: customSlashName});
        await expect(item).toBeVisible();
        await item.getByText('Edit').click();
        await expect(page).toHaveURL(/\/integrations\/commands\/edit/);

        // # Change the request URL to an invalid one and click Update
        await page.getByLabel('Request URL').fill('mattermost.com');
        await page.getByText('Update', {exact: true}).click();

        // * A confirmation warns that the changes may break the command; confirm
        const confirmModal = page.locator('#confirmModal');
        await expect(
            confirmModal.getByText(
                'Your changes may break the existing slash command. Are you sure you would like to update it?',
            ),
        ).toBeVisible();
        await confirmModal.getByText('Update', {exact: true}).click();

        // * The invalid URL error is shown
        await expect(
            page.getByText('Invalid URL. Must be a valid URL and start with http:// or https://.'),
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
        const {channelsPage, page, team, restore} = await setup(pw);
        try {
            await openAddSlashCommand(page, channelsPage, team.name);
            const commandTitle = `abc-${Date.now()}`;
            const commandTrigger = `xyz-${Date.now()}`;

            // # Fill in a command whose title differs from its trigger word, with autocomplete
            await page.getByLabel('Title').fill(commandTitle);
            await page.getByLabel('Command Trigger Word').fill(commandTrigger);
            await page.getByLabel('Request URL').fill('https://example.com');
            await page.getByLabel('Request Method').selectOption('G');
            await page.getByLabel('Autocomplete').click();
            await page.getByText('Save', {exact: true}).click();

            // * Setup succeeded with a token
            await expect(page).toHaveURL(/\/integrations\/commands\/confirm/);
            await expect(page.getByText('Setup Successful')).toBeVisible();
            await expect(page.getByText('Token', {exact: true})).toBeVisible();

            // # Click Done
            await page.getByText('Done', {exact: true}).click();
            await expect(page).toHaveURL(/\/integrations\/commands\/installed/);
            await expect(page.getByText(commandTitle)).toBeVisible();

            // # Return to the channel and type the first 2 letters of the trigger
            await channelsPage.goto(team.name, 'town-square');
            await channelsPage.toBeVisible();
            const {postCreate} = channelsPage.centerView;
            await postCreate.typeMessage(`/${commandTrigger.slice(0, 2)}`);

            // * The trigger is suggested and the title is not
            await expect(postCreate.suggestionList).toBeVisible();
            await expect(postCreate.suggestionList.getByText(commandTrigger)).toBeVisible();
            await expect(postCreate.suggestionList.getByText(commandTitle)).toHaveCount(0);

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
