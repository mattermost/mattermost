// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import type {Locator, Page} from '@playwright/test';

import {duration, expect, test} from '@mattermost/playwright-lib';
import type {PlaywrightExtended} from '@mattermost/playwright-lib';

import {demoPlugin} from '../../plugins/helpers';

const jiraPlugin = {
    id: 'jira',
    version: '3.0.1',
    url: 'https://github.com/mattermost/mattermost-plugin-jira/releases/download/v3.0.1/jira-3.0.1.tar.gz',
};

// Without a usable site URL the Jira plugin reports it, otherwise it fails to look up its Jira instances
const JIRA_SETUP_ERROR = /is not a valid Mattermost SITEURL\.|instances\/v3: not found/;

async function setupSlashCommandChannel(pw: PlaywrightExtended) {
    const {adminClient, user, team} = await pw.initSetup();

    await pw.installAndEnablePlugin(adminClient, demoPlugin.url, demoPlugin.id);
    await pw.installAndEnablePlugin(adminClient, jiraPlugin.url, jiraPlugin.id);

    const {channelsPage, page} = await pw.testBrowser.login(user);
    await channelsPage.goto(team.name, 'town-square');
    await channelsPage.toBeVisible();
    return {channelsPage, page};
}

/**
 * Sends the typed slash command. An Enter pressed while the suggestion list is still settling can be swallowed, so it
 * is repeated until the input has been emptied by the send.
 */
async function sendCommand(input: Locator) {
    await expect(async () => {
        await input.press('Enter');
        await expect(input).toHaveValue('', {timeout: duration.two_sec});
    }).toPass();
}

function suggestionOptions(page: Page) {
    return page.locator('#suggestionList').getByRole('option');
}

/**
 * @objective Verify a plugin's sub commands autocomplete and the selected sub command runs.
 */
test(
    'MM-T2829 Test an example of plugin that uses sub commands',
    {tag: ['@slash_commands', '@plugin']},
    async ({pw}) => {
        const {channelsPage, page} = await setupSlashCommandChannel(pw);
        const input = channelsPage.centerView.postCreate.input;

        // # Type a slash command with trailing space
        await input.fill('/jira ');

        // * Verify the suggestion list includes 'info'
        await expect(page.locator('#suggestionList').getByText('info', {exact: true})).toBeVisible();

        // # Narrow down the list
        await input.pressSequentially('inf');

        // * Verify only the info sub command is suggested
        await expect(suggestionOptions(page)).toHaveCount(1);
        await expect(page.locator('#suggestionList').getByText('info', {exact: true})).toBeVisible();

        // # Click the info sub command and send it
        await page.locator('#suggestionList').getByText('info', {exact: true}).click();
        await input.press('Enter');

        // * Verify the reply is ephemeral and reports that the Jira plugin is not set up
        const post = channelsPage.centerView.postViews.last();
        await expect(post).toContainText('(Only visible to you)');
        await expect(post).toContainText(JIRA_SETUP_ERROR);
    },
);

/**
 * @objective Verify a plugin command using a static argument list suggests its sub commands and values.
 */
test('MM-T2830 Test an example of a plugin using static list', {tag: ['@slash_commands', '@plugin']}, async ({pw}) => {
    const {channelsPage, page} = await setupSlashCommandChannel(pw);
    const input = channelsPage.centerView.postCreate.input;
    const list = page.locator('#suggestionList');

    // # Type a slash command with trailing space
    await input.fill('/jira ');

    // * Verify the instance sub command is suggested
    await expect(list).toContainText('instance');

    // # Narrow down the list
    await input.pressSequentially('i');

    // * Verify issue, instance and info are suggested
    await expect(list).toContainText('issue');
    await expect(list).toContainText('instance');
    await expect(list).toContainText('info');

    // # Type a nested command
    await input.fill('/jira instance settings ');

    // * Verify the notifications sub command is suggested
    await expect(list).toContainText('notifications');

    // # Pick the notifications sub command
    await input.pressSequentially('notifications ');

    // * Verify on and off are suggested
    await expect(list.getByText('on', {exact: true})).toBeVisible();
    await expect(list.getByText('off', {exact: true})).toBeVisible();

    // # Highlight the second suggestion, accept it, and send the command
    await input.press('ArrowDown');
    await input.press('ArrowDown');
    await input.press('Enter');
    await input.press('Enter');

    // * Verify the reply is ephemeral and reports that the Jira plugin is not set up
    const post = channelsPage.centerView.postViews.last();
    await expect(post).toContainText('(Only visible to you)');
    await expect(post).toContainText(JIRA_SETUP_ERROR);
});

/**
 * @objective Verify a plugin command using a dynamic argument list suggests and executes the chosen value.
 */
test('MM-T2831 Test an example of plugin using dynamic list', {tag: ['@slash_commands', '@plugin']}, async ({pw}) => {
    const {channelsPage, page} = await setupSlashCommandChannel(pw);
    const input = channelsPage.centerView.postCreate.input;
    const list = page.locator('#suggestionList');

    // # Type a slash command with trailing space
    await input.fill('/autocomplete_test dynamic-arg ');

    // * Verify the dynamic suggestions are listed
    await expect(list).toContainText('apple');
    await expect(list).toContainText('banana');

    // # Highlight the second suggestion, accept it, and send the command
    await input.press('ArrowDown');
    await input.press('ArrowDown');
    await input.press('Enter');
    await input.press('Enter');

    // * Verify the reply is ephemeral and shows the chosen argument
    const post = channelsPage.centerView.postViews.last();
    await expect(post).toContainText('(Only visible to you)');
    await expect(post).toContainText('Executed command: /autocomplete_test dynamic-arg banana');
});

/**
 * @objective Verify a slash command can be sent while omitting its optional argument.
 */
test(
    'MM-T2832 Use a slash command that omits the optional argument',
    {tag: ['@slash_commands', '@plugin']},
    async ({pw}) => {
        const {channelsPage} = await setupSlashCommandChannel(pw);

        // # Send a command without the optional argument
        await channelsPage.centerView.postCreate.input.fill('/autocomplete_test optional-arg ');
        await sendCommand(channelsPage.centerView.postCreate.input);

        // * Verify the command executed
        await expect(channelsPage.centerView.postViews.last()).toContainText(
            'Executed command: /autocomplete_test optional-arg',
        );
    },
);

/**
 * @objective Verify a slash command can be sent with its optional argument.
 */
test(
    'MM-T2833 Use a slash command that accepts an optional argument',
    {tag: ['@slash_commands', '@plugin']},
    async ({pw}) => {
        const {channelsPage} = await setupSlashCommandChannel(pw);

        // # Send a command with the optional argument
        await channelsPage.centerView.postCreate.input.fill('/autocomplete_test optional-arg --name1 testarg ');
        await sendCommand(channelsPage.centerView.postCreate.input);

        // * Verify the command executed with the argument
        await expect(channelsPage.centerView.postViews.last()).toContainText(
            'Executed command: /autocomplete_test optional-arg --name1 testarg',
        );
    },
);

/**
 * @objective Verify the help for a system slash command stays visible after a trailing space is typed.
 */
test(
    'MM-T2834 Slash command help stays visible for system slash command',
    {tag: ['@slash_commands', '@plugin']},
    async ({pw}) => {
        const {channelsPage, page} = await setupSlashCommandChannel(pw);
        const input = channelsPage.centerView.postCreate.input;
        const list = page.locator('#suggestionList');

        // # Type a slash command without trailing space
        await input.fill('/rename');

        // * Verify a single suggestion with the command description
        await expect(suggestionOptions(page)).toHaveCount(1);
        await expect(suggestionOptions(page).first().getByText('Rename the channel')).toBeVisible();

        // # Add a trailing space
        await input.pressSequentially(' ');

        // * Verify the description is replaced by the execute entry plus the argument tip
        await expect(page.getByText('Rename the channel')).toHaveCount(0);
        await expect(suggestionOptions(page)).toHaveCount(2);
        await expect(suggestionOptions(page).first().getByText('Execute Current Command')).toBeVisible();
        await expect(list.locator('.slash-command__title', {hasText: '[text]'})).toBeVisible();
    },
);

/**
 * @objective Verify the help for a plugin slash command stays visible after a trailing space is typed.
 */
test('MM-T2835 Slash command help stays visible for plugin', {tag: ['@slash_commands', '@plugin']}, async ({pw}) => {
    const {channelsPage, page} = await setupSlashCommandChannel(pw);

    // # Type a plugin slash command with trailing space
    await channelsPage.centerView.postCreate.input.fill('/jira ');

    // * Verify all sub commands are listed: the 9 sub commands of the Jira plugin and the Execute Current Command row
    await expect(suggestionOptions(page)).toHaveCount(10);
});
