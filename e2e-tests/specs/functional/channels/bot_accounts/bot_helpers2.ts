// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import type {Page} from '@playwright/test';
import type {Client4, ClientError} from '@mattermost/client';
import type {Bot} from '@mattermost/types/bots';
import type {Post} from '@mattermost/types/posts';

import {expect, makeTokenClient} from '@mattermost/playwright-lib';
import type {PlaywrightClient4, PlaywrightExtended} from '@mattermost/playwright-lib';

export const BOT_TOKEN_REGEX = /Token: [a-zA-Z0-9]{26}/;

/** Creates a bot through the admin client with a random lowercase username. */
export async function createBot(adminClient: Client4, suffix: string, prefix = 'bot') {
    const username = `${prefix}-${suffix}`.toLowerCase();
    const bot = await adminClient.createBot({
        username,
        display_name: `${prefix} ${suffix}`,
        description: 'Playwright test bot',
    });
    return {
        ...bot,
        display_name: bot.display_name as string,
        fullDisplayName: `${bot.display_name} (@${bot.username})`,
    };
}

/** Creates a user access token for a bot and returns it. */
export async function createBotToken(adminClient: Client4, botUserId: string) {
    const created = await adminClient.createUserAccessToken(botUserId, 'Create token');
    return {token: created.token as string, id: created.id};
}

/**
 * Runs a client request authenticated with a bot token, bypassing the browser session. Resolves to the HTTP status
 * and the created resource: 201 when the request succeeds, otherwise the status code of the client error.
 */
async function asBot<T>(token: string, request: (client: PlaywrightClient4) => Promise<T>) {
    try {
        return {status: 201, data: await request(makeTokenClient(token))};
    } catch (error) {
        return {status: (error as ClientError).status_code ?? 0, data: undefined as unknown as T};
    }
}

export async function postAsBot(token: string, channelId: string, message: string, props?: Record<string, unknown>) {
    return asBot(token, (client) => client.createPost({channel_id: channelId, message, props} as Post));
}

/** Tries to create a bot with a bot token. */
export async function createBotAsBot(token: string, bot: Pick<Bot, 'username' | 'display_name' | 'description'>) {
    return asBot(token, (client) => client.createBot(bot));
}

/** Fills and submits the add bot form, then verifies the confirmation page. */
export async function submitBotForm(page: Page, teamName: string, username: string, displayName = 'Test Bot') {
    await page.locator('#username').fill(username);
    await page.locator('#displayName').fill(displayName);
    await page.locator('#saveBot').click();

    // * Verify the confirmation page and token
    await expect(page).toHaveURL(new RegExp(`/${teamName}/integrations/confirm`));
    expect(page.url()).not.toMatch(/[?&]token=/);
    const confirmation = page.locator('div.backstage-form');
    await expect(confirmation).toContainText('Setup Successful');
    await expect(confirmation).toContainText(BOT_TOKEN_REGEX);
}

/**
 * Per-test setup for the bot API specs: a team, a user, a channel the user belongs to, and a bot with the
 * system_admin role plus an access token. Personal access tokens are enabled for the test and restored in
 * `restoreBotApiConfig`, which specs call from `test.afterEach`.
 */
let restoreConfig: (() => Promise<unknown>) | undefined;

export async function restoreBotApiConfig() {
    const restore = restoreConfig;
    restoreConfig = undefined;
    await restore?.();
}

export async function setupBotApi(pw: PlaywrightExtended) {
    const {adminClient, adminUser, user, userClient, team} = await pw.initSetup();
    const patched = await adminClient.patchConfig({
        ServiceSettings: {EnableUserAccessTokens: true, EnforceMultifactorAuthentication: false},
    });
    restoreConfig = patched.restore;

    const channel = await adminClient.createChannel(
        pw.random.channel({teamId: team.id, name: 'bot-api', displayName: 'Bot API', type: 'O', unique: true}),
    );
    await adminClient.addToChannel(user.id, channel.id);
    await adminClient.addToChannel(adminUser.id, channel.id);

    const bot = await createBot(adminClient, pw.random.id());
    await adminClient.updateUserRoles(bot.user_id, 'system_user system_admin');
    const {token, id: tokenId} = await createBotToken(adminClient, bot.user_id);

    return {adminClient, adminUser, user, userClient, team, channel, bot, token, tokenId};
}
