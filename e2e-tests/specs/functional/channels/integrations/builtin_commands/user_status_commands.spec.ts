// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import {expect, test} from '@mattermost/playwright-lib';
import type {ChannelsPage} from '@mattermost/playwright-lib';

import {gotoChannelAs} from './helpers';

const testCases = [
    {command: '/away', status: 'Away', message: 'You are now away'},
    {
        command: '/dnd',
        status: 'Do not disturb',
        message:
            'Do Not Disturb is enabled. You will not receive desktop or mobile push notifications until Do Not Disturb is turned off.',
    },
    {command: '/offline', status: 'Offline', message: 'You are now offline'},
    {command: '/online', status: 'Online', message: 'You are now online'},
];

async function verifyUserStatus(channelsPage: ChannelsPage, testCase: (typeof testCases)[number], compact: boolean) {
    // * The user status is as indicated
    await expect(channelsPage.page.locator('#userAccountMenuButtonDescribedBy')).toContainText(
        `Status is "${testCase.status}"`,
    );

    // * The ephemeral message is posted by System as expected
    const lastPost = await channelsPage.getLastPost();
    await expect(lastPost.container).toContainText('System');
    await expect(lastPost.container).toContainText(testCase.message);
    if (compact) {
        await expect(lastPost.messageText).toHaveText(`${testCase.message} (Only visible to you)`);
    } else {
        await expect(lastPost.messageText).toHaveText(testCase.message);
        await expect(lastPost.container.getByText('(Only visible to you)')).toBeVisible();
    }
}

/**
 * @objective Verify built-in status slash commands change the user status when posted in compact display mode.
 */
test('I18456 Built-in slash commands: change user status via post', {tag: '@integrations'}, async ({pw}) => {
    const {adminClient, team, user, userClient} = await pw.initSetup();
    await userClient.savePreferences(user.id, [
        {user_id: user.id, category: 'display_settings', name: 'message_display', value: 'compact'},
    ]);
    const {channelsPage} = await gotoChannelAs(pw, user, team.name, 'off-topic');

    for (const testCase of testCases) {
        // # Ensure the user starts online, then post the command
        await adminClient.updateStatus({user_id: user.id, status: 'online'});
        await channelsPage.centerView.postMessage(`${testCase.command} `);

        // * The status and ephemeral message are as expected
        await verifyUserStatus(channelsPage, testCase, true);
    }
});

/**
 * @objective Verify built-in status slash commands change the user status when picked from the suggestion list in
 * clean display mode.
 */
test('I18456 Built-in slash commands: change user status via suggestion list', {tag: '@integrations'}, async ({pw}) => {
    const {adminClient, team, user, userClient} = await pw.initSetup();
    await userClient.savePreferences(user.id, [
        {user_id: user.id, category: 'display_settings', name: 'message_display', value: 'clean'},
    ]);
    const {channelsPage} = await gotoChannelAs(pw, user, team.name, 'off-topic');
    const postCreate = channelsPage.centerView.postCreate;

    for (const testCase of testCases) {
        await adminClient.updateStatus({user_id: user.id, status: 'online'});

        // # Type "/" in the textbox
        await postCreate.input.fill('/');

        // * The suggestion list is visible; pick the command
        await expect(postCreate.suggestionList).toBeVisible();
        await postCreate.suggestionList
            .getByText(new RegExp(`^${testCase.command}\\b`))
            .first()
            .click();

        // # Hit enter
        await postCreate.input.press('Enter');

        await verifyUserStatus(channelsPage, testCase, false);
    }
});
