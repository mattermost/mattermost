// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import {expect, test} from '@mattermost/playwright-lib';

import {createBot, createBotToken, postAsBot, restoreBotApiConfig, setupBotApi} from './bot_helpers2';

test.afterEach(async () => {
    await restoreBotApiConfig();
});

/**
 * @objective Verify only system admins see the Integrations entry in the product switch menu.
 */
test('MM-T1862 Only system admin are able to create bots', {tag: '@bot_accounts'}, async ({pw}) => {
    const {adminUser, user, team} = await setupBotApi(pw);

    // # Open the product switch menu as the system admin
    const admin = await pw.testBrowser.login(adminUser);
    await admin.channelsPage.goto(team.name, 'town-square');
    await admin.channelsPage.toBeVisible();
    await admin.channelsPage.postMessage('hello');
    const adminMenu = await admin.channelsPage.globalHeader.openSwitchProductMenu();
    await expect(adminMenu.integrationsMenuItem).toBeVisible();

    // # Click Integrations
    await adminMenu.openIntegrations();

    // * Verify the integrations page is shown
    await expect(admin.page).toHaveURL(new RegExp(`/${team.name}/integrations`));
    await expect(admin.page.locator('.backstage-header').getByText('Integrations')).toBeVisible();

    // # Log in as a regular user and open the product switch menu
    const regular = await pw.testBrowser.login(user);
    await regular.channelsPage.goto(team.name, 'town-square');
    await regular.channelsPage.toBeVisible();
    const regularMenu = await regular.channelsPage.globalHeader.openSwitchProductMenu();

    // * Verify Integrations is not shown
    await expect(regularMenu.integrationsMenuItem).toHaveCount(0);
});

/**
 * @objective Verify a regular user cannot create a bot through the API.
 */
test('MM-T1863 Only System Admin are able to create bots (API)', {tag: '@bot_accounts'}, async ({pw}) => {
    const {userClient} = await setupBotApi(pw);

    // # Try to create a new bot as a regular user
    // * Verify the request is denied
    await expect(
        userClient.createBot({
            username: `stay-enabled-bot-${pw.random.id()}`.toLowerCase(),
            display_name: 'some text',
            description: 'some text',
        }),
    ).rejects.toMatchObject({status_code: 403});
});

/**
 * @objective Verify a bot can be created through the API as a system admin.
 */
test('MM-T1864 Create bot (API)', {tag: '@bot_accounts'}, async ({pw}) => {
    const {adminClient} = await setupBotApi(pw);

    // # Create a bot through the API
    // * Verify the bot was created
    const bot = await createBot(adminClient, pw.random.id());
    expect(bot.user_id).toBeTruthy();
});

/**
 * @objective Verify a post created with a bot token appears in the channel.
 */
test('MM-T1865 Create post as bot', {tag: '@bot_accounts'}, async ({pw}) => {
    const {adminUser, team, channel, bot, token} = await setupBotApi(pw);
    const message = `this is a bot message ${bot.display_name}`;

    // # Post as the bot with its token
    const {status} = await postAsBot(token, channel.id, message, {
        attachments: [{pretext: 'Look some text', text: 'This is text'}],
    });
    expect(status).toBe(201);

    // # View the channel as the admin
    const {channelsPage} = await pw.testBrowser.login(adminUser);
    await channelsPage.goto(team.name, channel.name);
    await channelsPage.toBeVisible();

    // * Verify the post was created
    await expect(channelsPage.centerView.container.getByText(message, {exact: true})).toBeVisible();
});

/**
 * @objective Verify two consecutive bot posts to the same channel collapse the avatar on the second one.
 */
test('MM-T1866 Create two posts in a row to the same channel', {tag: '@bot_accounts'}, async ({pw}) => {
    const {adminUser, team, channel, bot, token} = await setupBotApi(pw);
    const props = {attachments: [{pretext: 'Look some text', text: 'This is text'}]};
    const msg1 = `this is a bot message ${bot.display_name}`;
    const msg2 = `this is a bot message2 ${bot.display_name}`;
    // # Post twice as the bot with the same attachment props
    const post1 = (await postAsBot(token, channel.id, msg1, props)).data;
    const post2 = (await postAsBot(token, channel.id, msg2, props)).data;

    const {channelsPage} = await pw.testBrowser.login(adminUser);
    await channelsPage.goto(team.name, channel.name);

    // * Verify both posts, the avatar on the first and none on the second
    const first = await channelsPage.centerView.getPostById(post1.id);
    const second = await channelsPage.centerView.getPostById(post2.id);
    await expect(first.container).toContainText(msg1);
    await expect(second.container).toContainText(msg2);
    await expect(first.container.locator('.Avatar')).toBeVisible();
    await expect(second.container).toHaveClass(/same--user/);
});

/**
 * @objective Verify a bot post that includes an at-mention highlights the mention.
 */
test('MM-T1867 Post as a bot and include an @ mention', {tag: '@bot_accounts'}, async ({pw}) => {
    const {adminUser, team, channel, bot, token} = await setupBotApi(pw);
    const message = `this is a bot message ${bot.display_name}`;

    // # Post as the bot mentioning the admin
    const {data} = await postAsBot(token, channel.id, `${message} to @${adminUser.username}`);

    // # View the channel as the admin
    const {channelsPage} = await pw.testBrowser.login(adminUser);
    await channelsPage.goto(team.name, channel.name);
    await channelsPage.toBeVisible();

    // * Verify the post was created with a highlighted mention
    const postText = channelsPage.page.locator(`#postMessageText_${data.id}`);
    await expect(postText).toContainText(message);
    await expect(postText.locator('.mention--highlight').first()).toBeVisible();
});

/**
 * @objective Verify a bot with the member role that is not in the channel or team cannot post.
 */
test('MM-T1868 BOT has a member role and is not in target channel and team', {tag: '@bot_accounts'}, async ({pw}) => {
    const {adminClient, channel} = await setupBotApi(pw);

    // # Create a member bot with a token
    const memberBot = await createBot(adminClient, pw.random.id());
    const {token} = await createBotToken(adminClient, memberBot.user_id);

    // # Try posting
    const {status} = await postAsBot(token, channel.id, `this is a bot message ${memberBot.username}`);

    // * Verify posting was not allowed
    expect(status).toBe(403);
});

/**
 * @objective Verify a bot with the system admin role can post to a channel it does not belong to.
 */
test(
    'MM-T1869 BOT has a system admin role and is not in target channel and team',
    {tag: '@bot_accounts'},
    async ({pw}) => {
        const {channel, token} = await setupBotApi(pw);

        // # Try posting
        const {status} = await postAsBot(token, channel.id, `this is a bot message ${pw.random.id()}`);

        // * Verify posting was allowed
        expect(status).toBe(201);
    },
);
