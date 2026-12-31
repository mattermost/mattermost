// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import {expect, test} from '@mattermost/playwright-lib';

/**
 * @objective Verify a direct message with a bot shows the bot description in a normal channel header.
 */
test('MM-T1837_1 - DM channel with bot displays a normal header', {tag: '@messaging'}, async ({pw}) => {
    const {adminClient, user, team} = await pw.initSetup();
    const description = 'Helps with chores';
    const patched = await adminClient.patchConfig({ServiceSettings: {EnableBotAccountCreation: true}});

    try {
        const bot = await adminClient.createBot({
            username: `bot${pw.random.id()}`,
            display_name: 'Chore bot',
            description,
        });
        await adminClient.addToTeam(team.id, bot.user_id);
        await adminClient.createDirectChannel([user.id, bot.user_id]);

        // # Open the direct message with the bot
        const {channelsPage, page} = await pw.testBrowser.login(user);
        await channelsPage.goto(team.name, 'off-topic');
        await channelsPage.toBeVisible();
        await channelsPage.goto(team.name, `@${bot.username}`);
        await channelsPage.toBeVisible();

        // * The channel header is visible and shows the bot description
        await expect(page.locator('#channelHeaderInfo')).toBeVisible();
        await expect(page.locator('#channelHeaderDescription .header-description__text p')).toHaveText(description);
    } finally {
        await patched.restore();
    }
});

const matterpollUrl =
    'https://github.com/matterpoll/matterpoll/releases/download/v1.10.0/com.github.matterpoll.matterpoll-1.10.0.tar.gz';
const matterpollId = 'com.github.matterpoll.matterpoll';

/**
 * @objective Verify a direct message with a bot created by a plugin shows that bot's description in the channel header.
 */
test('MM-T1837_2 - DM channel with bot from plugin displays a normal header', {tag: '@messaging'}, async ({pw}) => {
    test.setTimeout(120000);
    const {adminClient, user, team} = await pw.initSetup();
    const patched = await adminClient.patchConfig({
        PluginSettings: {Enable: true, EnableUploads: true},
        ServiceSettings: {EnableBotAccountCreation: true},
    });

    try {
        // # Install Matterpoll 1.10.0, which supports this server, and let it create its bot
        const bytes = await (await fetch(matterpollUrl)).arrayBuffer();
        const bundle = new File([bytes], 'com.github.matterpoll.matterpoll-1.10.0.tar.gz');
        await adminClient.uploadPlugin(bundle, true);
        await adminClient.enablePlugin(matterpollId);
        await expect
            .poll(async () => {
                const bots = await adminClient.getBots(0, 200);
                return bots.some((bot) => bot.username === 'matterpoll');
            })
            .toBe(true);
        const bot = (await adminClient.getBots(0, 200)).find((candidate) => candidate.username === 'matterpoll');
        if (!bot) {
            throw new Error('Matterpoll bot was not created');
        }
        await adminClient.addToTeam(team.id, bot.user_id);
        await adminClient.createDirectChannel([user.id, bot.user_id]);

        // # Open the direct message with the plugin bot
        const {channelsPage, page} = await pw.testBrowser.login(user);
        await channelsPage.goto(team.name, `@${bot.username}`);
        await channelsPage.toBeVisible();

        // * The channel header is visible and shows the bot description
        await expect(page.locator('#channelHeaderInfo')).toBeVisible();
        await expect(page.locator('#channelHeaderDescription .header-description__text p')).toHaveText('Poll Bot');
    } finally {
        await adminClient.disablePlugin(matterpollId).catch(() => undefined);
        await patched.restore();
    }
});
