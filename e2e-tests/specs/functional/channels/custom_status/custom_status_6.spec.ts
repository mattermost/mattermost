// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import {expect, test} from '@mattermost/playwright-lib';

import {emojiSelector, headerStatusEmoji} from './custom_status_support';

const customStatus = {
    emoji: 'laughing',
    text: 'Feeling happy',
};

test.describe('Custom Status - Slash Commands', () => {
    /**
     * @objective Verify the /status slash command sets the custom status and posts a confirmation.
     */
    test('MM-T3852_1 should set custom status by slash command', {tag: '@custom_status'}, async ({pw}) => {
        const {adminClient, team, user} = await pw.initSetup();
        await adminClient.patchConfig({TeamSettings: {EnableCustomUserStatuses: true}});
        const {channelsPage, page} = await pw.testBrowser.login(user);
        await channelsPage.goto(team.name, 'town-square');
        await channelsPage.toBeVisible();

        // # Set the custom status using the slash command
        await channelsPage.postMessage(`/status :${customStatus.emoji}: ${customStatus.text}`);

        // * The custom status emoji shows in the global header
        await expect(headerStatusEmoji(page)).toHaveAttribute('data-emoticon', customStatus.emoji);

        // * The last system message says the custom status is set, with the emoji and text
        const lastPost = await channelsPage.getLastPost();
        await expect(lastPost.container).toContainText('Your status is set to “');
        await expect(lastPost.container).toContainText(
            ` ${customStatus.text}”. You can change your status from the status popover in the channel sidebar header.`,
        );
        await expect(lastPost.container.locator(emojiSelector(customStatus.emoji))).toBeVisible();
    });

    /**
     * @objective Verify the /status clear slash command clears the custom status and posts a confirmation.
     */
    test('MM-T3852_2 should clear custom status by slash command', {tag: '@custom_status'}, async ({pw}) => {
        const {adminClient, team, user} = await pw.initSetup();
        await adminClient.patchConfig({TeamSettings: {EnableCustomUserStatuses: true}});
        const {channelsPage, page} = await pw.testBrowser.login(user);
        await channelsPage.goto(team.name, 'town-square');
        await channelsPage.toBeVisible();
        await channelsPage.postMessage(`/status :${customStatus.emoji}: ${customStatus.text}`);
        await expect(headerStatusEmoji(page)).toHaveAttribute('data-emoticon', customStatus.emoji);

        // # Clear the custom status using the slash command
        await channelsPage.postMessage('/status clear');

        // * The custom status emoji is gone from the global header
        await expect(headerStatusEmoji(page)).toHaveCount(0);

        // * The last system message says the status was cleared
        const lastPost = await channelsPage.getLastPost();
        await expect(lastPost.container).toContainText('Your status was cleared.');
    });
});
