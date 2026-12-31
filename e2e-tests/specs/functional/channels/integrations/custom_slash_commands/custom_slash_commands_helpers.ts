// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import type {Client4} from '@mattermost/client';
import type {Command} from '@mattermost/types/integrations';

import {expect} from '@mattermost/playwright-lib';
import type {ChannelsPage, IntegrationsPage} from '@mattermost/playwright-lib';

/**
 * Creates a custom slash command through the API.
 */
export async function createCommand(
    adminClient: Client4,
    teamId: string,
    trigger: string,
    url: string,
    overrides: Partial<Command> = {},
) {
    return adminClient.addCommand({
        team_id: teamId,
        trigger,
        method: 'P',
        url,
        display_name: 'Test Message',
        ...overrides,
    } as Command);
}

/**
 * Creates a custom slash command through the "Add Slash Command" UI and verifies the confirmation page.
 */
export async function addNewCommandViaUI(
    integrationsPage: IntegrationsPage,
    teamName: string,
    trigger: string,
    url: string,
) {
    const {list, form, confirmation, page} = integrationsPage;

    // # Open the slash commands page and start adding a command
    await integrationsPage.gotoInstalledCommands(teamName);
    await list.add('slashCommands');

    // # Fill in the trigger, display name and URL, then save
    await form.trigger.fill(trigger);
    await form.displayName.fill('Test Message');
    await form.url.fill(url);
    await form.saveCommand.click();

    // * The setup confirmation page is shown with the token
    await expect(page).toHaveURL(/\/integrations\/commands\/confirm/);
    await confirmation.toShowToken();
}

/**
 * Runs the slash command in the given channel and verifies the response is posted by a bot.
 */
export async function runSlashCommand(
    channelsPage: ChannelsPage,
    teamName: string,
    channelName: string,
    trigger: string,
) {
    // # Go to the channel (or "@username" for a direct message) and run the command
    await channelsPage.goto(teamName, channelName);
    await channelsPage.toBeVisible();
    const input = channelsPage.centerView.postCreate.input;
    await input.fill(`/${trigger}`);

    // # Press Enter until the command is submitted: the first Enter may only pick the autocomplete suggestion
    await expect(async () => {
        await input.press('Enter');
        await expect(input).toHaveText('', {timeout: 2000});
    }).toPass({timeout: 15000});

    // * The response is posted with a BOT tag
    const lastPost = await channelsPage.getLastPost();
    await expect(lastPost.markdown.botTag).toBeVisible();
}
