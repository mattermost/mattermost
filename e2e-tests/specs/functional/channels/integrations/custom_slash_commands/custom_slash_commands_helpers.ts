// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import type {Client4} from '@mattermost/client';
import type {Command} from '@mattermost/types/integrations';
import type {Page} from '@playwright/test';

import {expect} from '@mattermost/playwright-lib';
import type {ChannelsPage} from '@mattermost/playwright-lib';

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
export async function addNewCommandViaUI(page: Page, teamName: string, trigger: string, url: string) {
    // # Open the slash commands page and start adding a command
    await page.goto(`/${teamName}/integrations/commands/installed`);
    await page.locator('#addSlashCommand').click();

    // # Fill in the trigger, display name and URL, then save
    await page.locator('#trigger').fill(trigger);
    await page.locator('#displayName').fill('Test Message');
    await page.locator('#url').fill(url);
    await page.locator('#saveCommand').click();

    // * The setup confirmation page is shown with the token
    await expect(page).toHaveURL(/\/integrations\/commands\/confirm/);
    await expect(page.getByText('Setup Successful')).toBeVisible();
    await expect(page.getByText('Token', {exact: true})).toBeVisible();
}

/**
 * Runs the slash command in the given channel and verifies the response is posted by a bot.
 */
export async function runSlashCommand(
    channelsPage: ChannelsPage,
    teamName: string,
    channelPath: string,
    trigger: string,
) {
    // # Go to the channel and run the command
    await channelsPage.page.goto(`/${teamName}/${channelPath}`);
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
    await expect(lastPost.container.getByText('BOT', {exact: true})).toBeVisible();
}
