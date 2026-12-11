// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import {CollapsedThreads} from '@mattermost/types/config';

import {expect, SystemConsolePage, test, type ChannelsPage} from '@mattermost/playwright-lib';

async function visitSystemConsoleAndReturn(channelsPage: ChannelsPage) {
    const menu = await channelsPage.globalHeader.openSwitchProductMenu();
    await menu.openSystemConsole();
    const systemConsole = new SystemConsolePage(channelsPage.page);
    await systemConsole.navbar.toBeVisible();
    await systemConsole.navbar.clickBack();
    await channelsPage.toBeVisible();
}

async function expectRhsTitle(channelsPage: ChannelsPage, title: string) {
    await channelsPage.sidebarRight.toBeVisible();
    await expect(channelsPage.sidebarRight.container.getByText(title, {exact: true}).first()).toBeVisible();
}

/**
 * @objective Verify channel info stays open in the RHS after a visit to the System Console.
 */
test(
    'MM-44435 - should be able to open channel info, visit the system console and come back without issues',
    {tag: '@channel'},
    async ({pw}) => {
        const {adminClient, adminUser, team} = await pw.initSetup();
        const channel = await adminClient.createChannel(
            pw.random.channel({teamId: team.id, name: 'rhs-info', displayName: 'RHS Info', type: 'O', unique: true}),
        );

        const {channelsPage} = await pw.testBrowser.login(adminUser);
        await channelsPage.goto(team.name, channel.name);
        await channelsPage.toBeVisible();

        // # Open channel info, visit the System Console, and come back
        await channelsPage.openChannelInfo();
        await expectRhsTitle(channelsPage, 'Info');
        await visitSystemConsoleAndReturn(channelsPage);

        // * Channel info is still open
        await expectRhsTitle(channelsPage, 'Info');
    },
);

/**
 * @objective Verify Recent Mentions stays open after a visit to the System Console.
 */
test(
    'MM-T5311 - should be able to open recent mentions, visit the system console and come back without issues',
    {tag: '@channel'},
    async ({pw}) => {
        // * Verify the outcome
        const {adminClient, adminUser, team} = await pw.initSetup();
        const channel = await adminClient.createChannel(
            pw.random.channel({
                teamId: team.id,
                name: 'rhs-mentions',
                displayName: 'RHS Mentions',
                type: 'O',
                unique: true,
            }),
        );
        const {channelsPage} = await pw.testBrowser.login(adminUser);
        await channelsPage.goto(team.name, channel.name);
        await channelsPage.toBeVisible();

        // # Open Recent Mentions, visit the System Console, and come back
        await channelsPage.globalHeader.openRecentMentions();
        await expectRhsTitle(channelsPage, 'Recent Mentions');
        await visitSystemConsoleAndReturn(channelsPage);
        await expectRhsTitle(channelsPage, 'Recent Mentions');
    },
);

/**
 * @objective Verify Saved messages stays open after a visit to the System Console.
 */
test(
    'MM-T5312 - should be able to open saved messages, visit the system console and come back without issues',
    {tag: '@channel'},
    async ({pw}) => {
        // * Verify the outcome
        const {adminClient, adminUser, team} = await pw.initSetup();
        const channel = await adminClient.createChannel(
            pw.random.channel({teamId: team.id, name: 'rhs-saved', displayName: 'RHS Saved', type: 'O', unique: true}),
        );
        const {channelsPage} = await pw.testBrowser.login(adminUser);
        await channelsPage.goto(team.name, channel.name);
        await channelsPage.toBeVisible();

        // # Open Saved messages, visit the System Console, and come back
        await channelsPage.globalHeader.openSavedMessages();
        await expectRhsTitle(channelsPage, 'Saved messages');
        await visitSystemConsoleAndReturn(channelsPage);
        await expectRhsTitle(channelsPage, 'Saved messages');
    },
);

/**
 * @objective Verify Pinned messages stays open after a visit to the System Console.
 */
test(
    'MM-T5313 - should be able to open Pinned messages, visit the system console and come back without issues',
    {tag: '@channel'},
    async ({pw}) => {
        // * Verify the outcome
        const {adminClient, adminUser, team} = await pw.initSetup();
        const channel = await adminClient.createChannel(
            pw.random.channel({
                teamId: team.id,
                name: 'rhs-pinned',
                displayName: 'RHS Pinned',
                type: 'O',
                unique: true,
            }),
        );
        const post = await adminClient.createPost({channel_id: channel.id, message: 'pin me'});
        await adminClient.pinPost(post.id);
        const {channelsPage} = await pw.testBrowser.login(adminUser);
        await channelsPage.goto(team.name, channel.name);
        await channelsPage.toBeVisible();

        // # Open pinned messages, visit the System Console, and come back
        await channelsPage.centerView.header.openPinnedMessages();
        await expectRhsTitle(channelsPage, 'Pinned messages');
        await visitSystemConsoleAndReturn(channelsPage);
        await expectRhsTitle(channelsPage, 'Pinned messages');
    },
);

/**
 * @objective Verify the channel members list stays open after a visit to the System Console.
 */
test(
    'MM-T5314 - should be able to open channel members, visit the system console and come back without issues',
    {tag: '@channel'},
    async ({pw}) => {
        // * Verify the outcome
        const {adminClient, adminUser, team} = await pw.initSetup();
        const channel = await adminClient.createChannel(
            pw.random.channel({
                teamId: team.id,
                name: 'rhs-members',
                displayName: 'RHS Members',
                type: 'O',
                unique: true,
            }),
        );
        const {channelsPage} = await pw.testBrowser.login(adminUser);
        await channelsPage.goto(team.name, channel.name);
        await channelsPage.toBeVisible();

        // # Open members, visit the System Console, and come back
        await channelsPage.page.locator('#member_rhs').click();
        await expectRhsTitle(channelsPage, 'Members');
        await visitSystemConsoleAndReturn(channelsPage);
        await expectRhsTitle(channelsPage, 'Members');
    },
);

/**
 * @objective Verify channel files stays open after a visit to the System Console.
 */
test(
    'MM-T5315 - should be able to open channel files, visit the system console and come back without issues',
    {tag: '@channel'},
    async ({pw}) => {
        // * Verify the outcome
        const {adminClient, adminUser, team} = await pw.initSetup();
        const channel = await adminClient.createChannel(
            pw.random.channel({teamId: team.id, name: 'rhs-files', displayName: 'RHS Files', type: 'O', unique: true}),
        );
        const {channelsPage} = await pw.testBrowser.login(adminUser);
        await channelsPage.goto(team.name, channel.name);
        await channelsPage.toBeVisible();

        // # Open channel files, visit the System Console, and come back
        await channelsPage.page.locator('#channelHeaderFilesButton').click();
        await expectRhsTitle(channelsPage, 'Recent files');
        await visitSystemConsoleAndReturn(channelsPage);
        await expectRhsTitle(channelsPage, 'Recent files');
    },
);

/**
 * @objective Verify search results stay open after a visit to the System Console.
 */
test(
    'MM-T5316 - should be able to open search results, visit the system console and come back without issues',
    {tag: '@channel'},
    async ({pw}) => {
        // * Verify the outcome
        const {adminClient, adminUser, team} = await pw.initSetup();
        const channel = await adminClient.createChannel(
            pw.random.channel({
                teamId: team.id,
                name: 'rhs-search',
                displayName: 'RHS Search',
                type: 'O',
                unique: true,
            }),
        );
        const {channelsPage} = await pw.testBrowser.login(adminUser);
        await channelsPage.goto(team.name, channel.name);
        await channelsPage.toBeVisible();

        // # Search, visit the System Console, and come back
        const message = `searchable ${pw.random.id()}`;
        await channelsPage.postMessage(message);
        await channelsPage.searchFor(message);
        await expectRhsTitle(channelsPage, 'Search Results');
        await visitSystemConsoleAndReturn(channelsPage);
        await expectRhsTitle(channelsPage, 'Search Results');
    },
);

/**
 * @objective Verify a reply thread stays open after a visit to the System Console when collapsed threads are off.
 */
test(
    'MM-T5317 - should be able to open thread reply, visit the system console and come back without issues',
    {tag: '@channel'},
    async ({pw}) => {
        // * Verify the outcome
        const {adminClient, adminUser, team} = await pw.initSetup();
        const channel = await adminClient.createChannel(
            pw.random.channel({
                teamId: team.id,
                name: 'rhs-thread',
                displayName: 'RHS Thread',
                type: 'O',
                unique: true,
            }),
        );
        const patched = await adminClient.patchConfig({ServiceSettings: {CollapsedThreads: CollapsedThreads.DISABLED}});

        try {
            const {channelsPage} = await pw.testBrowser.login(adminUser);
            await channelsPage.goto(team.name, channel.name);
            await channelsPage.toBeVisible();
            await channelsPage.postMessage(`thread ${pw.random.id()}`);

            // # Open the thread, visit the System Console, and come back
            const post = await channelsPage.getLastPost();
            await post.reply();
            await expectRhsTitle(channelsPage, 'Thread');
            await visitSystemConsoleAndReturn(channelsPage);
            await expectRhsTitle(channelsPage, 'Thread');
        } finally {
            await patched.restore();
        }
    },
);

/**
 * @objective Verify a collapsed reply thread stays open after a visit to the System Console.
 */
test(
    'MM-T5318 - should be able to open thread reply with CRT, visit the system console and come back without issues',
    {tag: '@channel'},
    async ({pw}) => {
        // * Verify the outcome
        const {adminClient, adminUser, team} = await pw.initSetup();
        const channel = await adminClient.createChannel(
            pw.random.channel({teamId: team.id, name: 'rhs-crt', displayName: 'RHS CRT', type: 'O', unique: true}),
        );
        await adminClient.savePreferences(adminUser.id, [
            {user_id: adminUser.id, category: 'display_settings', name: 'collapsed_reply_threads', value: 'on'},
        ]);

        const {channelsPage} = await pw.testBrowser.login(adminUser);
        await channelsPage.goto(team.name, channel.name);
        await channelsPage.toBeVisible();
        await channelsPage.postMessage(`crt ${pw.random.id()}`);

        // # Open the thread, visit the System Console, and come back
        const post = await channelsPage.getLastPost();
        await post.reply();
        await expectRhsTitle(channelsPage, 'Thread');
        await visitSystemConsoleAndReturn(channelsPage);
        await expectRhsTitle(channelsPage, 'Thread');
    },
);
