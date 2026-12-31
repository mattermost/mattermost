// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import {expect, test} from '@mattermost/playwright-lib';

import {benchmarkInteraction} from './utils';

test.describe('Message', () => {
    /**
     * @objective Benchmark the browser cost of the current user posting a message in an empty channel.
     */
    test(
        'Current user posting message in empty channel',
        {tag: ['@channels', '@messaging', '@benchmark']},
        async ({pw}, testInfo) => {
            const {team, user} = await pw.initSetup();
            const {channelsPage, page} = await pw.testBrowser.login(user);
            await channelsPage.goto(team.name, 'off-topic');
            await channelsPage.toBeVisible();

            // # Wait for posts to load
            await expect(channelsPage.centerView.postListContent).toBeVisible();

            await benchmarkInteraction(page, testInfo, 'postMessageInEmptyChannel', async () => {
                // # Post message "One"
                await channelsPage.postMessage('One');

                // * The message was created
                const lastPost = await channelsPage.getLastPost();
                await expect(lastPost.messageText).toHaveText('One');
            });
        },
    );

    /**
     * @objective Benchmark the browser cost of typing one character into the create post textbox.
     */
    test(
        'Typing one character into create post textbox',
        {tag: ['@channels', '@messaging', '@benchmark']},
        async ({pw}, testInfo) => {
            const {team, user} = await pw.initSetup();
            const {channelsPage, page} = await pw.testBrowser.login(user);
            await channelsPage.goto(team.name, 'off-topic');
            await channelsPage.toBeVisible();

            // # Wait for posts to load
            await expect(channelsPage.centerView.postListContent).toBeVisible();

            await benchmarkInteraction(page, testInfo, 'typeOneCharacter', async () => {
                // # Push a character key such as "A"
                const input = channelsPage.centerView.postCreate.input;
                await input.pressSequentially('A');

                // * The character was typed
                await expect(input).toHaveValue('A');
            });
        },
    );
});
