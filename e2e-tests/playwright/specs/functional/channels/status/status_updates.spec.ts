// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import {expect, test} from '@mattermost/playwright-lib';
import type {ChannelsPage} from '@mattermost/playwright-lib';

const statuses = [
    {menu: 'Away', label: 'Away', command: '/away', reply: 'You are now away'},
    {menu: 'Offline', label: 'Offline', command: '/offline', reply: 'You are now offline'},
    {menu: 'Online', label: 'Online', command: '/online', reply: 'You are now online'},
] as const;

/**
 * @objective Verify the account menu updates the current user's status immediately.
 */
test('account menu status changes show immediately', {tag: '@status'}, async ({pw}) => {
    const {user, team} = await pw.initSetup();

    // # Open a channel
    const {channelsPage} = await pw.testBrowser.login(user);
    await channelsPage.goto(team.name, 'off-topic');
    await channelsPage.toBeVisible();

    // * The user starts online
    await expectStatus(channelsPage, 'Online');

    // # Set Away, Offline, then Online from the account menu
    for (const status of statuses) {
        const menu = await channelsPage.openUserAccountMenu();
        await menu.container.getByRole('menuitem', {name: status.menu, exact: true}).click();

        // * The account button describes the new status
        await expectStatus(channelsPage, status.label);
    }
});

/**
 * @objective Verify slash commands update the current user's status immediately.
 */
test('slash command status changes show immediately', {tag: '@status'}, async ({pw}) => {
    const {user, team} = await pw.initSetup();
    const commands = [
        {command: '/away', reply: 'You are now away', label: 'Away'},
        {command: '/offline', reply: 'You are now offline', label: 'Offline'},
        {
            command: '/dnd',
            reply: 'Do Not Disturb is enabled',
            label: 'Do not disturb',
        },
        {command: '/online', reply: 'You are now online', label: 'Online'},
    ];

    // # Open a channel
    const {channelsPage} = await pw.testBrowser.login(user);
    await channelsPage.goto(team.name, 'off-topic');
    await channelsPage.toBeVisible();

    // * The user starts online
    await expectStatus(channelsPage, 'Online');

    for (const status of commands) {
        // # Run the status command. The send button posts it even when a suggestion is open.
        await channelsPage.centerView.postCreate.writeMessage(`${status.command} `);
        await channelsPage.centerView.postCreate.sendMessage();

        // * The server confirms the status and the account button matches it
        await expect(channelsPage.centerView.container.getByText(status.reply).last()).toBeVisible();
        await expectStatus(channelsPage, status.label);
    }
});

async function expectStatus(channelsPage: ChannelsPage, label: string) {
    await expect(channelsPage.page.locator('#userAccountMenuButtonDescribedBy')).toHaveText(`Status is "${label}".`);
}
