// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import {expect, test, sendMessageToChannelUrl} from '@mattermost/playwright-lib';
import type {PlaywrightExtended} from '@mattermost/playwright-lib';

import {addNewCommandViaUI, createCommand, runSlashCommand} from './custom_slash_commands_helpers';

const trigger = 'test-message';

async function setup(pw: PlaywrightExtended) {
    const {adminClient, adminUser, team} = await pw.initSetup();
    const session = await pw.testBrowser.login(adminUser!);
    return {adminClient, team, ...session};
}

test.describe('Slash commands page', () => {
    test.beforeEach(async ({pw, request}) => {
        await pw.requireWebhook(request);
    });

    /**
     * @objective Verify a trigger word cannot begin with a slash.
     */
    test('MM-T690 Add custom slash command: / error', {tag: '@integrations'}, async ({pw}) => {
        const {team, page} = await setup(pw);

        // # Open the slash commands page and add a command with a trigger starting with a slash
        await page.goto(`/${team.name}/integrations/commands/installed`);
        await page.locator('#addSlashCommand').click();
        await page.locator('#trigger').fill('//input');
        await page.locator('#saveCommand').click();

        // * The error is shown
        await expect(page.getByText('A trigger word cannot begin with a /')).toBeVisible();
    });

    /**
     * @objective Verify a trigger word is required.
     */
    test('MM-T691 Error: trigger word required', {tag: '@integrations'}, async ({pw}) => {
        const {team, page} = await setup(pw);

        // # Add a command with no trigger word
        await page.goto(`/${team.name}/integrations/commands/installed`);
        await page.locator('#addSlashCommand').click();
        await page.locator('#url').fill('http://example.com');
        await page.locator('#saveCommand').click();

        // * The error is shown
        await expect(page.getByText('A trigger word is required')).toBeVisible();
    });

    /**
     * @objective Verify a trigger word cannot contain spaces.
     */
    test('MM-T692 Error: no spaces in trigger word', {tag: '@integrations'}, async ({pw}) => {
        const {team, page} = await setup(pw);

        // # Add a command whose trigger word contains a space
        await page.goto(`/${team.name}/integrations/commands/installed`);
        await page.locator('#addSlashCommand').click();
        await page.locator('#trigger').fill('trigger with space');
        await page.locator('#saveCommand').click();

        // * The error is shown
        await expect(page.getByText('A trigger word must not contain spaces')).toBeVisible();
    });

    /**
     * @objective Verify a request URL is required.
     */
    test('MM-T693 Error: URL required', {tag: '@integrations'}, async ({pw}) => {
        const {team, page} = await setup(pw);

        // # Add a command with no URL
        await page.goto(`/${team.name}/integrations/commands/installed`);
        await page.locator('#addSlashCommand').click();
        await page.locator('#trigger').fill('test');
        await page.locator('#saveCommand').click();

        // * The error is shown
        await expect(page.getByText('A request URL is required')).toBeVisible();
    });

    /**
     * @objective Verify a trigger word already in use cannot be used by a second command.
     */
    test('MM-T694 Error: trigger word in use', {tag: '@integrations'}, async ({pw}) => {
        const triggerWord = 'my_trigger_word';
        const url = 'http://test.com';
        const {adminClient, team, page} = await setup(pw);

        // # Create a command using the trigger word
        await createCommand(adminClient, team.id, triggerWord, url);

        // # Add another command with the same trigger word and URL
        await page.goto(`/${team.name}/integrations/commands/installed`);
        await page.locator('#addSlashCommand').click();
        await page.locator('#trigger').fill(triggerWord);
        await page.locator('#url').fill(url);
        await page.locator('#saveCommand').click();

        // * The error is shown
        await expect(page.getByText('This trigger word is already in use. Please choose another word.')).toBeVisible();
    });

    /**
     * @objective Verify a custom slash command created in the UI can be run and replies as a bot.
     */
    test('MM-T695 Run custom slash command', {tag: '@integrations'}, async ({pw}) => {
        const {adminClient, team, page, channelsPage} = await setup(pw);
        const townSquare = await adminClient.getChannelByName(team.id, 'town-square');

        // # Create the command in the UI
        await addNewCommandViaUI(page, team.name, trigger, sendMessageToChannelUrl(townSquare.id));

        // # Run it in town square
        // * The response is posted by a bot
        await runSlashCommand(channelsPage, team.name, 'channels/town-square', trigger);
    });

    /**
     * @objective Verify cancelling out of editing a slash command keeps its URL unchanged.
     */
    test('MM-T698 Cancel out of edit', {tag: '@integrations'}, async ({pw}) => {
        const {adminClient, team, page} = await setup(pw);
        await createCommand(adminClient, team.id, trigger, 'http://example.com');

        // # Open the slash commands page and edit the command
        await page.goto(`/${team.name}/integrations/commands/installed`);
        await page.getByRole('link', {name: 'Edit'}).click();

        // # Change the URL and cancel
        await page.locator('#url').fill('http://mattermost.com');
        await page.getByRole('link', {name: 'Cancel'}).click();

        // # Edit again
        await page.getByRole('link', {name: 'Edit'}).click();

        // * The URL is unchanged
        await expect(page.locator('#url')).toHaveValue('http://example.com');
    });

    /**
     * @objective Verify a slash command can be edited and still runs afterwards.
     */
    test('MM-T699 Edit custom slash command', {tag: '@integrations'}, async ({pw}) => {
        const {adminClient, team, page, channelsPage} = await setup(pw);
        const townSquare = await adminClient.getChannelByName(team.id, 'town-square');
        await createCommand(adminClient, team.id, trigger, sendMessageToChannelUrl(townSquare.id));

        // # Edit the display name
        await page.goto(`/${team.name}/integrations/commands/installed`);
        await page.getByRole('link', {name: 'Edit'}).click();
        await page.locator('#displayName').fill('Test Message - Edit');
        await page.locator('#saveCommand').click();

        // * The update is shown in the list
        await expect(page.getByText('Test Message - Edit')).toBeVisible();

        // # Run the command
        // * The response is posted by a bot
        await runSlashCommand(channelsPage, team.name, 'channels/town-square', trigger);
    });
});
