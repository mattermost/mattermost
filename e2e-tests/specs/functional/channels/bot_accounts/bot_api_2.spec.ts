// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import type {UserProfile} from '@mattermost/types/users';

import {expect, test} from '@mattermost/playwright-lib';
import type {PlaywrightExtended} from '@mattermost/playwright-lib';

import {createBotAsBot, postAsBot, restoreBotApiConfig, setupBotApi} from './bot_helpers2';
import {botRow} from './bot_list_helpers';

test.afterEach(async () => {
    await restoreBotApiConfig();
});

async function expectPostInChannel(
    pw: PlaywrightExtended,
    adminUser: UserProfile,
    teamName: string,
    channelName: string,
    postId: string,
    message: string,
) {
    const {channelsPage} = await pw.testBrowser.login(adminUser);
    await channelsPage.goto(teamName, channelName);
    await channelsPage.toBeVisible();

    // * Verify the post was created
    await expect(channelsPage.page.locator(`#postMessageText_${postId}`)).toContainText(message);
}

/**
 * @objective Verify a system admin bot can post to a private channel it does not belong to.
 */
test(
    'MM-T1870 BOT has a system admin role and can also post to private channels they do not belong to',
    {tag: ['@bot_accounts', '@mfa_enforcement']},
    async ({pw}) => {
        const {adminClient, adminUser, team, bot, token} = await setupBotApi(pw);
        const channel = await adminClient.createChannel(
            pw.random.channel({
                teamId: team.id,
                name: 'bot-private',
                displayName: 'Bot Private',
                type: 'P',
                unique: true,
            }),
        );
        await adminClient.addToChannel(adminUser.id, channel.id);
        const message = `this is a bot message ${bot.display_name}`;

        // # Post as the bot
        const {data} = await postAsBot(token, channel.id, `${message} to @${adminUser.username}`);

        // * Verify the post is visible in the channel
        await expectPostInChannel(pw, adminUser, team.name, channel.name, data.id, message);
    },
);

/**
 * @objective Verify a bot can post to a DM channel it does not belong to.
 */
test('MM-T1872 Bot can post to DM channel', {tag: ['@bot_accounts', '@mfa_enforcement']}, async ({pw}) => {
    const {adminClient, adminUser, user, team, bot, token} = await setupBotApi(pw);
    const dm = await adminClient.createDirectChannel([user.id, adminUser.id]);
    const message = `this is a bot message ${bot.display_name}`;

    // # Post as the bot
    const {status, data} = await postAsBot(token, dm.id, message);
    expect(status).toBe(201);

    // * Verify the post is visible in the DM
    await expectPostInChannel(pw, adminUser, team.name, dm.name, data.id, message);
});

/**
 * @objective Verify bots can still post when multi-factor authentication is enforced.
 */
test('MM-T1874 Bots can post when MFA is enforced', {tag: ['@bot_accounts', '@mfa_enforcement']}, async ({pw}) => {
    const {adminClient, adminUser, team, channel, bot, token} = await setupBotApi(pw);
    const props = {attachments: [{pretext: 'Look some text', text: 'This is text'}]};

    // # Post as the bot
    const msg1 = `this is a bot message ${bot.display_name}`;
    const first = await postAsBot(token, channel.id, msg1, props);
    expect(first.status).toBe(201);

    // * Verify the post is shown
    await expectPostInChannel(pw, adminUser, team.name, channel.name, first.data.id, msg1);

    // # Enforce MFA and post again as the bot
    await adminClient.patchConfig({ServiceSettings: {EnforceMultifactorAuthentication: true}});
    const msg2 = `this is a bot message2 ${bot.display_name}`;
    const second = await postAsBot(token, channel.id, msg2, props);

    // * Verify the bot can still post
    expect(second.status).toBe(201);
    await expectPostInChannel(pw, adminUser, team.name, channel.name, second.data.id, msg2);
});

/**
 * @objective Verify a bot cannot create another bot.
 */
test('MM-T1875 A bot cannot create another bot', {tag: ['@bot_accounts', '@mfa_enforcement']}, async ({pw}) => {
    const {bot, token} = await setupBotApi(pw);

    // # Try to create a new bot using the bot token
    const {status} = await createBotAsBot(token, {
        username: `${bot.display_name}333`.toLowerCase().replace(/[^a-z0-9._-]/g, ''),
        display_name: 'some text',
        description: 'some text',
    });

    // * Verify the request was denied
    expect(status).toBe(403);
});

/**
 * @objective Verify a bot can be disabled, cannot post while disabled, and posts again once re-enabled.
 */
test('MM-T1877 Reactivate a deactivated bot', {tag: ['@bot_accounts', '@mfa_enforcement']}, async ({pw}) => {
    const {adminClient, adminUser, user, team, bot, token} = await setupBotApi(pw);
    const dm = await adminClient.createDirectChannel([user.id, adminUser.id]);
    const msg1 = `this is a bot message ${bot.display_name}`;
    const msg2 = `this is a bot message2 ${bot.display_name}`;

    // # Post as the bot
    const first = await postAsBot(token, dm.id, msg1);
    expect(first.status).toBe(201);
    await expectPostInChannel(pw, adminUser, team.name, dm.name, first.data.id, msg1);

    // # Disable the bot from the Bot Accounts page
    const {page} = await pw.testBrowser.login(adminUser);
    await page.goto(`/${team.name}/integrations/bots`);

    // # Narrow the paginated list to this bot, which moves out of the first page once disabled
    await page.getByRole('searchbox', {name: 'Search Bot Accounts'}).fill(bot.username);
    await botRow(page, bot.fullDisplayName).getByText('Disable', {exact: true}).first().click();
    await expect(botRow(page, bot.fullDisplayName).getByText('Enable', {exact: true}).first()).toBeVisible();

    // * Verify posting fails while disabled
    await expect.poll(async () => (await postAsBot(token, dm.id, msg2)).status).toBe(401);

    // # Enable the bot again
    await botRow(page, bot.fullDisplayName).getByText('Enable', {exact: true}).first().click();
    await expect(botRow(page, bot.fullDisplayName).getByText('Disable', {exact: true}).first()).toBeVisible();

    // * Verify posting works again
    const again = await postAsBot(token, dm.id, msg2);
    expect(again.status).toBe(201);
    await expectPostInChannel(pw, adminUser, team.name, dm.name, again.data.id, msg2);
});

/**
 * @objective Verify a disabled bot token cannot be used to post and works again once re-enabled.
 */
test('MM-T1878 Disable token can not be used to post', {tag: ['@bot_accounts', '@mfa_enforcement']}, async ({pw}) => {
    const {adminClient, adminUser, user, team, bot, token, tokenId} = await setupBotApi(pw);
    const dm = await adminClient.createDirectChannel([user.id, adminUser.id]);
    const msg1 = `this is a bot message ${bot.display_name}`;
    const msg2 = `this is a bot message2 ${bot.display_name}`;

    // # Post as the bot
    const first = await postAsBot(token, dm.id, msg1);
    expect(first.status).toBe(201);
    await expectPostInChannel(pw, adminUser, team.name, dm.name, first.data.id, msg1);

    // # Disable the bot token
    const {page} = await pw.testBrowser.login(adminUser);
    await page.goto(`/${team.name}/integrations/bots`);
    await expect(botRow(page, bot.fullDisplayName)).toBeVisible();
    await page.locator(`[id="${tokenId}_deactivate"]`).click();

    // * Verify posting fails
    await expect.poll(async () => (await postAsBot(token, dm.id, msg2)).status).toBe(401);

    // # Enable the token again
    await page.reload();
    await expect(page.getByText('Bot Accounts').first()).toBeVisible();
    await page.locator(`[id="${tokenId}_activate"]`).click();

    // * Verify posting works again
    await expect.poll(async () => (await postAsBot(token, dm.id, msg2)).status).toBe(201);
});

/**
 * @objective Verify a deleted bot token cannot be used to post.
 */
test('MM-T1880 Deleted token can not be used to post', {tag: ['@bot_accounts', '@mfa_enforcement']}, async ({pw}) => {
    const {adminClient, adminUser, user, team, bot, token, tokenId} = await setupBotApi(pw);
    const dm = await adminClient.createDirectChannel([user.id, adminUser.id]);
    const msg1 = `this is a bot message ${bot.display_name}`;
    const msg2 = `this is a bot message2 ${bot.display_name}`;

    // # Post as the bot
    const first = await postAsBot(token, dm.id, msg1);
    expect(first.status).toBe(201);
    await expectPostInChannel(pw, adminUser, team.name, dm.name, first.data.id, msg1);

    // # Delete the bot token from the Bot Accounts page
    const {page} = await pw.testBrowser.login(adminUser);
    await page.goto(`/${team.name}/integrations/bots`);
    await expect(botRow(page, bot.fullDisplayName)).toBeVisible();
    await page.locator(`[id="${tokenId}_delete"]`).click();
    await page.locator('#confirmModalButton').click();

    // * Verify posting fails
    await expect.poll(async () => (await postAsBot(token, dm.id, msg2)).status).toBe(401);
});
